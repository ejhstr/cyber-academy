<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { app } from '../lib/app.svelte.js'
  import { t, tr, ago } from '../lib/i18n.svelte.js'
  import { lineOf, stationCode, stationName, labDone } from '../lib/lines.js'
  import Icon from '../components/Icon.svelte'
  import Level from '../components/Level.svelte'
  import Track from '../components/Track.svelte'
  import VulnRow from '../components/VulnRow.svelte'

  let progress = $state(null)
  let kev = $state([])
  let crit = $state([])
  let labs = $state([])
  let paths = $state([])

  onMount(async () => {
    const [p, k, c, l, ps] = await Promise.allSettled([
      api.get('/api/progress'),
      api.get('/api/news?kev=1&sort=kev&limit=5'),
      api.get('/api/news?severity=CRITICAL&days=14&limit=5'),
      api.get('/api/labs'),
      api.get('/api/paths'),
    ])
    if (p.status === 'fulfilled') progress = p.value
    if (k.status === 'fulfilled') kev = k.value.items
    if (c.status === 'fulfilled') crit = c.value.items
    if (l.status === 'fulfilled') labs = l.value
    if (ps.status === 'fulfilled') paths = ps.value
  })

  let st = $derived(app.status)
  let pct = $derived.by(() => {
    if (!st?.next_rank) return 100
    const span = st.next_rank.min - st.rank.min
    return Math.max(0, Math.min(100, Math.round(((st.points - st.rank.min) / span) * 100)))
  })
  let active = $derived(labs.find((l) => l.id === st?.running_lab))
  // next stop: the first unfinished station, following the curriculum (line order, then station order)
  let ordered = $derived.by(() => {
    const ord = (id) => paths.find((p) => p.id === id)?.order ?? 99
    return [...labs].sort((a, b) => ord(a.path) - ord(b.path))
  })
  let suggested = $derived(ordered.find((l) => !labDone(l) && !l.tested_out) || ordered[0])
  let next = $derived(active || suggested)
  let nextLine = $derived(next ? lineOf(next.path) : null)
  let open = $derived(paths.filter((p) => p.status === 'available'))
  let soon = $derived(paths.filter((p) => p.status !== 'available'))
  let byLine = $derived.by(() => {
    const m = {}
    for (const l of labs) (m[l.path] ||= []).push(l)
    return m
  })
  let areas = $derived((progress?.areas || []).filter((a) => a.available > 0))
</script>

