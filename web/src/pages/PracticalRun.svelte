<script>
  // Runner for practical exams (eJPT style): typed answers about live labs, one lab at a
  // time, with the attacker terminal beside the questions. English only, like ExamRun.
  import { onMount, onDestroy } from 'svelte'
  import { api } from '../lib/api.js'
  import { tEn } from '../lib/i18n.svelte.js'
  import { go } from '../lib/router.svelte.js'
  import { app, refreshStatus } from '../lib/app.svelte.js'
  import Icon from '../components/Icon.svelte'
  import Terminal from '../components/Terminal.svelte'

  let { exam, id, attempt } = $props()

  let a = $state(attempt)
  let cur = $state(0) // index into a.labs
  let texts = $state({}) // qid -> input value
  let saved = $state({}) // qid -> value the server holds (simulation)
  let sending = $state('') // qid being sent
  let confirming = $state(false)
  let ask = $state(null) // {body, run} confirmation for starting a lab
  let labErr = $state('')
  let pausedLab = $state(false) // pausing stopped the running lab
  let wide = $state(true)
  let left = $state(-1)
  let endAt = 0
  let timer

  const enc = encodeURIComponent

  function init(v) {
    const tx = {}, sv = {}
    for (const it of v.items) { tx[it.id] = it.text || ''; sv[it.id] = it.text || '' }
    texts = tx
    saved = sv
  }

  onMount(() => {
    init(a)
    const open = a.labs.findIndex((l) => l.answered < l.questions)
    cur = open >= 0 ? open : 0
    if (isSim && a.status === 'active' && !a.paused) startClock(a.remaining)
    onResize()
    window.addEventListener('resize', onResize)
    window.addEventListener('keydown', onKey)
  })
  onDestroy(() => {
    clearInterval(timer)
    window.removeEventListener('resize', onResize)
    window.removeEventListener('keydown', onKey)
  })
  function onResize() { wide = window.innerWidth >= 1000 }

  function startClock(sec) {
    endAt = Date.now() + sec * 1000
    tick()
    clearInterval(timer)
    timer = setInterval(tick, 1000)
  }
  function tick() {
    left = Math.max(0, Math.round((endAt - Date.now()) / 1000))
    if (left === 0) { clearInterval(timer); finish(true) }
  }
  function clock(sec) {
    const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60), s = sec % 60
    return (h ? h + ':' + String(m).padStart(2, '0') : String(m).padStart(2, '0')) + ':' + String(s).padStart(2, '0')
  }

  let isSim = $derived(a.mode === 'sim')
  let lab = $derived(a.labs[cur])
  let items = $derived(a.items.filter((it) => it.lab === lab?.id))
  let answered = $derived(a.items.filter((it) => (isSim ? (saved[it.id] || '') !== '' : it.revealed)).length)
  let labAnswered = (l) => a.items.filter((it) => it.lab === l.id && (isSim ? (saved[it.id] || '') !== '' : it.revealed)).length
  let practiceDone = $derived(!isSim && a.status === 'done')

  // the lab's start job and state, from the global status poll
  let op = $derived(app.status?.op?.lab_id === lab?.id ? app.status.op : null)
  let opRunning = $derived(!!op && !op.done)
  let running = $derived(app.status?.running_lab === lab?.id && !opRunning)
  let otherRunning = $derived(app.status?.running_lab && app.status.running_lab !== lab?.id)

  async function startLab(params = '?switch=1') {
    labErr = ''
    try {
      await api.post(`/api/labs/${enc(lab.id)}/start${params}`)
      await refreshStatus()
    } catch (e) {
      if (e.code === 'low_memory') {
        ask = { body: tEn('run.lab.lowmem', { free: e.data.free_mb, need: e.data.need_mb }), run: () => startLab(params + '&force=1') }
      } else labErr = e.message || tEn('run.error')
    }
  }

  // simulation: answers are saved when the field loses focus or on Enter; empty clears
  async function save(it) {
    const v = (texts[it.id] || '').trim()
    if (!isSim || a.status !== 'active' || a.paused || v === (saved[it.id] || '')) return
    sending = it.id
    try {
      await api.post(`/api/attempts/${enc(id)}/answer`, { q: it.id, text: v })
      saved = { ...saved, [it.id]: v }
    } catch (e) {
      if (e.code === 'time_over') go(`certs/${exam}/report/${id}`)
      else if (e.code === 'paused') await reload()
    }
    sending = ''
  }

  async function submit(it) {
    const v = (texts[it.id] || '').trim()
    if (isSim || it.revealed || !v || sending) return
    sending = it.id
    try {
      const r = await api.post(`/api/attempts/${enc(id)}/answer`, { q: it.id, text: v })
      const i = a.items.findIndex((x) => x.id === it.id)
      a.items[i] = { ...r, n: it.n }
      if (a.items.every((x) => x.revealed)) await reload()
    } catch {}
    sending = ''
  }

  async function reload() {
    try { a = await api.get(`/api/attempts/${enc(id)}`) } catch {}
  }

  async function pause(on) {
    try {
      const v = await api.post(`/api/attempts/${enc(id)}/pause`, { on })
      a = v
    } catch { return }
    if (on) {
      clearInterval(timer)
      left = a.remaining
      // free the memory while away: stop the lab if it belongs to this exam
      const r = app.status?.running_lab
      if (r && a.labs.some((l) => l.id === r)) {
        try { await api.post(`/api/labs/${enc(r)}/stop`); pausedLab = true; refreshStatus() } catch {}
      }
    } else {
      pausedLab = false
      startClock(a.remaining)
    }
  }

  async function finish(timeUp = false) {
    confirming = false
    clearInterval(timer)
    try { await api.post(`/api/attempts/${enc(id)}/finish`) } catch {}
    go(`certs/${exam}/report/${id}${timeUp ? '?timeup=1' : ''}`)
  }

  async function again() {
    try {
      const n = await api.post(`/api/exams/${enc(exam)}/start`, { mode: a.mode, domain: a.domain })
      go(`certs/${exam}/run/${n.id}`)
    } catch {}
  }

  function pick(i) {
    cur = i
    document.querySelector('.prun .qcol')?.scrollTo({ top: 0 })
  }
  function close() { go(`certs/${exam}`) }

  function onKey(e) {
    if (e.key !== 'Escape') return
    if (ask) ask = null
    else if (confirming) confirming = false
  }

  function onEnter(e, it, i) {
    if (e.key !== 'Enter') return
    e.preventDefault()
    if (!isSim) { submit(it); return }
    save(it)
    document.getElementById('ans-' + (items[i + 1]?.id || ''))?.focus()
  }
