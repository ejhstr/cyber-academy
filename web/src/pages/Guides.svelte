<script>
  import { onMount, tick } from 'svelte'
  import { api } from '../lib/api.js'
  import { markdown } from '../lib/markdown.js'
  import { t, tr } from '../lib/i18n.svelte.js'
  import Icon from '../components/Icon.svelte'
  import LabList from '../components/LabList.svelte'

  // Study library: the list (no id) or one guide (id).
  let { id } = $props()
  let list = $state([])
  let guide = $state(null)
  let labs = $state([])
  let err = $state('')
  let bodyEl = $state(null)
  let toc = $state([])
  let activeH = $state('')

  onMount(async () => {
    try {
      if (id) {
        const r = await api.get('/api/guides/' + encodeURIComponent(id))
        guide = r.guide
        labs = r.labs
      } else {
        list = await api.get('/api/guides')
      }
    } catch (e) { err = e.message }
  })

  let body = $derived(guide ? markdown(tr(guide.body)) : '')

  // chapter index: read the rendered h2s, give them ids, follow them while reading
  $effect(() => {
    if (!body || !bodyEl) return
    let io
    tick().then(() => {
      const hs = [...bodyEl.querySelectorAll('h2')]
      hs.forEach((h, i) => (h.id = 'g-' + i))
      toc = hs.map((h) => ({ id: h.id, text: h.textContent }))
      if (!('IntersectionObserver' in window) || hs.length < 3) return
      io = new IntersectionObserver((entries) => {
        for (const e of entries) if (e.isIntersecting) activeH = e.target.id
      }, { rootMargin: '0px 0px -70% 0px' })
      hs.forEach((h) => io.observe(h))
    })
    return () => io?.disconnect()
  })
  function jump(e, hid) {
    e.preventDefault()
    document.getElementById(hid)?.scrollIntoView({ block: 'start' })
    activeH = hid
  }

  // group the list by area, keeping the order of first appearance
  let groups = $derived.by(() => {
    const m = new Map()
    for (const g of list) {
      const k = g.area || 'general'
      if (!m.has(k)) m.set(k, [])
      m.get(k).push(g)
    }
    return [...m.entries()]
  })
</script>

