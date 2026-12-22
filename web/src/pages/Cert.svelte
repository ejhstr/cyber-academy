<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { t, tr, fmtDate } from '../lib/i18n.svelte.js'
  import { go } from '../lib/router.svelte.js'
  import Icon from '../components/Icon.svelte'
  import { confirmDialog } from '../components/Confirm.svelte'
  import Disclaimer from '../components/CertDisclaimer.svelte'

  let { id } = $props()
  let o = $state(null)
  let err = $state(false)
  let busy = $state(false)

  onMount(load)
  async function load() {
    try { o = await api.get('/api/exams/' + encodeURIComponent(id)) } catch { err = true }
  }

  let e = $derived(o?.exam)
  let prac = $derived(e?.kind === 'practical')
  let perLab = $derived(e?.simulation.per_lab || 5)
  // a practical simulation takes whole labs: per_lab questions from each
  let simLen = $derived(!o ? 0 : e.kind === 'practical'
    ? Math.min(o.labs, Math.floor(e.simulation.questions / (e.simulation.per_lab || 5))) * (e.simulation.per_lab || 5)
    : Math.min(o.bank, e.simulation.questions))
  let last = $derived(o?.sims?.[0])
  let best = $derived(o?.sims?.length ? Math.max(...o.sims.map((s) => s.pct)) : -1)

  function clock(sec) {
    const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60), s = sec % 60
    return (h ? h + ':' + String(m).padStart(2, '0') : m) + ':' + String(s).padStart(2, '0')
  }

  async function start(mode, domain = '') {
    if (busy) return
    if (mode === 'sim' && o.active_sim) {
      const ok = await confirmDialog({ title: t('cert.sim.restart.title'), body: t('cert.sim.restart.body'), ok: t('cert.sim.restart'), danger: true })
      if (!ok) return
    }
    busy = true
    try {
      const a = await api.post('/api/exams/' + encodeURIComponent(id) + '/start', { mode, domain })
      go(`certs/${id}/run/${a.id}`)
    } catch { busy = false }
  }

  // trend chart: simulations oldest -> newest, with the readiness line
  let points = $derived(o ? o.sims.slice().reverse() : [])
  const W = 560, H = 150, P = 22
  function px(i) { return points.length < 2 ? W / 2 : P + (i * (W - 2 * P)) / (points.length - 1) }
  function py(v) { return H - P - (v / 100) * (H - 2 * P) }
  let path = $derived(points.map((s, i) => (i ? 'L' : 'M') + px(i).toFixed(1) + ' ' + py(s.pct).toFixed(1)).join(' '))
</script>

