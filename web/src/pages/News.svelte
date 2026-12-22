<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { route } from '../lib/router.svelte.js'
  import { t, ago, i18n } from '../lib/i18n.svelte.js'
  import Icon from '../components/Icon.svelte'
  import VulnRow from '../components/VulnRow.svelte'
  import NewsCredits from '../components/NewsCredits.svelte'

  const q0 = route.query
  let f = $state({
    q: q0.get('q') || '',
    severity: q0.get('severity') ? q0.get('severity').split(',') : [],
    kev: q0.get('kev') === '1',
    exploit: q0.get('exploit') === '1',
    sort: q0.get('sort') || (q0.get('kev') === '1' ? 'kev' : 'published'),
    days: Number(q0.get('days') || 30),
    cwe: q0.get('cwe') || '',
  })
  let items = $state([])
  let total = $state(0)
  let page = $state(0)
  let loading = $state(false)
  let stats = $state(null)

  function params(p) {
    const s = new URLSearchParams()
    if (f.q) s.set('q', f.q)
    if (f.severity.length) s.set('severity', f.severity.join(','))
    if (f.kev) s.set('kev', '1')
    if (f.exploit) s.set('exploit', '1')
    if (f.sort) s.set('sort', f.sort)
    if (f.days) s.set('days', String(f.days))
    if (f.cwe) s.set('cwe', f.cwe)
    s.set('page', String(p))
    s.set('limit', '30')
    return s
  }

  async function load(reset = true) {
    loading = true
    try {
      const p = reset ? 0 : page + 1
      const r = await api.get('/api/news?' + params(p))
      items = reset ? r.items : [...items, ...r.items]
      total = r.total
      page = p
      // keep filters in the URL so links are shareable / back button works
      const s = params(0); s.delete('page'); s.delete('limit')
      history.replaceState(null, '', '#/news' + (s.toString() ? '?' + s : ''))
    } finally { loading = false }
  }

  async function loadStats() {
    try { stats = await api.get('/api/news/stats') } catch {}
  }

  let timer, poll
  function debounced() { clearTimeout(timer); timer = setTimeout(() => load(), 300) }

  function toggleSev(s) {
    f.severity = f.severity.includes(s) ? f.severity.filter((x) => x !== s) : [...f.severity, s]
    load()
  }

  async function refresh() {
    await api.post('/api/news/refresh')
    stats = { ...stats, refreshing: true }
    clearInterval(poll)
    poll = setInterval(async () => {
      await loadStats()
      if (!stats?.refreshing) { clearInterval(poll); load() }
    }, 4000)
  }

  onMount(() => { load(); loadStats(); return () => clearInterval(poll) })
  const SEVS = ['CRITICAL', 'HIGH', 'MEDIUM', 'LOW']
  const nf = (n) => (n ?? 0).toLocaleString(i18n.lang === 'it' ? 'it-IT' : 'en-GB')
</script>