</script>

{#snippet rich(str)}{#each (str || '').split('`') as part, i}{#if i % 2}<code>{part}</code>{:else}{part}{/if}{/each}{/snippet}

<div class="prun" data-line="certs" lang="en">
  <header class="bar">
    <div class="b-title">
      <b>{a.code}</b>
      <span>{isSim ? tEn('run.sim') : tEn('run.practice') + (a.domain_name ? ' · ' + a.domain_name : '')}</span>
    </div>
    {#if isSim && a.status === 'active'}
      <div class="clock num" class:low={left >= 0 && left < 1800 && !a.paused} class:held={a.paused} aria-label={tEn('run.left')}
        title={a.pausable ? tEn('run.clock.pausable') : tEn('run.clock')}>
        <Icon name="clock" size={15} />{clock(Math.max(0, a.paused ? a.remaining : left))}
      </div>
      {#if a.pausable && !a.paused}
        <button class="btn ghost sm" onclick={() => pause(true)}><Icon name="pause" size={14} /><span class="hide-sm">{tEn('run.pause')}</span></button>
      {/if}
    {/if}
    <button class="x" onclick={close} aria-label={tEn('run.close')} title={tEn('run.close')}><Icon name="x" size={20} /></button>
  </header>

  {#if a.status === 'abandoned'}
    <div class="mid"><p>{tEn('run.error')}</p><button class="btn" onclick={close}>{tEn('run.back')}</button></div>
  {:else if practiceDone}
    <div class="scroll"><div class="inner done">
      <span class="kicker">{tEn('run.done')}</span>
      <div class="score num">{a.result.pct}%</div>
      <p class="sub">{tEn('run.score', { n: a.result.score, m: a.result.total })}</p>
      <div class="btns">
        <button class="btn primary" onclick={again}>{tEn('run.again')}</button>
        <a class="btn" href="#/certs/{exam}/report/{id}">{tEn('run.review')}</a>
        <button class="btn ghost" onclick={close}>{tEn('run.back')}</button>
      </div>
    </div></div>
  {:else if a.paused}
    <div class="mid paused">
      <Icon name="pause" size={28} />
      <h1>{tEn('run.paused')}</h1>
      <p>{tEn('run.paused.body', { t: clock(a.remaining) })}</p>
      {#if pausedLab}<p class="faint small">{tEn('run.paused.lab')}</p>{/if}
      <div class="btns">
        <button class="btn primary" onclick={() => pause(false)}><Icon name="play" size={15} />{tEn('run.resume')}</button>
        <button class="btn ghost" onclick={close}>{tEn('run.back')}</button>
      </div>
    </div>
  {:else if lab}
    {#if a.labs.length > 1}
      <nav class="labs" aria-label={tEn('run.labs')}>
        {#each a.labs as l, i (l.id)}
          {@const n = labAnswered(l)}
          <button class="lab-tab" class:on={i === cur} class:full={n === l.questions} aria-current={i === cur ? 'true' : undefined} onclick={() => pick(i)}>
            <span class="num">{tEn('run.lab', { n: i + 1 })}</span>
            <b class="num">{n}/{l.questions}</b>
          </button>
        {/each}
      </nav>
    {/if}

    <div class="work" class:wide>
      <div class="qcol">
        <section class="labcard">
          <div class="lc-top">
            <span class="kicker">{tEn('run.lab.of', { n: cur + 1, m: a.labs.length })}</span>
            {#if running}<span class="pill ok"><span class="dot"></span>{tEn('run.lab.running')}</span>{/if}
          </div>
          <!-- in a simulation the lab's title would give the vulnerability away -->
          <h1>{isSim ? tEn('run.target', { s: lab.scope.join(', ') }) : lab.title.en || lab.title.it}</h1>
          <p class="scope"><span class="faint">{tEn('run.scope')}</span>{#each lab.scope as s}<code>{s}</code>{/each}</p>
          {#if !running}
            {#if app.status && !app.status.docker}
              <p class="warn small">{tEn('run.lab.nodocker')}</p>
            {:else}
              <div class="lc-act">
                <button class="btn primary" disabled={opRunning || a.status !== 'active'} onclick={() => startLab()}>
                  <Icon name="play" size={15} />{opRunning ? tEn('run.lab.starting') : tEn('run.lab.start')}
                </button>
                {#if otherRunning && !opRunning}<span class="small faint">{tEn('run.lab.other')}</span>{/if}
              </div>
            {/if}
          {/if}
          {#if op && op.kind !== 'stop'}
            <div class="op" class:bad={op.error} role="status">
              <span class="mono tiny">{op.done ? (op.error ? tEn('run.error') : tEn('run.lab.ready')) : op.stage}</span>
              {#if !op.done}<p class="tiny faint">{tEn('run.lab.first')}</p>{/if}
              {#if op.error && op.log?.length}<pre class="log">{op.log.slice(-8).join('\n')}</pre>{/if}
            </div>
          {/if}
          {#if labErr}<p class="warn small">{labErr}</p>{/if}
          <p class="tiny faint">{tEn('run.hint')}</p>
        </section>

        <ol class="qs">
          {#each items as it, i (it.id)}
            <li class="q" data-ok={it.revealed ? it.right : undefined}>
              <div class="q-top tiny"><span class="num">{tEn('run.q', { n: it.n, m: a.items.length })}</span>
                {#if isSim && (saved[it.id] || '') !== ''}<span class="saved"><Icon name="check" size={12} />{tEn('run.saved')}</span>{/if}
              </div>
              <label class="prompt" for="ans-{it.id}">{@render rich(it.prompt)}</label>
              {#if it.output}<pre class="term">{it.output}</pre>{/if}
              <div class="ans">
                <input id="ans-{it.id}" class="mono" type="text" autocomplete="off" autocapitalize="off" spellcheck="false"
                  maxlength="200" placeholder={it.placeholder || tEn('run.answer')} bind:value={texts[it.id]}
                  disabled={it.revealed || a.status !== 'active'} onblur={() => save(it)} onkeydown={(e) => onEnter(e, it, i)} />
                {#if !isSim && !it.revealed}
                  <button class="btn primary" disabled={sending === it.id || !(texts[it.id] || '').trim()} onclick={() => submit(it)}>{tEn('run.check')}</button>
                {/if}
              </div>
              {#if it.revealed}
                <div class="verdict" data-ok={it.right}>
                  <b>{it.right ? tEn('run.correct') : tEn('run.incorrect')}</b>
                  {#if !it.right}<span class="small">{tEn('run.expected')} <code>{it.show}</code></span>{/if}
                  <p class="why">{@render rich(it.why)}</p>
                  {#if it.refs?.length}
                    <div class="refs"><span class="faint small">{tEn('run.study')}</span>{#each it.refs as r}<a href={r.href}>{r.title.en || r.title.it}</a>{/each}</div>
                  {/if}
                </div>
              {/if}
            </li>
          {/each}
        </ol>
      </div>

      <div class="tcol">
        {#if running}
          <!-- fill the column: top bar, lab tabs, footer and the terminal's own bar -->
          <Terminal session="exam" en height={wide ? `calc(100dvh - ${a.labs.length > 1 ? 252 : 200}px)` : '420px'} />
        {:else}
          <div class="tph faint small"><Icon name="terminal" size={22} /><span>{tEn('run.terminal.off')}</span></div>
        {/if}
      </div>
    </div>

    <footer class="foot">
      {#if a.labs.length > 1}
        <button class="btn ghost" disabled={cur === 0} onclick={() => pick(cur - 1)}><Icon name="back" size={15} /><span class="hide-sm">{tEn('run.prevlab')}</span></button>
      {/if}
      <span class="small faint num">{isSim ? tEn('run.answered', { n: answered, m: a.items.length }) : tEn('run.score.live', { n: answered, m: a.items.length })}</span>
      <span class="grow"></span>
      {#if cur < a.labs.length - 1}
        <button class="btn" onclick={() => pick(cur + 1)}>{tEn('run.nextlab')}<Icon name="chevron" size={15} /></button>
      {/if}
      {#if isSim}
        <button class="btn primary" onclick={() => (confirming = true)}>{tEn('run.finish')}</button>
      {/if}
    </footer>
  {/if}

  {#if confirming}
    <div class="backdrop" role="presentation" onclick={() => (confirming = false)}>
      <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="psub" tabindex="-1" onclick={(e) => e.stopPropagation()} onkeydown={() => {}}>
        <h2 id="psub">{tEn('run.confirm.title')}</h2>
        <p>{tEn('run.confirm.text', { u: a.items.length - answered })}</p>
        <div class="d-btns">
          <button class="btn" onclick={() => (confirming = false)}>{tEn('run.confirm.cancel')}</button>
          <button class="btn primary" onclick={() => finish(false)}>{tEn('run.confirm.ok')}</button>
        </div>
      </div>
    </div>
  {/if}
  {#if ask}
    <div class="backdrop" role="presentation" onclick={() => (ask = null)}>
      <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="pask" tabindex="-1" onclick={(e) => e.stopPropagation()} onkeydown={() => {}}>
        <h2 id="pask">{tEn('run.lab.start')}</h2>
        <p>{ask.body}</p>
        <div class="d-btns">
          <button class="btn" onclick={() => (ask = null)}>{tEn('run.confirm.cancel')}</button>
          <button class="btn primary" onclick={() => { const r = ask.run; ask = null; r() }}>{tEn('run.lab.start')}</button>
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .prun {
    position: fixed; inset: 0; z-index: 100; display: flex; flex-direction: column;
    background: #0b0c0e; color: #f1f1ed; font-family: var(--sans);
    --edge: #2a2d33; --panel: #16181c; --ink2: #b6b8b2; --ink3: #8b8e88;
    --ok: #49c387; --bad: #ff6b6b; --warn: #e8a33d; --c: #9479ff; --on: #0b0c0e;
  }
  .faint { color: var(--ink3); }
  .grow { flex: 1; }
  .warn { color: var(--warn); }
  code { font-family: var(--mono); background: rgba(255, 255, 255, 0.1); padding: 0.1em 0.35em; border-radius: 3px; font-size: 0.88em; }

  .bar {
    flex: none; display: flex; align-items: center; gap: 10px;
    padding: calc(env(safe-area-inset-top) + 10px) 14px 10px 18px; border-bottom: 1px solid var(--edge);
  }
  .b-title { flex: 1; min-width: 0; display: flex; align-items: baseline; gap: 10px; overflow: hidden; white-space: nowrap; }
  .b-title b { font: 700 0.875rem/1 var(--mono); color: var(--c); }
  .b-title span { color: var(--ink2); font-size: 0.875rem; overflow: hidden; text-overflow: ellipsis; }
  .clock {
    display: inline-flex; align-items: center; gap: 6px; font: 650 0.9375rem/1 var(--mono);
    padding: 7px 10px; border-radius: var(--r); background: var(--panel); border: 1px solid var(--edge);
  }
  .clock.low { color: var(--warn); border-color: color-mix(in srgb, var(--warn) 55%, var(--edge)); }
  .clock.held { color: var(--ink3); }
  .x {
    flex: none; width: 36px; height: 36px; display: inline-flex; align-items: center; justify-content: center;
    border-radius: 50%; border: 0; background: rgba(255, 255, 255, 0.08); color: #f1f1ed; cursor: pointer;
  }
  .x:hover { background: rgba(255, 255, 255, 0.16); }
  .btn { background: transparent; color: #f1f1ed; border-color: var(--edge); }
  .btn:hover:not(:disabled) { background: rgba(255, 255, 255, 0.07); border-color: var(--ink3); }
  .btn.ghost { border-color: transparent; color: var(--ink2); }
  .btn.primary { background: var(--c); border-color: var(--c); color: var(--on); }
  .btn.primary:hover:not(:disabled) { filter: brightness(1.08); background: var(--c); }

  .mid { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; padding: 24px; text-align: center; }
  .mid h1 { font-size: 1.375rem; margin: 4px 0 0; }
  .mid p { margin: 0; max-width: 460px; color: var(--ink2); line-height: 1.5; }
  .paused :global(svg) { color: var(--c); }
  .scroll { flex: 1; overflow-y: auto; }
  .inner { width: 100%; max-width: 720px; margin: 0 auto; padding: 26px 22px 40px; }

  .labs { flex: none; display: flex; gap: 6px; overflow-x: auto; padding: 8px 14px; border-bottom: 1px solid var(--edge); scrollbar-width: thin; }
  .lab-tab {
    flex: none; display: inline-flex; align-items: center; gap: 8px; padding: 6px 10px; border-radius: var(--r);
    border: 1px solid var(--edge); background: transparent; color: var(--ink2); font-size: 0.8125rem; cursor: pointer;
  }
  .lab-tab b { color: var(--ink3); font-weight: 600; }
  .lab-tab.full b { color: var(--ok); }
  .lab-tab.on { border-color: var(--c); color: #f1f1ed; background: color-mix(in srgb, var(--c) 14%, transparent); }

  .work { flex: 1; min-height: 0; overflow-y: auto; }
  .work.wide { display: grid; grid-template-columns: minmax(360px, 0.85fr) minmax(0, 1.15fr); overflow: hidden; }
  .qcol { padding: 20px 20px 32px; }
  .wide .qcol { overflow-y: auto; border-right: 1px solid var(--edge); }
  .tcol { padding: 0 14px 20px; }
  .wide .tcol { padding: 14px; overflow: hidden; }
  .tph {
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; text-align: center;
    min-height: 160px; height: 100%; border: 1px dashed var(--edge); border-radius: var(--r-l); padding: 20px;
  }

  .labcard { background: var(--panel); border: 1px solid var(--edge); border-radius: var(--r-l); padding: 14px 16px; margin-bottom: 18px; }
  .lc-top { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
  .kicker { font: 650 0.6875rem/1.2 var(--sans); text-transform: uppercase; letter-spacing: 0.08em; color: var(--c); }
  .labcard h1 { font-size: 1.125rem; margin: 6px 0 8px; line-height: 1.3; }
  .scope { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin: 0 0 12px; font-size: 0.875rem; }
  .lc-act { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin-bottom: 10px; }
  .pill { display: inline-flex; align-items: center; gap: 6px; font-size: 0.75rem; font-weight: 600; padding: 3px 8px; border-radius: 999px; border: 1px solid var(--edge); }
  .pill.ok { color: var(--ok); border-color: color-mix(in srgb, var(--ok) 45%, var(--edge)); }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: currentColor; }
  .op { margin: 0 0 10px; padding: 8px 10px; border-radius: var(--r); background: rgba(255, 255, 255, 0.04); }
  .op p { margin: 4px 0 0; }
  .op.bad { color: var(--bad); }
  .log { margin: 6px 0 0; font: 0.75rem/1.45 var(--mono); white-space: pre-wrap; color: var(--ink2); max-height: 140px; overflow: auto; }
  .labcard > .tiny { margin: 0; }

  .qs { list-style: none; margin: 0; padding: 0; display: grid; gap: 14px; }
  .q { padding: 14px 0 0; border-top: 1px solid var(--edge); }
  .q-top { display: flex; align-items: center; gap: 10px; color: var(--ink3); text-transform: uppercase; letter-spacing: 0.05em; font-weight: 600; margin-bottom: 6px; }
  .saved { display: inline-flex; align-items: center; gap: 3px; color: var(--ok); text-transform: none; letter-spacing: 0; }
  .prompt { display: block; font-size: 1rem; font-weight: 600; line-height: 1.45; margin-bottom: 10px; }
  .term {
    font-family: var(--mono); font-size: 0.8125rem; line-height: 1.5; color: #d7f0e0; background: #06201a;
    border: 1px solid #0e3a2d; border-radius: var(--r-l); padding: 10px 12px; margin: 0 0 10px; overflow-x: auto; white-space: pre;
  }
  .ans { display: flex; gap: 8px; }
  .ans input {
    flex: 1; min-width: 0; height: 40px; padding: 0 12px; border-radius: var(--r); border: 1px solid var(--edge);
    background: #0f1114; color: #f1f1ed; font-size: 0.9375rem;
  }
  .ans input:focus { outline: none; border-color: var(--c); box-shadow: 0 0 0 3px color-mix(in srgb, var(--c) 25%, transparent); }
  .ans input:disabled { opacity: 0.85; }
  .q[data-ok='true'] input { border-color: color-mix(in srgb, var(--ok) 60%, var(--edge)); }
  .q[data-ok='false'] input { border-color: color-mix(in srgb, var(--bad) 60%, var(--edge)); }
  .verdict { margin-top: 10px; padding: 10px 12px; border-radius: var(--r-l); background: var(--panel); border: 1px solid var(--edge); }
  .verdict b { margin-right: 8px; }
  .verdict[data-ok='true'] b { color: var(--ok); }
  .verdict[data-ok='false'] b { color: var(--bad); }
  .why { margin: 6px 0 0; color: #e2e3de; line-height: 1.5; font-size: 0.9063rem; }
  .refs { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; margin-top: 8px; }
  .refs a { color: var(--c); font-size: 0.875rem; font-weight: 600; }

  .foot {
    flex: none; display: flex; align-items: center; gap: 8px; border-top: 1px solid var(--edge);
    padding: 10px 14px calc(env(safe-area-inset-bottom) + 10px);
  }

  .done .kicker { display: inline-block; margin-bottom: 12px; }
  .score { font-size: clamp(2.5rem, 10vw, 3.5rem); font-weight: 800; letter-spacing: -0.03em; }
  .sub { color: var(--ink2); margin: 4px 0 20px; }
  .btns { display: flex; flex-wrap: wrap; justify-content: center; gap: 10px; margin-top: 8px; }
  .done .btns { justify-content: flex-start; }

  .backdrop { position: absolute; inset: 0; z-index: 10; background: rgba(0, 0, 0, 0.6); display: grid; place-items: center; padding: 16px; }
  .dialog { width: min(420px, 100%); background: var(--panel); border: 1px solid var(--edge); border-radius: var(--r-l); padding: 20px; }
  .dialog h2 { font-size: 1.125rem; margin: 0 0 8px; }
  .dialog p { color: var(--ink2); margin: 0 0 18px; line-height: 1.5; }
  .d-btns { display: flex; justify-content: flex-end; gap: 10px; }

  @media (max-width: 560px) { .hide-sm { display: none; } .qcol { padding: 16px 14px 24px; } }
</style>
