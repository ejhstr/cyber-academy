<script>
  // Result of a finished attempt. The page chrome follows the UI language; the question
  // review below it is exam content, so it stays in English.
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { t, tEn, tr, fmtDate } from '../lib/i18n.svelte.js'
  import { go, route } from '../lib/router.svelte.js'
  import Icon from '../components/Icon.svelte'
  import Disclaimer from '../components/CertDisclaimer.svelte'

  let { exam, id } = $props()
  let a = $state(null)
  let e = $state(null)
  let err = $state(false)
  let filter = $state('all')
  let busy = $state(false)
  const letters = 'ABCDEF'
  const words = ['zero', 'one', 'two', 'three', 'four', 'five', 'six']

  onMount(async () => {
    try {
      const [att, ov] = await Promise.all([
        api.get('/api/attempts/' + encodeURIComponent(id)),
        api.get('/api/exams/' + encodeURIComponent(exam)),
      ])
      if (att.status !== 'done') { go(`certs/${exam}/run/${id}`); return }
      a = att
      e = ov.exam
    } catch { err = true }
  })

  let r = $derived(a?.result)
  let isSim = $derived(a?.mode === 'sim')
  let shown = $derived(!a ? [] : a.items.filter((it) => filter === 'all' || (filter === 'wrong' ? !it.right : it.flagged)))
  let wrongN = $derived(a ? a.items.filter((it) => !it.right).length : 0)
  let flaggedN = $derived(a ? a.items.filter((it) => it.flagged).length : 0)
  let labTitle = $derived(Object.fromEntries((a?.labs || []).map((l) => [l.id, l.title.en || l.title.it])))

  async function again() {
    if (busy) return
    busy = true
    try {
      const n = await api.post('/api/exams/' + encodeURIComponent(exam) + '/start', { mode: a.mode, domain: a.domain })
      go(`certs/${exam}/run/${n.id}`)
    } catch { busy = false }
  }

  function optState(it, oi) {
    const correct = it.correct.includes(oi), chosen = it.chosen.includes(oi)
    if (correct && chosen) return 'correct'
    if (correct) return 'missed'
    if (chosen) return 'wrong'
    return ''
  }
</script>