<div class="page">
  {#if err}<p class="notice bad">{err}</p>{/if}
  {#if id}
    <a class="back" href="#/guides"><Icon name="back" size={15} />{t('guides.title')}</a>
    {#if guide}
      <div class="reader" class:with-toc={toc.length > 2}>
        <article>
          <header class="head">
            <h1>{tr(guide.title)}</h1>
            <p class="lead">{tr(guide.summary)}</p>
            <p class="meta small">
              {#if guide.level}<span>{t('level.' + guide.level)}</span>{/if}
              {#if guide.area}<span>{t('area.' + guide.area)}</span>{/if}
              {#if guide.minutes}<span class="num">{t('guides.minutes', { n: guide.minutes })}</span>{/if}
            </p>
          </header>
          <div class="prose read" bind:this={bodyEl}>{@html body}</div>
          {#if labs.length}
            <section class="sec practice">
              <div class="sec-h"><h2>{t('guides.practice')}</h2></div>
              <LabList {labs} />
            </section>
          {/if}
        </article>
        {#if toc.length > 2}
          <nav class="toc" aria-label={t('guides.toc')}>
            <h2>{t('guides.toc')}</h2>
            <ol>
              {#each toc as h}
                <li><a href="#/guides/{id}" class:on={activeH === h.id} aria-current={activeH === h.id ? 'location' : undefined}
                  onclick={(e) => jump(e, h.id)}>{h.text}</a></li>
              {/each}
            </ol>
          </nav>
        {/if}
      </div>
    {/if}
  {:else}
    <div class="page-head">
      <h1>{t('guides.title')}</h1>
      <p>{t('guides.sub')}</p>
    </div>
    {#each groups as [area, items]}
      <section class="group">
        <h2>{area === 'general' ? t('guides.general') : t('area.' + area)}</h2>
        <ul>
          {#each items as g (g.id)}
            <li>
              <a href="#/guides/{g.id}">
                <span class="g-t">{tr(g.title)}</span>
                <span class="g-s">{tr(g.summary)}</span>
                <span class="g-m small">
                  {#if g.level}<span>{t('level.' + g.level)}</span>{/if}
                  {#if g.minutes}<span class="num">{t('guides.minutes', { n: g.minutes })}</span>{/if}
                </span>
              </a>
            </li>
          {/each}
        </ul>
      </section>
    {:else}
      {#if !err}<p class="empty">{t('guides.empty')}</p>{/if}
    {/each}
  {/if}
</div>

<style>
  /* ---- reader ---- */
  .reader { display: block; }
  .reader article { max-width: 44rem; min-width: 0; }
  .reader.with-toc { display: grid; grid-template-columns: minmax(0, 44rem) 220px; gap: 56px; align-items: start; }
  .head { margin-bottom: 28px; padding-bottom: 20px; border-bottom: 1px solid var(--line); }
  .head h1 { font-size: 2rem; line-height: 1.12; margin-bottom: 10px; }
  .lead { font-size: 1.125rem; line-height: 1.5; color: var(--ink-2); margin: 0 0 12px; max-width: var(--measure); }
  .meta { display: flex; flex-wrap: wrap; gap: 4px 0; margin: 0; color: var(--ink-3); }
  .meta span + span::before { content: '·'; margin: 0 8px; }
  .read { font-size: 1.0625rem; line-height: 1.7; }
  .read :global(h2) { scroll-margin-top: 20px; }
  .practice { margin-top: 48px; }

  .toc { position: sticky; top: 28px; max-height: calc(100dvh - 56px); overflow-y: auto; padding-left: 16px; border-left: 1px solid var(--line); }
  .toc h2 { font-size: 0.75rem; font-weight: 600; color: var(--ink-3); margin-bottom: 8px; }
  .toc ol { list-style: none; padding: 0; display: grid; gap: 2px; }
  .toc a { display: block; padding: 4px 0; font-size: 0.8125rem; line-height: 1.35; color: var(--ink-2); }
  .toc a:hover { color: var(--ink); text-decoration: none; }
  .toc a.on { color: var(--ink); font-weight: 650; }

  /* ---- library index: area on the left, entries on the right ---- */
  .group { display: grid; grid-template-columns: 180px minmax(0, 1fr); gap: 0 40px; border-top: 1px solid var(--line); padding-top: 16px; margin-top: 28px; }
  .group:first-of-type { margin-top: 0; }
  .group h2 { font-size: 0.9375rem; padding-top: 2px; }
  .group ul { list-style: none; padding: 0; }
  .group li + li { border-top: 1px solid var(--line); }
  .group a { display: grid; gap: 3px; padding: 4px 0 14px; color: var(--ink); max-width: var(--measure); }
  .group li + li a { padding-top: 14px; }
  .group a:hover { text-decoration: none; }
  .group a:hover .g-t { text-decoration: underline; text-decoration-color: var(--ink-3); }
  .g-t { font-weight: 650; font-size: 1rem; text-underline-offset: 3px; }
  .g-s { color: var(--ink-2); }
  .g-m { color: var(--ink-3); display: flex; flex-wrap: wrap; }
  .g-m span + span::before { content: '·'; margin: 0 8px; }

  @media (max-width: 1180px) {
    .reader.with-toc { display: block; }
    .toc { display: none; }
  }
  @media (max-width: 720px) {
    .head h1 { font-size: 1.625rem; }
    .lead { font-size: 1.0625rem; }
    .read { font-size: 1rem; line-height: 1.65; }
    .group { grid-template-columns: minmax(0, 1fr); gap: 8px; }
  }
</style>
