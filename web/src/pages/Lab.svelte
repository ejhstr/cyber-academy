<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { markdown, markdownInline } from '../lib/markdown.js'
  import { app, refreshStatus } from '../lib/app.svelte.js'
  import { t, tr } from '../lib/i18n.svelte.js'
  import { lineOf, stationCode, stationName } from '../lib/lines.js'
  import Icon from '../components/Icon.svelte'
  import Level from '../components/Level.svelte'
  import Terminal from '../components/Terminal.svelte'
  import Band from '../components/Band.svelte'
  import Track from '../components/Track.svelte'
  import { confirmDialog } from '../components/Confirm.svelte'

  let { id } = $props()
  let url = $derived('/api/labs/' + encodeURIComponent(id))
  let d = $state(null)
  let line = $state([]) // the other stations of this lab's line, for the track
  let err = $state('')
  let flag = $state('')
  let flagMsg = $state(null)
  let answers = $state({})
  let qMsg = $state({})
  let busy = $state(false)
  let showTerm = $state(false)
  let showLesson = $state(null) // null = auto (open until first start)
  let report = $state('')
  let reportMsg = $state('')
  let now = $state(Date.now())
  let loadedAt = $state(Date.now())

  async function load() {
    try {
      d = await api.get(url)
      loadedAt = Date.now()
      if (!report) report = d.report || ''
      err = ''
      loadLine()
    } catch (e) { err = e.message }
  }
  async function loadLine() {
    try { line = await api.get('/api/labs?path=' + encodeURIComponent(d.lab.path)) } catch {}
  }
  onMount(() => {
    load()
    const iv = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(iv)
  })

  // exam countdown: server gives seconds left at load time; tick locally only while running
  let timeLeft = $derived.by(() => {
    if (!d || d.time_left < 0) return -1
    const run = d.state.status === 'running' ? Math.floor((now - loadedAt) / 1000) : 0
    return Math.max(0, d.time_left - run)
  })
  function hms(sec) {
    const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60), x = sec % 60
    return (h ? h + ':' : '') + String(m).padStart(2, '0') + ':' + String(x).padStart(2, '0')
  }
  let lessonOpen = $derived(showLesson ?? (d ? d.state.status === 'stopped' && !d.earned : false))

  async function saveReport() {
    try {
      const r = await api.post(`${url}/report`, { text: report })
      reportMsg = t('lab.report.saved', { n: r.points })
      await load() // in an exam the points found now have their names
      if (r.points) refreshStatus()
    } catch (e) { reportMsg = e.code === 'time_over' ? t('lab.exam.over') : e.message }
  }

  // op = start/stop/reset job of THIS lab, from the global status poll
  let op = $derived(app.status?.op?.lab_id === id ? app.status.op : null)
  let opRunning = $derived(op && !op.done)
  let lastDone = ''
  $effect(() => {
    if (op?.done && op.started !== lastDone) {
      lastDone = op.started
      load()
      if (!op.error && op.kind !== 'stop') showTerm = true
    }
  })

  let status = $derived(d?.state?.status || 'stopped')
  let path = $derived(d ? lineOf(d.lab.path) : null)

  async function act(kind, params = '') {
    busy = true
    err = ''
    try {
      await api.post(`${url}/${kind}${params}`)
      await refreshStatus()
    } catch (e) {
      if (e.code === 'other_running') {
        if (await confirmDialog({ title: t('lab.start'), body: t('lab.switch', { id: e.data.lab }) })) {
          return act(kind, params ? params + '&switch=1' : '?switch=1')
        }
      } else if (e.code === 'low_memory') {
        if (await confirmDialog({ title: t('lab.start'), body: t('lab.lowmem', { need: e.data.need_mb, free: e.data.free_mb }), danger: true })) {
          return act(kind, params ? params + '&force=1' : '?force=1')
        }
      } else {
        err = e.message
      }
    } finally { busy = false }
  }

  async function reset() {
    let body = t('lab.reset.confirm')
    if (d.reset_penalty) body += ' ' + t('lab.reset.penalty', { n: d.reset_penalty })
    if (await confirmDialog({ title: t('lab.reset'), body, danger: true, ok: t('lab.reset') })) act('reset')
  }

  async function submitFlag(e) {
    e.preventDefault()
    if (!flag.trim()) return
    let r
    try { r = await api.post(`${url}/flag`, { flag }) } catch (e) {
      flagMsg = { ok: false, text: e.code === 'time_over' ? t('lab.exam.over') : e.message }
      return
    }
    flagMsg = r.correct
      ? { ok: true, text: r.already ? t('lab.flag.already') : d.surrendered ? t('lab.flag.ok.sol') : t('lab.flag.ok', { n: r.points }) }
      : { ok: false, text: t('lab.flag.wrong') }
    if (r.correct) { flag = ''; load(); refreshStatus() }
  }

  async function answer(q, e) {
    e.preventDefault()
    let r
    try { r = await api.post(`${url}/answer`, { id: q.id, answer: answers[q.id] || '' }) } catch (e) {
      qMsg[q.id] = { ok: false, text: e.code === 'time_over' ? t('lab.exam.over') : e.message }
      return
    }
    qMsg[q.id] = r.correct ? { ok: true, text: d.surrendered ? t('lab.flag.ok.sol') : t('lab.answer.ok', { n: r.points }) } : { ok: false, text: t('lab.answer.wrong') }
    if (r.correct) { load(); refreshStatus() }
  }

  async function surrender() {
    const kind = d.lab.path === 'ingresso' ? 'placement' : d.lab.exam ? 'exam' : 'lab'
    if (!(await confirmDialog({ title: t('lab.giveup.title'), body: t('lab.giveup.' + kind), danger: true, ok: t('lab.giveup') }))) return
    try { await api.post(`${url}/surrender`) } catch (e) { err = e.message; return }
    await load()
    refreshStatus()
    setTimeout(() => document.getElementById('solution')?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 50)
  }
  let solution = $derived(d ? markdown(tr(d.solution)) : '')
  let complete = $derived(!!d && d.flags.length > 0 && d.flags.every((f) => d.solved_flags[f.id]))
  const sol = (kind, ref) => d?.solved_sol?.[kind + ':' + ref]
  let flagsDone = $derived(d ? d.flags.filter((f) => d.solved_flags[f.id]).length : 0)
  let qDone = $derived(d ? d.questions.filter((q) => d.solved_questions[q.id]).length : 0)

  async function hint() {
    if (!(await confirmDialog({ title: t('lab.hints.want'), body: t('lab.hints.confirm', { n: d.hint_next_cost }), ok: t('lab.hints.want') }))) return
    await api.post(`${url}/hint`)
    await load()
    refreshStatus()
  }

  let briefing = $derived(d ? markdown(tr(d.briefing)) : '')
  let hintsMsg = $derived(!d ? '' : d.surrendered ? '' : d.lab.exam ? t('lab.hints.off.exam') : app.settings.hardcore ? t('lab.hints.off.hardcore') : '')
