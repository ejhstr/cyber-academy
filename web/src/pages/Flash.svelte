<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { t, tr } from '../lib/i18n.svelte.js'
  import Icon from '../components/Icon.svelte'

  let decks = $state([])
  let maps = $state(null)
  let loading = $state(true)
  let filter = $state('all') // all | learn | challenge

  onMount(async () => {
    try { decks = await api.get('/api/decks') } catch {}
    try { maps = await api.get('/api/maps') } catch {}
    loading = false
  })

  let mapsUnlocked = $derived(maps ? maps.areas.reduce((s, a) => s + a.unlocked, 0) : 0)
  let mapsTotal = $derived(maps ? maps.areas.reduce((s, a) => s + a.total, 0) : 0)

  let shown = $derived(
    (filter === 'all' ? decks : decks.filter((d) => d.kind === filter))
      .slice()
      .sort((a, b) => tr(a.title).localeCompare(tr(b.title), undefined, { numeric: true, sensitivity: 'base' }))
  )
</script>

<div class="page">
  <header class="page-head">
    <h1>{t('flash.title')}</h1>
    <p>{t('flash.sub')}</p>
  </header>

  {#if mapsTotal > 0}
    <a class="maps-entry" href="#/maps" data-line="flash">
      <span class="me-icon"><Icon name="graph" size={20} /></span>
      <span class="me-body">
        <b>{t('flash.maps.entry')}</b>
        <small>{t('flash.maps.entrysub', { n: mapsUnlocked, m: mapsTotal })}</small>
      </span>
      <span class="me-prog" aria-hidden="true"><span class="me-bar" style="width:{(mapsUnlocked / mapsTotal) * 100}%"></span></span>
      <Icon name="chevron" size={16} />
    </a>
  {/if}

  <div class="seg filter" role="tablist" aria-label={t('flash.title')}>
    <button role="tab" aria-selected={filter === 'all'} class:on={filter === 'all'} onclick={() => (filter = 'all')}>{t('common.all')}</button>
    <button role="tab" aria-selected={filter === 'learn'} class:on={filter === 'learn'} onclick={() => (filter = 'learn')}>{t('flash.learn')}</button>
    <button role="tab" aria-selected={filter === 'challenge'} class:on={filter === 'challenge'} onclick={() => (filter = 'challenge')}>{t('flash.challenge')}</button>
  </div>

  {#if loading}
    <p class="muted">{t('common.loading')}</p>
  {:else if !shown.length}
    <p class="empty muted">{t('flash.empty')}</p>
  {:else}
    <ul class="decks">
      {#each shown as d (d.id)}
        {@const done = d.quiz > 0 && d.done >= d.quiz}
        {@const partial = d.quiz > 0 && d.done > 0 && d.done < d.quiz}
        {@const tier = ({ base: 1, facile: 1, medio: 2, difficile: 3, esperto: 3 })[d.level] || 1}
        <li data-line="flash">
          <a class="deck" href="#/flash/{d.id}">
            <div class="d-top">
              <span class="badge" data-kind={d.kind}>{d.kind === 'challenge' ? t('flash.badge.challenge') : t('flash.badge.learn')}</span>
              {#if done}<span class="tick"><Icon name="check" size={13} />{t('flash.done')}</span>
              {:else if partial}<span class="tick partial">{t('flash.partial', { n: d.done, m: d.quiz })}</span>{/if}
            </div>
            <h2 class="d-title">{tr(d.title)}</h2>
            <p class="d-sum">{tr(d.summary)}</p>
            <div class="d-meta small">
              <span class="area">{t('area.' + d.area)}</span>
              {#if d.level}
                <span class="diff" data-tier={tier}>
                  <span class="bars">{#each [1, 2, 3] as b}<i class:on={b <= tier}></i>{/each}</span>
                  {t('level.' + d.level)}
                </span>
              {/if}
              {#if d.kind === 'learn' && d.slides}<span class="num">{t('flash.slides', { n: d.slides })}</span>{/if}
              {#if d.quiz}<span class="num">{t('flash.qn', { n: d.quiz })}</span>{/if}
              {#if d.points_max}<span class="num pts">{t('flash.upto', { n: d.points_max })}</span>{/if}
              {#if d.concept_count}<span class="num onmap"><Icon name="graph" size={12} />{t('flash.onmap', { n: d.concept_count })}</span>{/if}
            </div>
          </a>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .maps-entry {
    display: flex; align-items: center; gap: 13px; color: var(--ink);
    background: var(--rail); border: 1px solid var(--line); border-radius: var(--r-l);
    padding: 13px 15px; margin-bottom: 16px;
  }
  .maps-entry:hover { text-decoration: none; background: var(--raise); border-color: var(--line-2); }
  .me-icon { flex: none; width: 38px; height: 38px; display: grid; place-items: center; border-radius: 10px; background: color-mix(in srgb, var(--c) 16%, transparent); color: var(--c); }
  .me-body { display: flex; flex-direction: column; min-width: 0; }
  .me-body b { font-weight: 700; font-size: 0.9375rem; }
  .me-body small { color: var(--ink-2); font-size: 0.8125rem; }
  .me-prog { flex: 1; max-width: 160px; height: 5px; border-radius: 99px; background: var(--line); overflow: hidden; }
  .me-bar { display: block; height: 100%; background: var(--c); border-radius: 99px; }
  .maps-entry :global(svg:last-child) { color: var(--ink-3); flex: none; }

  .onmap { display: inline-flex; align-items: center; gap: 3px; color: var(--ink-3); }

  .filter { margin-bottom: 22px; }

  @media (max-width: 460px) { .me-prog { display: none; } }

  .decks { list-style: none; padding: 0; margin: 0; display: grid; gap: 14px; grid-template-columns: repeat(auto-fill, minmax(258px, 1fr)); }
  .deck {
    display: flex; flex-direction: column; height: 100%; color: var(--ink);
    background: var(--rail); border: 1px solid var(--line);
    border-radius: var(--r-l); padding: 15px 16px 14px;
  }
  .deck:hover { text-decoration: none; background: var(--raise); border-color: var(--line-2); }

  .d-top { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 11px; }
  .badge {
    font: 650 0.6875rem/1 var(--sans); text-transform: uppercase; letter-spacing: 0.045em;
    padding: 4px 7px; border-radius: 3px; color: var(--on); background: var(--c);
  }
  .badge[data-kind='challenge'] { background: transparent; color: var(--c); box-shadow: inset 0 0 0 1px var(--c); }
  .tick { display: inline-flex; align-items: center; gap: 4px; font-size: 0.75rem; font-weight: 600; color: var(--ok); white-space: nowrap; }
  .tick.partial { color: var(--warn); }

  .d-title { font-size: 1.0625rem; font-weight: 700; letter-spacing: -0.01em; line-height: 1.25; margin: 0 0 5px; }
  .d-sum { color: var(--ink-2); margin: 0 0 13px; font-size: 0.875rem; line-height: 1.45; }
  .d-meta { margin-top: auto; display: flex; flex-wrap: wrap; align-items: center; gap: 5px 12px; color: var(--ink-3); }
  .d-meta .area { color: var(--ink-2); font-weight: 600; }
  .d-meta .pts { color: var(--ink-2); }
  .diff { display: inline-flex; align-items: center; gap: 5px; font-weight: 600; }
  .diff .bars { display: inline-flex; align-items: flex-end; gap: 2px; }
  .diff .bars i { width: 3px; height: 6px; border-radius: 1px; background: var(--line-2); }
  .diff .bars i:nth-child(2) { height: 9px; }
  .diff .bars i:nth-child(3) { height: 12px; }
  .diff[data-tier='1'] { color: var(--ok); }
  .diff[data-tier='2'] { color: var(--warn); }
  .diff[data-tier='3'] { color: var(--danger); }
  .diff[data-tier='1'] .bars i.on { background: var(--ok); }
  .diff[data-tier='2'] .bars i.on { background: var(--warn); }
  .diff[data-tier='3'] .bars i.on { background: var(--danger); }

  @media (max-width: 720px) {
    .decks { grid-template-columns: 1fr; }
  }
</style>