{#snippet rich(str)}{#each (str || '').split('`') as part, i}{#if i % 2}<code>{part}</code>{:else}{part}{/if}{/each}{/snippet}

<div class="page" data-line="certs">
  <a class="back small" href="#/certs/{exam}"><Icon name="back" size={15} />{e ? e.name : t('certs.title')}</a>

  {#if err}
    <p class="muted">{t('common.error')}</p>
  {:else if !a || !e}
    <p class="muted">{t('common.loading')}</p>
  {:else}
    {#if route.query.get('timeup')}<p class="timeup" lang="en"><Icon name="clock" size={15} />{tEn('run.timeup')}</p>{/if}

    <header class="head">
      <span class="kicker">{isSim ? t('report.sim') : t('report.practice')} · {a.code}{a.domain_name ? ' · ' + a.domain_name : ''}</span>
      <div class="score-row">
        <span class="score num">{r.pct}%</span>
        {#if isSim}<span class="pill" class:ok={r.ready}>{r.ready ? t('certs.ready') : t('certs.notready')}</span>{/if}
      </div>
      <p class="muted num">{t('report.score', { n: r.score, m: r.total })} · {fmtDate(a.finished, true)}</p>
      {#if isSim}
        <p class="small faint">{t('cert.readyrule', { p: e.simulation.ready_pct, d: e.simulation.ready_domain_pct })}</p>
        {#if e.simulation.score_note}<p class="tiny faint">{tr(e.simulation.score_note)}</p>{/if}
      {/if}
    </header>

    <div class="cols">
      <section class="block">
        <h2>{t('report.domains')}</h2>
        <ul class="domains">
          {#each r.domains as d (d.id)}
            {@const low = d.pct < e.simulation.ready_domain_pct}
            <li>
              <div class="d-line">
                <span class="d-id num">{d.id}</span>
                <span class="grow" lang="en">{d.name}</span>
                <b class="num" class:low>{d.pct}%</b>
                <span class="num faint small">{d.right}/{d.total}</span>
              </div>
              <span class="bar" aria-hidden="true">
                <i style="width:{d.pct}%" class:low></i>
                <s style="left:{e.simulation.ready_domain_pct}%"></s>
              </span>
              {#if low}<span class="tiny warn">{t('report.below', { d: e.simulation.ready_domain_pct })}</span>{/if}
            </li>
          {/each}
        </ul>
      </section>

      <section class="block">
        <h2>{t('report.review')}</h2>
        {#if r.review.length}
          <p class="small muted">{t('report.review.sub')}</p>
          <ul class="review">
            {#each r.review as ref}
              <li>
                <a href={ref.href}>
                  <span class="rk tiny">{t('report.kind.' + ref.kind)}</span>
                  <span class="grow">{tr(ref.title)}</span>
                  <span class="tiny faint num">{ref.count === 1 ? t('report.review.one') : t('report.review.many', { n: ref.count })}</span>
                  <Icon name="chevron" size={14} />
                </a>
              </li>
            {/each}
          </ul>
        {:else}
          <p class="small faint">{wrongN ? t('report.review.empty') : t('report.review.perfect')}</p>
        {/if}
      </section>
    </div>

    <div class="row actions">
      <button class="btn primary" disabled={busy} onclick={again}>{isSim ? t('report.again.sim') : t('report.again.practice')}</button>
      <a class="btn" href="#/certs/{exam}">{t('report.back', { name: e.name })}</a>
    </div>

    <section class="block">
      <div class="q-head">
        <div>
          <h2>{t('report.questions')}</h2>
          <p class="small faint">{t('report.questions.sub')}</p>
        </div>
        <div class="seg" role="tablist">
          <button role="tab" aria-selected={filter === 'all'} class:on={filter === 'all'} onclick={() => (filter = 'all')}>{t('report.filter.all')} · {a.items.length}</button>
          <button role="tab" aria-selected={filter === 'wrong'} class:on={filter === 'wrong'} onclick={() => (filter = 'wrong')}>{t('report.filter.wrong')} · {wrongN}</button>
          {#if isSim}<button role="tab" aria-selected={filter === 'flagged'} class:on={filter === 'flagged'} onclick={() => (filter = 'flagged')}>{t('report.filter.flagged')} · {flaggedN}</button>{/if}
        </div>
      </div>

      <ol class="qs" lang="en">
        {#each shown as it (it.id)}
          <li class="q" data-ok={it.right}>
            <div class="q-meta tiny">
              <span class="num">#{it.n}</span>
              <b class:ok={it.right} class:bad={!it.right}>{it.right ? tEn('run.correct') : tEn('run.incorrect')}</b>
              <span class="num faint">{it.objective ? tEn('run.objective', { code: a.code + ' ' + it.objective }) : tEn('run.domain', { code: it.domain })}</span>
              {#if it.lab}<span class="faint">{tEn('run.inlab', { t: labTitle[it.lab] || it.lab })}</span>{/if}
              {#if it.flagged}<span class="flag"><Icon name="flag" size={12} />{tEn('run.flagged')}</span>{/if}
            </div>
            <p class="prompt">{@render rich(it.prompt)}</p>
            {#if it.output}<pre class="term">{it.output}</pre>{/if}
            {#if it.choose > 1}<p class="choose small">{tEn('run.choose', { n: words[it.choose] })}</p>{/if}
            {#if it.type === 'text'}
              <div class="typed small">
                <span><span class="faint">{tEn('run.youranswer')}</span> {#if it.text}<code class:bad={!it.right} class:ok={it.right}>{it.text}</code>{:else}<i class="faint">{tEn('run.noanswer')}</i>{/if}</span>
                {#if !it.right}<span><span class="faint">{tEn('run.expected')}</span> <code class="ok">{it.show}</code></span>{/if}
              </div>
            {/if}
            <ul class="opts">
              {#each it.options as opt, oi}
                {@const st = optState(it, oi)}
                <li data-state={st}>
                  <span class="letter">{letters[oi]}</span>
                  <span class="grow">{@render rich(opt)}
                    {#if it.why_opt && st}<span class="whyopt">{@render rich(it.why_opt[oi])}</span>{/if}
                  </span>
                  {#if st === 'correct' || st === 'missed'}<Icon name="check" size={15} />{:else if st === 'wrong'}<Icon name="x" size={15} />{/if}
                </li>
              {/each}
            </ul>
            <p class="why">{@render rich(it.why)}</p>
            {#if it.refs?.length}
              <div class="refs small"><span class="faint">{tEn('run.study')}:</span>{#each it.refs as ref}<a href={ref.href}>{ref.title.en || ref.title.it}</a>{/each}</div>
            {/if}
          </li>
        {/each}
      </ol>
    </section>

    <Disclaimer exams={[e]} />
  {/if}
</div>

<style>
  .back { display: inline-flex; align-items: center; gap: 4px; color: var(--ink-2); margin-bottom: 14px; }
  .typed { display: flex; flex-wrap: wrap; gap: 6px 18px; margin: 4px 0 8px; }
  .typed code.ok { color: var(--ok, #2f9e6b); }
  .typed code.bad { color: var(--danger); text-decoration: line-through; }
  .timeup { display: inline-flex; align-items: center; gap: 8px; color: var(--warn); font-weight: 600; margin: 0 0 14px; }
  .head { margin-bottom: 26px; max-width: 760px; }
  .kicker { display: block; font: 650 0.75rem/1.3 var(--sans); text-transform: uppercase; letter-spacing: 0.07em; color: var(--c); margin-bottom: 8px; }
  .score-row { display: flex; align-items: center; gap: 14px; }
  .score { font-size: clamp(2.5rem, 8vw, 3.25rem); font-weight: 800; letter-spacing: -0.03em; line-height: 1.1; }
  .head p { margin: 4px 0 0; }
  .pill {
    display: inline-flex; align-items: center; font: 650 0.8125rem/1 var(--sans); padding: 6px 10px; border-radius: 99px;
    color: var(--ink-2); box-shadow: inset 0 0 0 1px var(--line-2);
  }
  .pill.ok { color: var(--ok); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ok) 55%, transparent); }

  .cols { display: grid; gap: 28px; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); margin-bottom: 10px; }
  .block { margin-bottom: 28px; }
  .block h2 { font-size: 1.0625rem; font-weight: 700; margin: 0 0 8px; }
  .domains { list-style: none; padding: 0; margin: 0; display: grid; gap: 12px; }
  .d-line { display: flex; align-items: baseline; gap: 10px; font-size: 0.875rem; margin-bottom: 5px; }
  .d-id { font: 700 0.8125rem/1 var(--mono); color: var(--c); }
  .d-line b.low { color: var(--warn); }
  .bar { position: relative; display: block; height: 6px; border-radius: 99px; background: var(--line); }
  .bar i { display: block; height: 100%; border-radius: 99px; background: var(--ok); }
  .bar i.low { background: var(--warn); }
  .bar s { position: absolute; top: -3px; bottom: -3px; width: 2px; background: var(--ink-3); border-radius: 1px; }
  .warn { color: var(--warn); }

  .review { list-style: none; padding: 0; margin: 8px 0 0; border-top: 1px solid var(--line); }
  .review a { display: flex; align-items: center; gap: 10px; padding: 10px 4px; border-bottom: 1px solid var(--line); color: var(--ink); font-size: 0.875rem; }
  .review a:hover { text-decoration: none; background: var(--raise); }
  .review a :global(svg) { color: var(--ink-3); }
  .rk { font: 650 0.625rem/1 var(--sans); text-transform: uppercase; letter-spacing: 0.06em; color: var(--c); width: 52px; flex: none; }

  .actions { margin-bottom: 34px; }

  .q-head { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 12px; margin-bottom: 14px; }
  .q-head p { margin: 0; }
  .qs { list-style: none; padding: 0; margin: 0; display: grid; gap: 14px; max-width: 860px; }
  .q { background: var(--rail); border: 1px solid var(--line); border-left: 3px solid var(--line-2); border-radius: var(--r-l); padding: 14px 16px; }
  .q[data-ok='true'] { border-left-color: var(--ok); }
  .q[data-ok='false'] { border-left-color: var(--danger); }
  .q-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; margin-bottom: 8px; color: var(--ink-2); }
  .q-meta b.ok { color: var(--ok); }
  .q-meta b.bad { color: var(--danger); }
  .flag { display: inline-flex; align-items: center; gap: 3px; color: var(--warn); }
  .prompt { margin: 0 0 10px; font-weight: 600; line-height: 1.5; }
  code { font-family: var(--mono); background: var(--raise); padding: 0.1em 0.35em; border-radius: 3px; font-size: 0.88em; }
  .term {
    font-family: var(--mono); font-size: 0.8125rem; line-height: 1.5; background: var(--sunk); border: 1px solid var(--line);
    border-radius: var(--r); padding: 10px 12px; margin: 0 0 10px; overflow-x: auto; white-space: pre;
  }
  .choose { color: var(--c); font-weight: 650; margin: 0 0 8px; }
  .opts { list-style: none; padding: 0; margin: 0 0 10px; display: grid; gap: 5px; }
  .opts li { display: flex; align-items: flex-start; gap: 10px; padding: 7px 10px; border-radius: var(--r); border: 1px solid var(--line); font-size: 0.875rem; line-height: 1.45; }
  .letter { flex: none; font: 700 0.75rem/1.6 var(--mono); color: var(--ink-3); width: 14px; }
  .opts li[data-state='correct'] { border-color: var(--ok); background: color-mix(in srgb, var(--ok) 10%, transparent); }
  .opts li[data-state='missed'] { border-color: var(--ok); border-style: dashed; }
  .opts li[data-state='wrong'] { border-color: var(--danger); background: color-mix(in srgb, var(--danger) 9%, transparent); }
  .opts li[data-state='correct'] :global(svg), .opts li[data-state='missed'] :global(svg) { color: var(--ok); }
  .opts li[data-state='wrong'] :global(svg) { color: var(--danger); }
  .whyopt { display: block; color: var(--ink-2); font-size: 0.8125rem; margin-top: 3px; }
  .why { margin: 0; color: var(--ink-2); line-height: 1.55; font-size: 0.9063rem; }
  .refs { display: flex; flex-wrap: wrap; gap: 4px 12px; margin-top: 10px; }
  .refs a { font-weight: 600; }

  @media (max-width: 820px) { .cols { grid-template-columns: 1fr; } }
</style>