</script>

{#if err && !d}
  <div class="page"><p class="notice bad">{err}</p></div>
{/if}

{#if d}
  <div class="lab" data-line={d.lab.path}>
    <Band chip={path?.order ?? ''} code={stationCode(d.lab)} title={stationName(d.lab)}
      side={path ? t('line.name', { name: tr(path.title) }) : ''} sideHref={path ? '#/paths/' + path.id : ''} />

    <div class="page">
      {#if line.length > 1}
        <div class="track-wrap"><Track labs={line} current={id} /></div>
      {/if}

      <div class="intro">
        <p class="summary">{tr(d.lab.summary)}</p>
        {#if d.lab.exam || d.surrendered || d.lab.tested_out || d.lab.tags?.length}
          <div class="row tight">
            {#if d.lab.exam}<span class="tag warn"><Icon name="clock" size={12} />{t('labs.exam')}</span>{/if}
            {#if d.surrendered}<span class="tag bad"><Icon name="flag" size={12} />{t('lab.giveup.done')}</span>{/if}
            {#if d.lab.tested_out}<span class="tag ok"><Icon name="check" size={12} />{t('labs.testedout')}</span>{/if}
            {#each d.lab.tags || [] as tag}<span class="tag code">{tag}</span>{/each}
          </div>
        {/if}
      </div>

      <div class="controls">
        <div class="row tight actions">
          {#if status === 'running'}
            <button class="btn" disabled={busy || opRunning} onclick={() => act('stop')}><Icon name="pause" size={16} />{t('lab.pause')}</button>
          {:else}
            <button class="btn primary" disabled={busy || opRunning || !app.status?.docker} onclick={() => act('start')}>
              <Icon name="play" size={16} />{status === 'paused' ? t('lab.resume') : t('lab.start')}
            </button>
          {/if}
          <button class="btn danger" disabled={busy || opRunning || status === 'stopped'} onclick={reset}>
            <Icon name="reset" size={16} />{t('lab.reset')}
          </button>
        </div>
        <dl class="facts">
          <div><dt>{t('lab.state')}</dt>
            <dd><span class="dot" class:on={status === 'running'} class:warn={status === 'paused'}></span>{t('status.' + status)}</dd></div>
          <div><dt>{t('labs.difficulty')}</dt><dd><Level level={d.lab.level} score={d.lab.score} /></dd></div>
          <div><dt>{t('lab.progress')}</dt><dd class="num">{Math.max(d.earned, 0)} / {d.lab.max} {t('common.pts')}</dd></div>
          <div><dt>{t('lab.resources')}</dt><dd class="num">{d.lab.hosts} {t(d.lab.hosts === 1 ? 'labs.host' : 'labs.hosts')} · ~{d.lab.memory_mb} MB</dd></div>
        </dl>
      </div>
      <p class="tiny faint idle num">{t('lab.resets')}: {d.state.resets} · {t('lab.idle', { n: app.status?.idle_minutes ?? 60 })}</p>

      {#if err}<p class="notice bad small gap">{err}</p>{/if}
      {#if app.status && !app.status.docker}
        <p class="notice warn small gap">{t('set.docker.fix')} <code>sudo usermod -aG docker $USER</code></p>
      {/if}
      {#if op}
        <div class="op gap" class:bad={op.error} role="status">
          <div class="op-h">
            {#if !op.done}<span class="busy" aria-hidden="true"><i></i></span>
            {:else}<Icon name={op.error ? 'alert' : 'check'} size={16} />{/if}
            <b>{op.done ? (op.error ? t('common.error') : t('lab.op.done')) : t('lab.op')}</b>
            <span class="faint mono tiny ellipsis grow">{op.stage}</span>
          </div>
          {#if !op.done}<p class="small faint" style="margin:6px 0 0">{t('lab.op.first')}</p>{/if}
          {#if op.log?.length}<pre class="log">{op.log.slice(-14).join('\n')}</pre>{/if}
        </div>
      {/if}
      {#if timeLeft >= 0}
        <div class="exam gap" class:over={timeLeft === 0}>
          <Icon name="clock" size={18} />
          <div class="grow">
            <b>{t('lab.exam.time')}</b>
            <div class="small muted">{timeLeft === 0 ? t('lab.exam.over') : status === 'running' ? t('lab.exam.rules') : t('lab.exam.paused')}</div>
          </div>
          <span class="clock num" role="timer">{hms(timeLeft)}</span>
        </div>
      {/if}

      <div class="cols">
        <div class="col-main">
          {#if tr(d.lesson)}
            <section class="sec o-lesson">
              <div class="sec-h"><h2>{t('lab.lesson')}</h2>
                <button class="btn sm ghost" aria-expanded={lessonOpen} onclick={() => (showLesson = !lessonOpen)}>
                  <Icon name={lessonOpen ? 'chev-up' : 'chev-down'} size={15} />{lessonOpen ? t('lab.lesson.hide') : t('lab.lesson.show')}
                </button>
              </div>
              {#if lessonOpen}<div class="prose">{@html markdown(tr(d.lesson))}</div>{/if}
            </section>
          {/if}

          <section class="sec o-brief">
            <div class="sec-h"><h2>{t('lab.briefing')}</h2></div>
            <div class="prose">{@html briefing}</div>
            {#if d.networks.length}
              <h3 class="sub-h">{t('lab.scope')}</h3>
              <table class="scope">
                <thead><tr><th>{t('lab.net')}</th><th>{t('lab.subnet')}</th><th>{t('lab.attackerip')}</th></tr></thead>
                <tbody>
                  {#each d.networks as n}<tr><td>{n.name}</td><td class="mono">{n.subnet}</td><td class="mono">{n.attacker_ip}</td></tr>{/each}
                </tbody>
              </table>
            {/if}
          </section>

          {#if solution || d.surrendered}
            <section class="sec o-sol" id="solution">
              <div class="sec-h"><h2>{t('lab.solution')}</h2>
                {#if d.surrendered}<span class="tag bad">{t('lab.giveup.done')}</span>{/if}</div>
              <p class="small muted">{solution ? (d.surrendered ? t('lab.solution.sub') : t('lab.solution.review')) : t('lab.solution.none')}</p>
              {#if solution}<div class="prose">{@html solution}</div>{/if}
            </section>
          {/if}

          <section class="sec o-term">
            <div class="sec-h"><h2>{t('lab.terminal')}</h2>
              {#if !showTerm}<button class="btn sm" onclick={() => (showTerm = true)}><Icon name="terminal" size={15} />{t('term.connect')}</button>{/if}
            </div>
            {#if status !== 'running'}<p class="small faint">{t('lab.term.hint')}</p>{/if}
            {#if showTerm}<Terminal session={'lab'} height="440px" />{/if}
          </section>

          {#if d.findings.length}
            <section class="sec o-report">
              <div class="sec-h"><h2>{t('lab.report')}</h2></div>
              <p class="small muted">{t('lab.report.sub')}</p>
              <label class="vh" for="lab-report">{t('lab.report')}</label>
              <textarea id="lab-report" class="report mono" rows="14" bind:value={report} placeholder={t('lab.report.ph')} spellcheck="true"></textarea>
              <div class="row" style="margin-top:10px">
                <button class="btn primary" onclick={saveReport} disabled={timeLeft === 0}>{t('lab.report.save')}</button>
                {#if reportMsg}<span class="small muted" role="status">{reportMsg}</span>{/if}
              </div>
              <h3 class="sub-h">{t('lab.report.check')}</h3>
              <ul class="stops">
                {#each d.findings as f}
                  <li class:done={d.covered?.[f.id]} class:sol={sol('finding', f.id)}>
                    <span class="stop" aria-hidden="true"></span>
                    <span class="grow" class:faint={!f.title}>{f.title ? tr(f.title) : t('lab.report.hidden')}{#if d.covered?.[f.id]}<span class="vh">, {t('lab.done')}</span>{/if}</span>
                    <span class="pts num">{sol('finding', f.id) ? t('lab.withsol') : f.points}</span>
                  </li>
                {/each}
              </ul>
              <p class="tiny faint" style="margin:10px 0 0">{t('lab.report.note')}</p>
            </section>
          {/if}
        </div>

        <div class="col-side">
          <section class="sec o-flags">
            <div class="sec-h"><h2>{t('lab.flags')}</h2><span class="small faint num">{flagsDone}/{d.flags.length}</span></div>
            <ul class="stops">
              {#each d.flags as f}
                <li class:done={d.solved_flags[f.id]} class:sol={sol('flag', f.id)}>
                  <span class="stop" aria-hidden="true"></span>
                  <span class="grow">{tr(f.title) || f.id}{#if d.solved_flags[f.id]}<span class="vh">, {t('lab.done')}</span>{/if}</span>
                  <span class="pts num">{sol('flag', f.id) ? t('lab.withsol') : f.points}</span>
                </li>
              {/each}
            </ul>
            <form class="inline-form" onsubmit={submitFlag}>
              <label class="vh" for="lab-flag">{t('lab.flags')}</label>
              <input id="lab-flag" type="text" class="grow mono" placeholder={t('lab.flag.ph')} bind:value={flag} autocomplete="off" autocapitalize="off" spellcheck="false" />
              <button class="btn primary" type="submit">{t('lab.flag.submit')}</button>
            </form>
            {#if flagMsg}
              <p class="msg small" class:okc={flagMsg.ok} class:badc={!flagMsg.ok} role="status">
                <Icon name={flagMsg.ok ? 'check' : 'x'} size={15} />{flagMsg.text}</p>
            {/if}
          </section>

          {#if d.questions.length}
            <section class="sec o-q">
              <div class="sec-h"><h2>{t('lab.questions')}</h2><span class="small faint num">{qDone}/{d.questions.length}</span></div>
              <div class="qs">
                {#each d.questions as q}
                  {@const solved = d.solved_questions[q.id] || sol('question', q.id)}
                  <form class="q" class:done={d.solved_questions[q.id]} class:sol={sol('question', q.id)} onsubmit={(e) => answer(q, e)}>
                    <div class="q-h"><span class="stop" aria-hidden="true"></span>
                      <span class="grow">{tr(q.prompt)}{#if solved}<span class="vh">, {t('lab.done')}</span>{/if}</span>
                      <span class="pts num">{sol('question', q.id) ? t('lab.withsol') : q.points}</span></div>
                    {#if !solved}
                      <div class="inline-form">
                        <label class="vh" for="q-{q.id}">{tr(q.prompt)}</label>
                        <input id="q-{q.id}" type="text" class="grow" placeholder={q.placeholder || ''} bind:value={answers[q.id]} autocomplete="off" autocapitalize="off" spellcheck="false" />
                        <button class="btn" type="submit">{t('lab.answer')}</button>
                      </div>
                      {#if qMsg[q.id]}
                        <p class="msg small" class:okc={qMsg[q.id].ok} class:badc={!qMsg[q.id].ok} role="status">
                          <Icon name={qMsg[q.id].ok ? 'check' : 'x'} size={14} />{qMsg[q.id].text}</p>
                      {/if}
                    {/if}
                  </form>
                {/each}
              </div>
            </section>
          {/if}

          {#if d.hints_total || hintsMsg}
            <section class="sec o-hints">
              <div class="sec-h"><h2>{t('lab.hints')}</h2><span class="small faint num">{d.hints.length}/{d.hints_total}</span></div>
              {#if hintsMsg}
                <p class="small muted">{hintsMsg}</p>
              {:else}
                {#if d.hints.length}
                  <ol class="hints">
                    {#each d.hints as h, i}
                      <li>
                        <span class="hn num">{i + 1}</span>
                        <div class="grow prose small">{@html markdownInline(tr(h.text))}</div>
                        {#if !d.surrendered}<span class="pts num">−{h.cost}</span>{/if}
                      </li>
                    {/each}
                  </ol>
                {/if}
                {#if d.hints.length < d.hints_total}
                  {#if !d.hints.length}<p class="small muted">{t('lab.hints.locked')}</p>{/if}
                  <button class="btn sm" onclick={hint}><Icon name="unlock" size={15} />{t('lab.hints.want')} <span class="num faint">−{d.hint_next_cost}</span></button>
                {:else if d.hints_total}<p class="small faint" style="margin:10px 0 0">{t('lab.hints.none')}</p>{/if}
              {/if}
            </section>
          {/if}

          {#if d.guides?.length}
            <section class="sec o-guides">
              <div class="sec-h"><h2>{t('lab.guides')}</h2></div>
              <ul class="links">
                {#each d.guides as g}
                  <li><a href="#/guides/{g.id}"><Icon name="book" size={15} /><span class="grow">{tr(g.title)}</span>
                    {#if g.minutes}<span class="small faint nowrap num">{t('guides.min', { n: g.minutes })}</span>{/if}</a></li>
                {/each}
              </ul>
            </section>
          {/if}

          {#if !d.surrendered && !complete}
            <section class="sec o-giveup">
              <div class="sec-h"><h2>{t('lab.giveup.stuck')}</h2></div>
              <p class="small muted">{t('lab.giveup.sub')}</p>
              <button class="btn danger sm" onclick={surrender}><Icon name="flag" size={15} />{t('lab.giveup')}</button>
            </section>
          {/if}
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  .lab .page { padding-top: 24px; }
  .track-wrap { margin: 0 0 22px; }
  .intro { display: grid; gap: 10px; margin-bottom: 20px; }
  .summary { font-size: 1.0625rem; color: var(--ink-2); max-width: var(--measure); margin: 0; }

  .controls {
    display: flex; align-items: center; justify-content: space-between; gap: 14px 32px; flex-wrap: wrap;
    padding: 14px 0; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line);
  }
  .facts { display: flex; flex-wrap: wrap; gap: 8px 32px; margin: 0; }
  .facts div { display: grid; gap: 3px; }
  .facts dt { font-size: 0.75rem; color: var(--ink-3); font-weight: 600; }
  .facts dd { margin: 0; display: flex; align-items: center; gap: 7px; font-size: 0.875rem; white-space: nowrap; }
  .idle { margin: 8px 0 0; }
  .gap { margin-top: 14px; }

  .op { border: 1px solid var(--line-2); background: var(--sunk); border-radius: var(--r-l); padding: 11px 13px; }
  .op.bad { border-color: color-mix(in srgb, var(--danger) 50%, transparent); }
  .op.bad .op-h b { color: var(--danger); }
  .op-h { display: flex; align-items: center; gap: 10px; min-width: 0; }
  .log { margin: 8px 0 0; max-height: 220px; overflow: auto; font-size: 0.75rem; line-height: 1.5; color: var(--ink-2); white-space: pre-wrap; word-break: break-all; }
  /* a short train moving along the line while the job runs */
  .busy { position: relative; width: 34px; height: 4px; border-radius: 2px; background: color-mix(in srgb, var(--cg) 30%, var(--sunk)); overflow: hidden; flex: none; }
  .busy i { position: absolute; top: 0; bottom: 0; left: 0; width: 12px; border-radius: 2px; background: var(--cg); animation: run 1.1s cubic-bezier(0.45, 0, 0.55, 1) infinite alternate; }
  @keyframes run { to { transform: translateX(22px); } }

  .exam { display: flex; align-items: center; gap: 12px; padding: 12px 14px; border-radius: var(--r-l);
    border: 1px solid color-mix(in srgb, var(--warn) 45%, transparent); background: color-mix(in srgb, var(--warn) 6%, transparent); color: var(--warn); }
  .exam b { color: var(--ink); }
  .exam.over { color: var(--danger); border-color: color-mix(in srgb, var(--danger) 45%, transparent); background: color-mix(in srgb, var(--danger) 6%, transparent); }
  .clock { font-size: 1.5rem; font-weight: 700; color: var(--ink); }

  .cols { display: grid; grid-template-columns: minmax(0, 1fr) 340px; gap: 56px; align-items: start; margin-top: 32px; }
  .col-main, .col-side { min-width: 0; }
  .sub-h { font-size: 0.9375rem; margin: 22px 0 8px; }

  .scope { border-collapse: collapse; font-size: 0.875rem; width: 100%; max-width: 560px; }
  .scope th { text-align: left; font-size: 0.75rem; font-weight: 600; color: var(--ink-3); padding: 0 16px 6px 0; border-bottom: 1px solid var(--line-2); }
  .scope td { padding: 7px 16px 7px 0; border-bottom: 1px solid var(--line); }

  /* flags, questions and report checks: stations, filled once reached */
  .stops { list-style: none; margin: 0; padding: 0; border-top: 1px solid var(--line); }
  .stops li { display: flex; align-items: center; gap: 10px; padding: 8px 0; border-bottom: 1px solid var(--line); font-size: 0.9063rem; }
  .stop { width: 12px; height: 12px; border-radius: 50%; border: 3px solid var(--cg); background: var(--ground); flex: none; box-sizing: border-box; }
  .done .stop { background: var(--cg); }
  .done > .grow, .q.done .q-h .grow { color: var(--ink-2); }
  .sol .stop { border-color: var(--warn); background: var(--warn); }
  .pts { font-size: 0.8125rem; color: var(--ink-3); white-space: nowrap; }
  .sol .pts { color: var(--warn); }
  .inline-form { display: flex; gap: 6px; margin-top: 12px; }
  .inline-form input { flex: 1 1 auto; }
  .msg { display: flex; align-items: flex-start; gap: 6px; margin: 8px 0 0; }
  .msg :global(svg) { margin-top: 2px; }

  .qs { display: grid; border-top: 1px solid var(--line); }
  .q { padding: 11px 0 12px; border-bottom: 1px solid var(--line); }
  .q-h { display: flex; align-items: flex-start; gap: 10px; font-size: 0.9063rem; }
  .q-h .stop { margin-top: 4px; }
  .q .inline-form { margin-top: 9px; padding-left: 22px; }
  .q .msg { padding-left: 22px; }

  .hints { list-style: none; margin: 0 0 12px; padding: 0; border-top: 1px solid var(--line); }
  .hints li { display: flex; align-items: flex-start; gap: 10px; padding: 9px 0; border-bottom: 1px solid var(--line); }
  .hn { width: 20px; height: 20px; flex: none; display: grid; place-items: center; border-radius: 3px; background: var(--raise); font-size: 0.75rem; font-weight: 650; }
  .links { list-style: none; margin: 0; padding: 0; border-top: 1px solid var(--line); }
  .links a { display: flex; align-items: center; gap: 10px; padding: 9px 0; border-bottom: 1px solid var(--line); font-size: 0.9063rem; }
  .links a :global(svg) { color: var(--ink-3); }
  .links a:hover { text-decoration: none; }
  .links a:hover .grow { text-decoration: underline; text-decoration-color: var(--ink-3); }

  .report { width: 100%; min-height: 260px; font-family: var(--mono); font-size: 0.875rem; line-height: 1.55; resize: vertical; margin-top: 4px; }
  .o-lesson .prose, .o-sol .prose { font-size: 1rem; }
  .prose :global(h2) { font-size: 1.0625rem; }
  .prose :global(h3) { font-size: 0.9688rem; }

  @media (max-width: 980px) {
    /* one column: interleave so flags sit right after the terminal */
    .cols { display: flex; flex-direction: column; align-items: stretch; gap: 32px; }
    .col-main, .col-side { display: contents; }
    .cols .sec { margin-top: 0; }
    .o-lesson { order: 1; } .o-brief { order: 2; } .o-sol { order: 3; } .o-term { order: 4; } .o-flags { order: 5; }
    .o-q { order: 6; } .o-hints { order: 7; } .o-report { order: 8; } .o-guides { order: 9; } .o-giveup { order: 10; }
  }
  @media (max-width: 720px) {
    .lab .page { padding-top: 16px; }
    .track-wrap { margin-bottom: 18px; }
    .controls { gap: 14px; }
    .actions { width: 100%; }
    .actions .btn { flex: 1 1 auto; }
    .facts { display: grid; grid-template-columns: 1fr 1fr; gap: 12px 16px; width: 100%; }
  }
</style>