<div class="page">
  <header class="page-head">
    <h1>{t('home.title')}</h1>
    {#if st?.rank}
      <p class="rank">
        <span><span class="faint">{t('home.rankof')}</span> <b>{tr(st.rank.name)}</b>
          <span class="num muted">· {st.points} {t('common.points')}</span></span>
        {#if st.next_rank}
          <span class="meter" aria-hidden="true"><i style="width:{pct}%"></i></span>
          <span class="faint">{t('home.tonext', { name: tr(st.next_rank.name), n: st.next_rank.min })}</span>
        {:else}<span class="faint">· {t('home.max')}</span>{/if}
      </p>
    {/if}
  </header>

  {#if next}
    <section class="sec next" data-line={next.path}>
      <div class="sec-h"><h2>{active ? t('home.active') : t('home.nextstop')}</h2></div>
      <div class="next-b">
        <span class="chip l">{nextLine?.order ?? ''}</span>
        <div class="grow">
          <h3 class="next-t"><span class="code">{stationCode(next)}</span>{stationName(next)}</h3>
          <p class="muted">{tr(next.summary)}</p>
          <div class="next-facts small">
            {#if nextLine}<span>{t('line.name', { name: tr(nextLine.title) })}</span>{/if}
            <Level level={next.level} score={next.score} compact />
            <span class="num">{next.flags_done}/{next.flags_all} {t('labs.col.flags').toLowerCase()}</span>
            <span class="num">{Math.max(next.earned, 0)}/{next.max} {t('common.pts')}</span>
            {#if next.status !== 'stopped'}
              <span class="st"><span class="dot" class:on={next.status === 'running'} class:warn={next.status === 'paused'}></span>{t('status.' + next.status)}</span>
            {/if}
          </div>
        </div>
        <a class="btn primary go" href="#/labs/{next.id}">{active ? t('home.continue') : t('home.open')}<Icon name="arrow-right" size={16} /></a>
      </div>
    </section>
  {:else if labs.length === 0 && progress}
    <p class="empty">{t('home.noactive.sub')}</p>
  {/if}

  {#if open.length}
    <section class="sec">
      <div class="sec-h"><h2>{t('home.lines')}</h2><a class="small muted" href="#/paths">{t('nav.paths')}</a></div>
      <ul class="net">
        {#each open as p (p.id)}
          <li data-line={p.id}>
            <span class="chip">{p.order}</span>
            <a class="net-name" href="#/paths/{p.id}">{tr(p.title)}</a>
            <Track labs={byLine[p.id] || []} current={st?.running_lab} size="s" />
            <span class="num small faint net-pts">{Math.max(p.earned, 0)} / {p.max} {t('common.pts')}</span>
          </li>
        {/each}
      </ul>
      {#if soon.length}
        <p class="small faint soon">{t('paths.soon')}: {soon.map((p) => tr(p.title)).join(' · ')}</p>
      {/if}
    </section>
  {/if}

  <div class="cols-2">
    <section class="sec">
      <div class="sec-h"><h2>{t('home.skills')}</h2></div>
      {#if areas.length}
        <ul class="areas">
          {#each areas as a}
            <li>
              <span>{t('area.' + a.area)}</span>
              <span class="meter"><i style="width:{Math.round((Math.max(a.earned, 0) / a.available) * 100)}%"></i></span>
              <span class="num small faint">{Math.max(a.earned, 0)} / {a.available}</span>
            </li>
          {/each}
        </ul>
      {:else}<p class="empty small">{t('home.noactivity')}</p>{/if}
    </section>

    <section class="sec">
      <div class="sec-h"><h2>{t('home.activity')}</h2></div>
      {#if progress?.recent?.length}
        <ul class="acts">
          {#each progress.recent.slice(0, 7) as a}
            <li><span class="grow">{t('act.' + a.kind)}</span>
              {#if a.lab_id}<a class="code" href="#/labs/{a.lab_id}">{stationCode(labs.find((l) => l.id === a.lab_id) ?? a.lab_id)}</a>{/if}
              <span class="small faint nowrap">{ago(a.at)}</span></li>
          {/each}
        </ul>
      {:else}<p class="empty small">{t('home.noactivity')}</p>{/if}
    </section>
  </div>

  <div class="cols-2">
    <section class="sec">
      <div class="sec-h"><h2>{t('home.kev')}</h2><a class="small muted" href="#/news?kev=1">{t('common.open')}</a></div>
      <div class="vlist">
        {#each kev as v (v.id)}<VulnRow {v} compact />{:else}<p class="empty small">{t('news.empty.first')}</p>{/each}
      </div>
    </section>
    <section class="sec">
      <div class="sec-h"><h2>{t('home.critical')}</h2><a class="small muted" href="#/news?severity=CRITICAL">{t('common.open')}</a></div>
      <div class="vlist">
        {#each crit as v (v.id)}<VulnRow {v} compact />{:else}<p class="empty small">{t('news.empty.first')}</p>{/each}
      </div>
    </section>
  </div>

  <section class="sec">
    <div class="sec-h"><h2>{t('home.system')}</h2></div>
    <dl class="kv">
      <div><dt>{t('home.docker')}</dt>
        <dd><span class="dot" class:on={st?.docker} class:off={st && !st.docker}></span>{st?.docker ? t('home.docker.ok') : t('home.docker.ko')}</dd></div>
      <div><dt>{t('home.memfree')}</dt><dd class="num">{st?.mem_free_mb ?? '–'} / {st?.mem_total_mb ?? '–'} MB</dd></div>
      <div><dt>{t('home.remote')}</dt><dd class="mono small">{st?.tailscale_ip ? `http://${st.tailscale_ip}:${st.port}` : '–'}</dd></div>
    </dl>
    {#if st && !st.docker}
      <p class="notice warn small" style="margin-top:12px">{t('set.docker.fix')} <code>sudo usermod -aG docker $USER</code></p>
    {/if}
  </section>
</div>

<style>
  .rank { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 14px; margin: 6px 0 0; color: var(--ink); max-width: none; }
  .rank .meter { width: 120px; }

  .next-b { display: flex; align-items: flex-start; gap: 18px; padding: 4px 0 2px; }
  .next-t { font-size: 1.375rem; font-weight: 700; letter-spacing: -0.01em; line-height: 1.2; margin: 1px 0 6px; }
  .next-t .code { font-size: 0.68em; margin-right: 0.55em; color: var(--ink-2); }
  .next-b p { margin: 0 0 10px; max-width: var(--measure); }
  .next-facts { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 18px; color: var(--ink-2); }
  .st { display: inline-flex; align-items: center; gap: 6px; }
  .go { align-self: center; flex: none; }

  .net { list-style: none; padding: 0; border-top: 1px solid var(--line); }
  .net li { display: grid; grid-template-columns: 24px minmax(120px, 210px) minmax(0, 1fr) auto; align-items: center; gap: 14px; padding: 10px 0; border-bottom: 1px solid var(--line); }
  .net-name { font-weight: 600; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .net-pts { text-align: right; white-space: nowrap; }
  .soon { margin: 10px 0 0; }

  .areas { list-style: none; padding: 0; display: grid; gap: 12px; }
  .areas li { display: grid; grid-template-columns: 96px minmax(0, 1fr) 80px; align-items: center; gap: 14px; }
  .areas li > span:last-child { text-align: right; }

  .acts { list-style: none; padding: 0; border-top: 1px solid var(--line); }
  .acts li { display: flex; align-items: center; gap: 12px; padding: 8px 0; border-bottom: 1px solid var(--line); font-size: 0.875rem; }
  .acts .code { color: var(--ink-2); }

  .vlist { border-top: 1px solid var(--line); }

  .kv { display: flex; flex-wrap: wrap; gap: 12px 40px; margin: 0; }
  .kv div { display: grid; gap: 3px; min-width: 0; }
  .kv dt { font-size: 0.75rem; font-weight: 600; color: var(--ink-3); }
  .kv dd { margin: 0; display: flex; align-items: center; gap: 7px; overflow-wrap: anywhere; }

  @media (max-width: 720px) {
    .next-b { flex-wrap: wrap; gap: 14px; }
    .next-b > .grow { flex-basis: calc(100% - 58px); }
    .go { width: 100%; }
    .next-t { font-size: 1.2rem; }
    .net li { grid-template-columns: 24px minmax(0, 1fr) auto; row-gap: 8px; }
    .net li :global(.track) { grid-column: 2 / -1; grid-row: 2; }
  }
</style>