<div class="page" data-line="certs">
  <a class="back small" href="#/certs"><Icon name="back" size={15} />{t('certs.title')}</a>

  {#if err}
    <p class="muted">{t('common.error')}</p>
  {:else if !o}
    <p class="muted">{t('common.loading')}</p>
  {:else}
    <header class="head">
      <div class="kick"><span class="badge">{e.vendor}</span><span class="code num">{e.code}</span></div>
      <h1>{e.name}</h1>
      <p class="muted">{tr(e.summary)}</p>
      {#if tr(e.note)}<p class="small faint">{tr(e.note)}</p>{/if}
      <p class="small faint num">{prac ? t('cert.questions.practical', { n: o.bank, l: o.labs }) : t('cert.questions', { n: o.bank })}</p>
    </header>

    <div class="grid">
      <section class="card sim">
        <h2>{t('cert.sim.title')}</h2>
        <p class="muted small">{prac
          ? t('cert.sim.desc.practical', { q: e.simulation.questions, l: Math.floor(e.simulation.questions / perLab), p: perLab, h: Math.round(e.simulation.minutes / 60) })
          : t('cert.sim.desc', { q: e.simulation.questions, m: e.simulation.minutes })}</p>
        {#if simLen < e.simulation.questions}
          <p class="warn small">{t('cert.sim.short', { n: simLen, q: e.simulation.questions })}</p>
        {/if}
        <div class="row">
          {#if o.active_sim}
            <a class="btn primary" href="#/certs/{id}/run/{o.active_sim.id}"><Icon name="play" size={15} />{t('cert.sim.resume')}</a>
            <span class="small muted num">{t('cert.sim.left', { t: clock(o.active_sim.remaining) })}{o.active_sim.paused ? ' (' + t('cert.sim.paused') + ')' : ''} · {o.active_sim.answered}/{o.active_sim.total}</span>
            <button class="btn ghost sm" disabled={busy} onclick={() => start('sim')}>{t('cert.sim.restart')}</button>
          {:else}
            <button class="btn primary" disabled={busy || !o.bank} onclick={() => start('sim')}><Icon name="clock" size={15} />{t('cert.sim.start')}</button>
          {/if}
        </div>
      </section>

      <section class="card ready-card">
        <h2>{t('cert.readiness')}</h2>
        {#if last}
          <div class="ready-row">
            <span class="big num">{last.pct}%</span>
            <span class="pill" class:ok={last.ready}>{last.ready ? t('certs.ready') : t('certs.notready')}</span>
          </div>
          <p class="small muted num">{t('certs.last')} · {t('certs.best', { n: best })}</p>
        {:else}
          <p class="muted small">{t('certs.nosim')}</p>
        {/if}
        <p class="small faint">{t('cert.readyrule', { p: e.simulation.ready_pct, d: e.simulation.ready_domain_pct })}</p>
        {#if e.simulation.score_note}<p class="tiny faint">{tr(e.simulation.score_note)}</p>{/if}
      </section>
    </div>

    <section class="block">
      <div class="block-head">
        <h2>{t('cert.practice.title')}</h2>
        <p class="muted small">{t(prac ? 'cert.practice.desc.practical' : 'cert.practice.desc', { n: e.practice_size })}</p>
      </div>
      <div class="row practice-actions">
        <button class="btn" disabled={busy || !o.bank} onclick={() => start('practice')}><Icon name="bolt" size={15} />{t('cert.practice.mixed')}</button>
        {#if o.active_practice}
          <a class="btn ghost" href="#/certs/{id}/run/{o.active_practice.id}">{t('cert.practice.resume', { n: o.active_practice.answered, m: o.active_practice.total })}</a>
        {/if}
      </div>
      <ul class="domains">
        {#each o.domains as d (d.id)}
          <li class="domain">
            <span class="d-id num">{d.id}</span>
            <div class="d-body">
              <b>{d.name}</b>
              <div class="d-meta tiny faint num">
                <span>{t('cert.domain.weight', { w: d.weight })}</span>
                <span>{t('cert.domain.seen', { s: d.seen, n: d.count })}</span>
                <span>{d.accuracy >= 0 ? t('cert.domain.acc', { a: d.accuracy }) : t('cert.domain.none')}</span>
              </div>
              <span class="bar" aria-hidden="true"><i style="width:{Math.max(0, d.accuracy)}%" class:low={d.accuracy >= 0 && d.accuracy < e.simulation.ready_domain_pct}></i></span>
            </div>
            <button class="btn sm" disabled={busy || !d.count} onclick={() => start('practice', d.id)}>{t('cert.practice.go')}</button>
          </li>
        {/each}
      </ul>
    </section>

    <section class="block">
      <h2>{t('cert.history')}</h2>
      {#if !o.sims.length}
        <p class="empty">{t('cert.history.empty')}</p>
      {:else}
        {#if points.length > 1}
          <svg class="trend" viewBox="0 0 {W} {H}" role="img" aria-label={t('cert.history')}>
            {#each [0, 50, 100] as g}
              <line x1={P} x2={W - P} y1={py(g)} y2={py(g)} class="grid-l" />
              <text x={2} y={py(g) + 4} class="axis">{g}</text>
            {/each}
            <line x1={P} x2={W - P} y1={py(e.simulation.ready_pct)} y2={py(e.simulation.ready_pct)} class="ready-l" />
            <path d={path} class="line" />
            {#each points as s, i}<circle cx={px(i)} cy={py(s.pct)} r="4" class="pt" class:ok={s.ready} />{/each}
          </svg>
        {/if}
        <ul class="sims">
          {#each o.sims as s (s.id)}
            <li>
              <a href="#/certs/{id}/report/{s.id}">
                <span class="num">{fmtDate(s.finished, true)}</span>
                <span class="grow"></span>
                <b class="num">{s.pct}%</b>
                <span class="num faint">{s.score}/{s.total}</span>
                <span class="pill sm" class:ok={s.ready}>{s.ready ? t('certs.ready') : t('certs.notready')}</span>
                <Icon name="chevron" size={14} />
              </a>
            </li>
          {/each}
        </ul>
      {/if}
    </section>

    {#if e.links.length}
      <section class="block">
        <h2>{t('cert.links')}</h2>
        <ul class="links">
          {#each e.links as l}
            <li><a href={l.url} target="_blank" rel="noopener noreferrer">{tr(l.label)}<Icon name="external" size={13} /></a></li>
          {/each}
        </ul>
      </section>
    {/if}

    <Disclaimer exams={[e]} />
  {/if}
</div>

<style>
  .back { display: inline-flex; align-items: center; gap: 4px; color: var(--ink-2); margin-bottom: 14px; }
  .head { margin-bottom: 22px; max-width: 760px; }
  .head h1 { margin: 6px 0 6px; }
  .head p { margin: 0 0 4px; }
  .kick { display: flex; align-items: center; gap: 10px; }
  .badge {
    font: 650 0.6875rem/1 var(--sans); text-transform: uppercase; letter-spacing: 0.045em;
    padding: 4px 7px; border-radius: 3px; color: var(--on); background: var(--c);
  }
  .code { font: 600 0.8125rem/1 var(--mono); color: var(--ink-2); }

  .grid { display: grid; gap: 14px; grid-template-columns: minmax(0, 3fr) minmax(0, 2fr); margin-bottom: 30px; }
  .card { background: var(--rail); border: 1px solid var(--line); border-radius: var(--r-l); padding: 16px 18px; }
  .card h2, .block h2 { font-size: 1.0625rem; font-weight: 700; margin: 0 0 6px; }
  .card p { margin: 0 0 12px; line-height: 1.5; }
  .sim { border-top: 3px solid var(--c); }
  .warn { color: var(--warn); }
  .ready-row { display: flex; align-items: center; gap: 12px; margin-bottom: 4px; }
  .big { font-size: 2.125rem; font-weight: 800; letter-spacing: -0.02em; }
  .pill {
    display: inline-flex; align-items: center; font: 650 0.75rem/1 var(--sans); padding: 5px 8px; border-radius: 99px;
    color: var(--ink-2); box-shadow: inset 0 0 0 1px var(--line-2); white-space: nowrap;
  }
  .pill.sm { font-size: 0.6875rem; padding: 4px 7px; }
  .pill.ok { color: var(--ok); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ok) 55%, transparent); }

  .block { margin-bottom: 30px; max-width: 900px; }
  .block-head p { margin: 0 0 12px; max-width: var(--measure); }
  .practice-actions { margin-bottom: 12px; }
  .domains { list-style: none; padding: 0; margin: 0; display: grid; gap: 8px; }
  .domain {
    display: flex; align-items: center; gap: 14px; background: var(--rail); border: 1px solid var(--line);
    border-radius: var(--r-l); padding: 12px 14px;
  }
  .d-id { flex: none; font: 700 0.8125rem/1 var(--mono); color: var(--c); width: 30px; }
  .d-body { flex: 1; min-width: 0; display: grid; gap: 5px; }
  .d-body b { font-weight: 650; font-size: 0.9375rem; }
  .d-meta { display: flex; flex-wrap: wrap; gap: 2px 12px; }
  .bar { display: block; height: 4px; border-radius: 99px; background: var(--line); overflow: hidden; }
  .bar i { display: block; height: 100%; background: var(--ok); border-radius: 99px; }
  .bar i.low { background: var(--warn); }

  .trend { width: 100%; max-width: 620px; height: auto; display: block; margin: 6px 0 12px; }
  .grid-l { stroke: var(--line); stroke-width: 1; }
  .ready-l { stroke: var(--ok); stroke-width: 1; stroke-dasharray: 4 4; opacity: 0.8; }
  .axis { fill: var(--ink-3); font: 500 10px var(--mono); }
  .line { fill: none; stroke: var(--c); stroke-width: 2; stroke-linejoin: round; }
  .pt { fill: var(--ground); stroke: var(--c); stroke-width: 2; }
  .pt.ok { stroke: var(--ok); }

  .sims { list-style: none; padding: 0; margin: 0; border-top: 1px solid var(--line); }
  .sims a {
    display: flex; align-items: center; gap: 12px; padding: 11px 4px; border-bottom: 1px solid var(--line);
    color: var(--ink); font-size: 0.875rem;
  }
  .sims a:hover { text-decoration: none; background: var(--raise); }
  .sims a :global(svg) { color: var(--ink-3); }

  .links { list-style: none; padding: 0; margin: 0; display: grid; gap: 6px; }
  .links a { display: inline-flex; align-items: center; gap: 6px; }

  @media (max-width: 860px) { .grid { grid-template-columns: 1fr; } }
  @media (max-width: 520px) {
    .domain { flex-wrap: wrap; }
    .domain .btn { margin-left: 44px; }
  }
</style>
