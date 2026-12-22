<script>
  import { onMount } from 'svelte'
  import { t } from '../lib/i18n.svelte.js'
  import { stationCode, stationName, labDone } from '../lib/lines.js'

  // A line drawn as a metro strip: every lab is a station. The solid part of the line is the
  // distance already travelled (labs completed in sequence from the first); it slides forward
  // when a lab is completed. size 'l' = with names (lab and path pages), 's' = dots only.
  let { labs = [], current = '', size = 'l' } = $props()

  let n = $derived(labs.length)
  let reach = $derived.by(() => {
    let k = 0
    for (const l of labs) {
      if (!labDone(l)) break
      k++
    }
    return k
  })
  let travelled = $derived(n > 1 && reach > 1 ? (reach - 1) / (n - 1) : 0)

  let el = $state(null)
  let scrolls = $state(false)
  onMount(() => {
    scrolls = !!el && el.scrollWidth > el.clientWidth + 1
    // on narrow screens the strip scrolls: bring "you are here" into view without moving the page
    const here = el?.querySelector('[aria-current="page"]')
    if (here && el.scrollWidth > el.clientWidth) {
      el.scrollLeft = here.offsetLeft - el.clientWidth / 2 + here.offsetWidth / 2
    }
  })

  function label(l) {
    return `${stationCode(l.id)} ${stationName(l)}${labDone(l) ? ', ' + t('track.done') : ''}`
  }
</script>

{#if n}
  <nav class="track {size}" class:scrolls aria-label={t('track.label')} bind:this={el}>
    <div class="inner" style="--n:{n}">
      {#if n > 1}
        <span class="rail" aria-hidden="true"><i style="transform:scaleX({travelled})"></i></span>
      {/if}
      <ol>
        {#each labs as l (l.id)}
          <li class:done={labDone(l)} class:here={l.id === current}>
            <a href="#/labs/{l.id}" aria-current={l.id === current ? 'page' : undefined}
              aria-label={size === 's' ? label(l) : undefined} title={size === 's' ? label(l) : undefined}>
              <span class="stop" aria-hidden="true"></span>
              {#if size === 'l'}
                <span class="code">{stationCode(l.id)}</span>
                <span class="name">{stationName(l)}</span>
                {#if l.id === current}<span class="here-l">{t('track.here')}</span>{/if}
                {#if labDone(l)}<span class="vh">, {t('track.done')}</span>{/if}
              {/if}
            </a>
          </li>
        {/each}
      </ol>
    </div>
  </nav>
{/if}

<style>
  .track { overflow-x: auto; scrollbar-width: none; overscroll-behavior-x: contain; }
  .track::-webkit-scrollbar { display: none; }
  .track.scrolls { -webkit-mask-image: linear-gradient(to right, transparent, #000 28px, #000 calc(100% - 28px), transparent); mask-image: linear-gradient(to right, transparent, #000 28px, #000 calc(100% - 28px), transparent); }
  .inner { position: relative; }
  ol { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); }

  /* the line runs from the centre of the first station to the centre of the last */
  .rail {
    position: absolute; left: calc(50% / var(--n)); right: calc(50% / var(--n));
    border-radius: 99px; background: color-mix(in srgb, var(--cg) 30%, var(--ground));
  }
  .rail i {
    position: absolute; inset: 0; border-radius: inherit; background: var(--cg);
    transform-origin: left center; transition: transform 0.9s cubic-bezier(0.16, 1, 0.3, 1);
  }

  a { display: flex; flex-direction: column; align-items: center; text-align: center; color: var(--ink-2); border-radius: var(--r); }
  a:hover { text-decoration: none; color: var(--ink); }
  .stop { position: relative; z-index: 1; display: grid; place-items: center; }
  .stop::before {
    content: ''; box-sizing: border-box; border-radius: 50%; border: solid var(--cg); background: var(--ground);
    transition: background-color 0.3s ease-out 0.6s;
  }
  .done .stop::before { background: var(--cg); }

  /* ---- large: lab and path pages ---- */
  .l .inner { width: min(100%, calc(var(--n) * 176px)); min-width: calc(var(--n) * 96px); padding: 2px 0 4px; }
  .l .rail { top: 11px; height: 6px; }
  .l a { padding: 0 6px; }
  .l .stop { width: 24px; height: 24px; }
  .l .stop::before { width: 18px; height: 18px; border-width: 4px; }
  .l a:hover .stop::before { width: 22px; height: 22px; }
  .l .here .stop::before { width: 24px; height: 24px; border-width: 5px; background: var(--ink); }
  .l .here.done .stop::before { background: var(--cg); box-shadow: inset 0 0 0 3px var(--ground); }
  .l .code { margin-top: 10px; color: var(--ink-3); }
  .l .name {
    margin-top: 5px; font-size: 0.8125rem; line-height: 1.3; max-width: 17ch;
    display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden;
  }
  .l .here .code, .l .here .name { color: var(--ink); }
  .l .here .name { font-weight: 650; }
  .here-l { margin-top: 5px; font: 650 0.6875rem/1 var(--sans); font-stretch: 85%; letter-spacing: 0.06em; text-transform: uppercase; color: var(--ink); }

  /* ---- small: overview rows, dots only ---- */
  .s .inner { width: calc(var(--n) * 26px); }
  .s ol { grid-template-columns: repeat(var(--n), 26px); }
  .s .rail { top: 7px; height: 4px; }
  .s a { padding: 2px 0; }
  .s .stop { width: 14px; height: 14px; }
  .s .stop::before { width: 12px; height: 12px; border-width: 3px; }
  .s a:hover .stop::before { width: 14px; height: 14px; }
</style>
