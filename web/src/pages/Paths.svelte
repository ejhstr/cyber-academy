<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { t, tr } from '../lib/i18n.svelte.js'
  import { lineAttr, levelRange } from '../lib/lines.js'
  import Band from '../components/Band.svelte'
  import Track from '../components/Track.svelte'
  import LabList from '../components/LabList.svelte'
  import Placement from '../components/Placement.svelte'

  let { id } = $props()
  let paths = $state([])
  let labs = $state([])
  let loading = $state(true)

  onMount(async () => {
    try {
      const [p, l] = await Promise.all([
        api.get('/api/paths'),
        api.get('/api/labs' + (id ? '?path=' + encodeURIComponent(id) : '')),
      ])
      paths = p
      labs = l
    } finally { loading = false }
  })

  let current = $derived(paths.find((p) => p.id === id))
  let open = $derived(paths.filter((p) => p.status === 'available'))
  let soon = $derived(paths.filter((p) => p.status !== 'available'))
  let byLine = $derived.by(() => {
    const m = {}
    for (const l of labs) (m[l.path] ||= []).push(l)
    return m
  })
</script>

{#if id}
  {#if current}
    <div data-line={lineAttr(current)}>
      <Band chip={current.order} title={tr(current.title)} side={levelRange(current)} />
      <div class="page">
        <div class="intro">
          <p class="lead">{tr(current.summary)}</p>
          <p class="small faint num">
            {#if current.status === 'available'}{current.labs} {t(current.labs === 1 ? 'paths.lab' : 'paths.labs')} · {Math.max(current.earned, 0)} / {current.max} {t('common.pts')}
            {:else}{t('paths.soon')}{/if}
          </p>
        </div>
        {#if labs.length > 1}<div class="track-wrap"><Track {labs} /></div>{/if}
        {#if current.id === 'ingresso'}<Placement />{/if}
        {#if labs.length}
          <LabList {labs} header line={false} />
        {:else}<p class="empty">{t('paths.empty')}</p>{/if}
      </div>
    </div>
  {:else if !loading}
    <div class="page"><a class="back" href="#/paths">{t('paths.title')}</a><h1>404</h1></div>
  {/if}
{:else}
  <div class="page">
    <div class="page-head">
      <h1>{t('paths.title')}</h1>
      <p>{t('paths.sub')}</p>
    </div>

    <ol class="lines">
      {#each open as p (p.id)}
        <li data-line={p.id}>
          <span class="chip l">{p.order}</span>
          <div class="ln">
            <div class="ln-h">
              <h2><a href="#/paths/{p.id}">{tr(p.title)}</a></h2>
              <span class="small faint">{levelRange(p)}</span>
            </div>
            <p class="muted">{tr(p.summary)}</p>
            <div class="ln-t">
              <Track labs={byLine[p.id] || []} size="s" />
              <span class="small faint num">{p.labs} {t(p.labs === 1 ? 'paths.lab' : 'paths.labs')} · {Math.max(p.earned, 0)} / {p.max} {t('common.pts')}</span>
            </div>
          </div>
        </li>
      {/each}
    </ol>

    {#if soon.length}
      <section class="sec">
        <div class="sec-h"><h2>{t('paths.soon')}</h2></div>
        <ol class="lines soon">
          {#each soon as p (p.id)}
            <li data-line="soon">
              <span class="chip l soon">{p.order}</span>
              <div class="ln">
                <div class="ln-h"><h3><a href="#/paths/{p.id}">{tr(p.title)}</a></h3><span class="small faint">{levelRange(p)}</span></div>
                <p class="muted small">{tr(p.summary)}</p>
              </div>
            </li>
          {/each}
        </ol>
      </section>
    {/if}
  </div>
{/if}

<style>
  .intro { margin-bottom: 22px; }
  .lead { font-size: 1.0625rem; color: var(--ink-2); max-width: var(--measure); margin: 0 0 6px; }
  .track-wrap { margin-bottom: 28px; }

  .lines { list-style: none; padding: 0; border-top: 1px solid var(--line); }
  .lines li { display: flex; gap: 18px; padding: 18px 0; border-bottom: 1px solid var(--line); }
  .ln { flex: 1 1 auto; min-width: 0; }
  .ln-h { display: flex; align-items: baseline; flex-wrap: wrap; gap: 4px 14px; margin-bottom: 4px; }
  .ln-h h2 { font-size: 1.1875rem; }
  .ln-h a:hover { text-decoration-color: var(--ink-3); }
  .ln p { margin: 0 0 12px; max-width: var(--measure); }
  .ln-t { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 18px; }
  .soon li { padding: 14px 0; }
  .soon .ln p { margin: 0; }
  .soon h3 { font-size: 1rem; }
  @media (max-width: 720px) {
    .lines li { gap: 14px; }
    .lines .chip.l { width: 32px; height: 32px; font-size: 1.125rem; }
  }
</style>