<div class="page">
  <div class="page-head">
    <h1>{t('news.title')}</h1>
    <p>{t('news.sub')}</p>
  </div>

  {#if stats}
    <dl class="figs">
      <div><dt>{t('news.24h')}</dt><dd class="num">{nf(stats.last_24h)}</dd></div>
      <div><dt>{t('news.7d')}</dt><dd class="num">{nf(stats.last_7d)}</dd></div>
      <div><dt>{t('news.crit7')}</dt><dd class="num">{nf(stats.critical_7d)}</dd></div>
      <div><dt>{t('news.kev30')}</dt><dd class="num">{nf(stats.kev_30d)}</dd></div>
      <div><dt>{t('news.total')}</dt><dd class="num">{nf(stats.total)}</dd></div>
    </dl>
  {/if}

  <div class="filters">
    <div class="row">
      <label class="search grow">
        <Icon name="search" size={16} />
        <span class="vh">{t('news.search')}</span>
        <input type="search" placeholder={t('news.search')} bind:value={f.q} oninput={debounced} />
      </label>
      <select bind:value={f.sort} onchange={() => load()} aria-label={t('news.sort')}>
        <option value="published">{t('news.sort.published')}</option>
        <option value="score">{t('news.sort.score')}</option>
        <option value="kev">{t('news.sort.kev')}</option>
      </select>
      <select bind:value={f.days} onchange={() => load()} aria-label={t('news.days')}>
        {#each [1, 7, 30, 90, 365] as n}<option value={n}>{t('news.days.n', { n })}</option>{/each}
        <option value={0}>{t('news.days.0')}</option>
      </select>
    </div>
    <div class="row tight chips">
      {#each SEVS as s}
        <button class="chip-t {s}" aria-pressed={f.severity.includes(s)} onclick={() => toggleSev(s)}><i class="sev {s}"></i>{s}</button>
      {/each}
      <span class="sep" aria-hidden="true"></span>
      <button class="chip-t" aria-pressed={f.kev} onclick={() => { f.kev = !f.kev; load() }}><Icon name="bolt" size={13} />{t('news.kev')}</button>
      <button class="chip-t" aria-pressed={f.exploit} onclick={() => { f.exploit = !f.exploit; load() }}><Icon name="bug" size={13} />{t('news.exploit')}</button>
      {#if f.cwe}<button class="chip-t" aria-pressed="true" onclick={() => { f.cwe = ''; load() }}>CWE-{f.cwe}<Icon name="x" size={13} /></button>{/if}
    </div>
  </div>

  <div class="list-h small faint">
    <span class="num">{nf(total)} · {t('news.en')}</span>
    <span class="row tight">
      {#if stats?.refreshing}<span>{t('news.refreshing')}</span>
      {:else if stats?.last_refresh}<span>{t('news.last')}: {ago(stats.last_refresh)}</span>{/if}
      <button class="btn sm ghost" disabled={stats?.refreshing} onclick={refresh}><Icon name="refresh" size={14} />{t('news.refresh')}</button>
    </span>
  </div>

  <div class="vlist">
    {#each items as v (v.id)}<VulnRow {v} />
    {:else}
      <p class="empty">{loading ? t('common.loading') : stats && stats.total === 0 ? t('news.empty.first') : t('news.empty')}</p>
    {/each}
  </div>
  {#if items.length < total}
    <div class="more"><button class="btn" disabled={loading} onclick={() => load(false)}>{t('news.more')}</button></div>
  {/if}

  {#if stats?.sources?.some((s) => s.error)}
    <div class="notice warn small" style="margin-top:16px">
      {#each stats.sources.filter((s) => s.error) as s}<div><b>{s.source}</b>: {s.error.slice(0, 160)}</div>{/each}
    </div>
  {/if}
  <NewsCredits />
</div>

<style>
  .figs { display: flex; flex-wrap: wrap; margin: 0 0 22px; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); }
  .figs div { display: grid; gap: 2px; padding: 12px 28px 12px 0; margin-right: 28px; border-right: 1px solid var(--line); }
  .figs div:last-child { border-right: 0; margin-right: 0; }
  .figs dt { font-size: 0.75rem; font-weight: 600; color: var(--ink-3); }
  .figs dd { margin: 0; font-size: 1.25rem; font-weight: 650; }

  .filters { display: grid; gap: 10px; }
  .search { display: flex; align-items: center; gap: 8px; border: 1px solid var(--line-2); border-radius: var(--r); background: var(--sunk); padding-left: 11px; color: var(--ink-3); min-width: 220px; }
  .search:hover { border-color: var(--ink-3); }
  .search input { border: 0; background: none; height: 36px; flex: 1; padding-left: 0; outline: none; }
  .search:focus-within { outline: 2px solid var(--focus); outline-offset: 1px; }
  .chip-t {
    display: inline-flex; align-items: center; gap: 6px; height: 30px; padding: 0 11px; border-radius: var(--r); cursor: pointer;
    border: 1px solid var(--line-2); background: transparent; color: var(--ink-2); font: 600 0.8125rem/1 var(--sans);
  }
  .chip-t:hover { color: var(--ink); border-color: var(--ink-3); }
  .chip-t[aria-pressed='true'] { background: var(--ink); color: var(--ground); border-color: var(--ink); }
  .chip-t i { width: 9px; height: 9px; border-radius: 2px; background: var(--s); }
  .sep { width: 1px; height: 20px; background: var(--line-2); margin: 0 4px; }

  .list-h { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; margin: 18px 0 6px; }
  .vlist { border-top: 1px solid var(--line); }
  .more { text-align: center; margin-top: 16px; }
  @media (max-width: 720px) {
    .figs { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); }
    .figs div { margin-right: 0; padding: 10px 8px 10px 0; border-right: 0; }
    .figs div:nth-child(n + 4) { display: none; }
    .search { min-width: 100%; }
  }
</style>
