<script>
  // The test runner. Everything inside a test is English only, like the real exams:
  // strings come from tEn(), never from the UI language.
  import { onMount, onDestroy } from 'svelte'
  import { api } from '../lib/api.js'
  import { tEn } from '../lib/i18n.svelte.js'
  import { go } from '../lib/router.svelte.js'
  import Icon from '../components/Icon.svelte'
  import PracticalRun from './PracticalRun.svelte'

  let { exam, id } = $props()

  let a = $state(null) // attempt view
  let err = $state('')
  let idx = $state(0)
  let sel = $state({}) // qid -> [display positions] (current selection)
  let sending = $state(false)
  let showGrid = $state(false)
  let confirming = $state(false)
  let left = $state(-1) // seconds
  let endAt = 0
  let timer

  const words = ['zero', 'one', 'two', 'three', 'four', 'five', 'six']
  const letters = 'ABCDEF'

  onMount(async () => {
    document.body.classList.add('flash-lock')
    window.addEventListener('keydown', onKey)
    await load()
  })
  onDestroy(() => {
    document.body.classList.remove('flash-lock')
    window.removeEventListener('keydown', onKey)
    clearInterval(timer)
  })

  async function load() {
    try {
      a = await api.get('/api/attempts/' + encodeURIComponent(id))
    } catch { err = tEn('run.error'); return }
    if (a.status === 'done' && a.mode === 'sim') { go(`certs/${exam}/report/${id}`); return }
    if (a.kind === 'practical') return // PracticalRun takes over
    const s = {}
    for (const it of a.items) s[it.id] = it.chosen.slice()
    sel = s
    const firstOpen = a.items.findIndex((it) => (a.mode === 'practice' ? !it.revealed : !it.chosen.length))
    idx = firstOpen >= 0 ? firstOpen : 0
    if (a.mode === 'sim' && a.status === 'active') startClock(a.remaining)
  }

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

  let item = $derived(a ? a.items[idx] : null)
  let isSim = $derived(a?.mode === 'sim')
  let answeredCount = $derived(a ? a.items.filter((it) => (isSim ? (sel[it.id] || []).length === it.choose : it.revealed)).length : 0)
  let flaggedCount = $derived(a ? a.items.filter((it) => it.flagged).length : 0)
  let practiceDone = $derived(a && !isSim && a.status === 'done')

  function toggle(oi) {
    if (!item || sending || item.revealed || a.status !== 'active') return
    const cur = sel[item.id] || []
    let next
    if (item.choose === 1) next = [oi]
    else if (cur.includes(oi)) next = cur.filter((x) => x !== oi)
    else if (cur.length < item.choose) next = [...cur, oi].sort((x, y) => x - y)
    else return
    sel = { ...sel, [item.id]: next }
    if (isSim) saveSim(item, next)
  }

  // simulation: an answer is saved once complete, and cleared if it becomes incomplete again
  async function saveSim(it, next) {
    const complete = next.length === it.choose
    if (!complete && !it.chosen.length) return
    try {
      await api.post('/api/attempts/' + encodeURIComponent(id) + '/answer', { q: it.id, choice: complete ? next : [] })
      it.chosen = complete ? next.slice() : []
    } catch (e) {
      if (e.code === 'time_over') go(`certs/${exam}/report/${id}`)
    }
  }

  async function submitPractice() {
    const cur = sel[item.id] || []
    if (sending || cur.length !== item.choose) return
    sending = true
    try {
      const v = await api.post('/api/attempts/' + encodeURIComponent(id) + '/answer', { q: item.id, choice: cur })
      a.items[idx] = { ...v, n: item.n }
      if (a.items.every((it) => it.revealed)) a = await api.get('/api/attempts/' + encodeURIComponent(id))
    } catch {}
    sending = false
  }

  async function toggleFlag() {
    if (!item || a.status !== 'active') return
    const on = !item.flagged
    try {
      await api.post('/api/attempts/' + encodeURIComponent(id) + '/flag', { q: item.id, on })
      a.items[idx].flagged = on
    } catch {}
  }

  async function finish(timeUp = false) {
    confirming = false
    clearInterval(timer)
    try { await api.post('/api/attempts/' + encodeURIComponent(id) + '/finish') } catch {}
    go(`certs/${exam}/report/${id}${timeUp ? '?timeup=1' : ''}`)
  }

  async function again() {
    try {
      const n = await api.post('/api/exams/' + encodeURIComponent(exam) + '/start', { mode: a.mode, domain: a.domain })
      go(`certs/${exam}/run/${n.id}`)
    } catch {}
  }

  function move(d) {
    if (!a) return
    idx = Math.max(0, Math.min(a.items.length - 1, idx + d))
    showGrid = false
    document.querySelector('.runner .body')?.scrollTo({ top: 0 })
  }
  function close() { go(`certs/${exam}`) }

  function onKey(e) {
    if (a?.kind === 'practical') return
    if (!a || confirming) {
      if (confirming && e.key === 'Escape') confirming = false
      return
    }
    if (e.key === 'Escape') { showGrid ? (showGrid = false) : close(); return }
    if (e.target instanceof HTMLButtonElement && (e.key === 'Enter' || e.key === ' ')) return
    const n = parseInt(e.key, 10)
    if (n >= 1 && n <= 6 && item && n <= item.options.length) { toggle(n - 1); return }
    if (isSim) {
      if (e.key === 'ArrowRight') move(1)
      else if (e.key === 'ArrowLeft') move(-1)
    } else if (e.key === 'Enter' && item) {
      if (!item.revealed) submitPractice()
      else if (idx < a.items.length - 1) move(1)
    }
  }

  function optState(it, oi) {
    if (!it.revealed) return (sel[it.id] || []).includes(oi) ? 'picked' : ''
    const correct = it.correct.includes(oi)
    const chosen = it.chosen.includes(oi)
    if (correct && chosen) return 'correct'
    if (correct) return 'missed'
    if (chosen) return 'wrong'
    return ''
  }
</script>

{#snippet rich(str)}{#each (str || '').split('`') as part, i}{#if i % 2}<code>{part}</code>{:else}{part}{/if}{/each}{/snippet}

{#if a?.kind === 'practical' && !(a.status === 'done' && a.mode === 'sim')}
  <PracticalRun {exam} {id} attempt={a} />
{:else}
<div class="runner" data-line="certs" lang="en">
  <header class="bar">
    <div class="b-title">
      <b>{a ? a.code : ''}</b>
      <span>{a ? (isSim ? tEn('run.sim') : tEn('run.practice') + (a.domain_name ? ' · ' + a.domain_name : '')) : ''}</span>
    </div>
    {#if a && isSim && a.status === 'active'}
      <div class="clock num" class:low={left >= 0 && left < 300} title={tEn('run.clock')} aria-label={tEn('run.left')}>
        <Icon name="clock" size={15} />{clock(Math.max(0, left))}
      </div>
    {/if}
    <button class="x" onclick={close} aria-label={tEn('run.close')} title={isSim ? tEn('run.clock') : tEn('run.close')}><Icon name="x" size={20} /></button>
  </header>

  {#if err}
    <div class="mid"><p>{err}</p><button class="btn" onclick={close}>{tEn('run.back')}</button></div>
  {:else if !a}
    <div class="mid faint">{tEn('run.loading')}</div>
  {:else if a.status === 'abandoned'}
    <div class="mid"><p>{tEn('run.error')}</p><button class="btn" onclick={close}>{tEn('run.back')}</button></div>
  {:else if practiceDone}
    <div class="body"><div class="inner done">
      <span class="kicker">{tEn('run.done')}</span>
      <div class="score num">{a.result.pct}%</div>
      <p class="sub">{tEn('run.score', { n: a.result.score, m: a.result.total })}</p>
      <div class="dom-list">
        {#each a.result.domains as d}
          <div class="dom"><span class="num">{d.id}</span><span class="grow">{d.name}</span><b class="num">{d.right}/{d.total}</b></div>
        {/each}
      </div>
      <div class="btns">
        <button class="btn primary" onclick={again}>{tEn('run.again')}</button>
        <a class="btn" href="#/certs/{exam}/report/{id}">{tEn('run.review')}</a>
        <button class="btn ghost" onclick={close}>{tEn('run.back')}</button>
      </div>
    </div></div>
  {:else if item}
    <div class="progress" aria-hidden="true"><i style="width:{((idx + 1) / a.items.length) * 100}%"></i></div>
    <div class="body">
      <div class="inner">
        <div class="q-top">
          <span>{tEn('run.q', { n: idx + 1, m: a.items.length })}</span>
          {#if isSim}<span class="faint">· {tEn('run.answered', { n: answeredCount, m: a.items.length })}</span>{/if}
          {#if item.flagged}<span class="flagged"><Icon name="flag" size={13} />{tEn('run.flagged')}</span>{/if}
        </div>

        <h1 class="prompt">{@render rich(item.prompt)}</h1>
        {#if item.output}<pre class="term">{item.output}</pre>{/if}
        {#if item.choose > 1}<p class="choose">{tEn('run.choose', { n: words[item.choose] })}</p>{/if}

        <div class="opts" role={item.choose > 1 ? 'group' : 'radiogroup'}>
          {#each item.options as opt, oi}
            {@const st = optState(item, oi)}
            <button class="opt" data-state={st} class:multi={item.choose > 1}
              role={item.choose > 1 ? 'checkbox' : 'radio'}
              aria-checked={(item.revealed ? item.chosen : sel[item.id] || []).includes(oi)}
              disabled={item.revealed || a.status !== 'active'} onclick={() => toggle(oi)}>
              <span class="letter">{letters[oi]}</span>
              <span class="otext">{@render rich(opt)}</span>
              <span class="mark">
                {#if st === 'correct' || st === 'missed'}<Icon name="check" size={16} />{:else if st === 'wrong'}<Icon name="x" size={16} />{/if}
              </span>
            </button>
            {#if item.revealed && item.why_opt && (st === 'correct' || st === 'wrong' || st === 'missed')}
              <p class="whyopt" data-tone={st === 'wrong' ? 'bad' : 'ok'}>{@render rich(item.why_opt[oi])}</p>
            {/if}
          {/each}
        </div>

        {#if item.revealed}
          <div class="verdict" data-ok={item.right}>
            <b>{item.right ? tEn('run.correct') : tEn('run.incorrect')}</b>
            <span class="obj num">{tEn('run.objective', { code: a.code + ' ' + item.objective })}</span>
            <p class="why">{@render rich(item.why)}</p>
            {#if item.refs?.length}
              <div class="refs">
                <span class="faint small">{tEn('run.study')}</span>
                {#each item.refs as r}<a href={r.href}>{r.title.en || r.title.it}</a>{/each}
              </div>
            {/if}
          </div>
        {/if}
      </div>
    </div>

    <footer class="foot">
      {#if isSim}
        <button class="btn ghost" disabled={idx === 0} onclick={() => move(-1)}><Icon name="back" size={15} />{tEn('run.prev')}</button>
        <button class="btn ghost flag" class:on={item.flagged} onclick={toggleFlag} aria-pressed={item.flagged} aria-label={tEn('run.flag')}><Icon name="flag" size={15} /><span class="hide-sm">{tEn('run.flag')}</span></button>
        <button class="btn ghost" onclick={() => (showGrid = !showGrid)} aria-expanded={showGrid} aria-label={tEn('run.review')}><Icon name="search" size={15} /><span class="hide-sm">{tEn('run.review')}</span></button>
        <span class="grow"></span>
        {#if idx < a.items.length - 1}
          <button class="btn" onclick={() => move(1)}>{tEn('run.nextq')}<Icon name="chevron" size={15} /></button>
        {:else}
          <button class="btn primary" onclick={() => (confirming = true)}>{tEn('run.finish')}</button>
        {/if}
      {:else if !item.revealed}
        <span class="grow"></span>
        <button class="btn primary" disabled={sending || (sel[item.id] || []).length !== item.choose} onclick={submitPractice}>{tEn('run.submit')}</button>
      {:else}
        <span class="grow"></span>
        {#if idx < a.items.length - 1}
          <button class="btn primary" onclick={() => move(1)}>{tEn('run.next')}<Icon name="chevron" size={15} /></button>
        {/if}
      {/if}
    </footer>

    {#if showGrid && isSim}
      <div class="grid-panel" role="dialog" aria-label={tEn('run.review')}>
        <div class="gp-head">
          <b>{tEn('run.answered', { n: answeredCount, m: a.items.length })}</b>
          <button class="x sm" onclick={() => (showGrid = false)} aria-label={tEn('run.close')}><Icon name="x" size={16} /></button>
        </div>
        <div class="cells">
          {#each a.items as it, i}
            <button class="cell num" class:done={(sel[it.id] || []).length === it.choose} class:flag={it.flagged} class:cur={i === idx}
              onclick={() => { idx = i; showGrid = false }}>{i + 1}</button>
          {/each}
        </div>
        <div class="legend tiny">
          <span><i class="sw done"></i>{tEn('run.leg.answered')}</span>
          <span><i class="sw flag"></i>{tEn('run.leg.flagged')}</span>
          <span><i class="sw"></i>{tEn('run.leg.open')}</span>
        </div>
        <button class="btn primary wide" onclick={() => (confirming = true)}>{tEn('run.finish')}</button>
      </div>
    {/if}
  {/if}

  {#if confirming && a}
    <div class="backdrop" role="presentation" onclick={() => (confirming = false)}>
      <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="sub-title" tabindex="-1"
        onclick={(e) => e.stopPropagation()} onkeydown={() => {}}>
        <h2 id="sub-title">{tEn('run.confirm.title')}</h2>
        <p>{tEn('run.confirm.body', { u: a.items.length - answeredCount, f: flaggedCount })}</p>
        <div class="d-btns">
          <button class="btn" onclick={() => (confirming = false)}>{tEn('run.confirm.cancel')}</button>
          <button class="btn primary" onclick={() => finish(false)}>{tEn('run.confirm.ok')}</button>
        </div>
      </div>
    </div>
  {/if}
</div>
{/if}

<style>
  .runner {
    position: fixed; inset: 0; z-index: 100; display: flex; flex-direction: column;
    background: #0b0c0e; color: #f1f1ed; font-family: var(--sans);
    --edge: #2a2d33; --panel: #16181c; --ink2: #b6b8b2; --ink3: #8b8e88;
    --ok: #49c387; --bad: #ff6b6b; --warn: #e8a33d; --c: #9479ff; --on: #0b0c0e;
  }
  .faint { color: var(--ink3); }
  .grow { flex: 1; }

  .bar {
    flex: none; display: flex; align-items: center; gap: 12px;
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
  .x {
    flex: none; width: 36px; height: 36px; display: inline-flex; align-items: center; justify-content: center;
    border-radius: 50%; border: 0; background: rgba(255, 255, 255, 0.08); color: #f1f1ed; cursor: pointer;
  }
  .x:hover { background: rgba(255, 255, 255, 0.16); }
  .x.sm { width: 28px; height: 28px; }

  .progress { flex: none; height: 3px; background: rgba(255, 255, 255, 0.1); }
  .progress i { display: block; height: 100%; background: var(--c); transition: width 0.2s; }

  .mid { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 14px; }
  .body { flex: 1; overflow-y: auto; }
  .inner { width: 100%; max-width: 720px; margin: 0 auto; padding: 26px 22px 40px; }

  .q-top { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; font-size: 0.8125rem; font-weight: 600; color: var(--ink2); margin-bottom: 14px; text-transform: uppercase; letter-spacing: 0.04em; }
  .flagged { display: inline-flex; align-items: center; gap: 4px; color: var(--warn); }
  .prompt { font-size: clamp(1.125rem, 3.6vw, 1.375rem); font-weight: 650; line-height: 1.4; letter-spacing: -0.005em; margin: 0 0 16px; }
  code { font-family: var(--mono); background: rgba(255, 255, 255, 0.1); padding: 0.1em 0.35em; border-radius: 3px; font-size: 0.88em; }
  .term {
    font-family: var(--mono); font-size: 0.875rem; line-height: 1.55; color: #d7f0e0; background: #06201a;
    border: 1px solid #0e3a2d; border-radius: var(--r-l); padding: 12px 14px; margin: 0 0 16px;
    overflow-x: auto; white-space: pre;
  }
  .choose { margin: -4px 0 14px; color: var(--c); font-weight: 650; font-size: 0.9375rem; }

  .opts { display: grid; gap: 9px; }
  .opt {
    display: flex; align-items: center; gap: 12px; width: 100%; text-align: left; cursor: pointer;
    background: var(--panel); border: 1px solid var(--edge); border-radius: var(--r-l);
    padding: 12px 14px; color: #f1f1ed; font: 500 0.9688rem/1.4 var(--sans);
  }
  .opt:hover:not(:disabled) { border-color: var(--c); }
  .opt:disabled { cursor: default; }
  .letter {
    flex: none; width: 26px; height: 26px; display: grid; place-items: center; border-radius: 50%;
    font: 700 0.75rem/1 var(--mono); color: var(--ink2); box-shadow: inset 0 0 0 1.5px var(--edge);
  }
  .opt.multi .letter { border-radius: 5px; }
  .otext { flex: 1; min-width: 0; }
  .mark { flex: none; width: 18px; display: inline-flex; justify-content: center; }
  .opt[data-state='picked'] { border-color: var(--c); background: color-mix(in srgb, var(--c) 14%, var(--panel)); }
  .opt[data-state='picked'] .letter { background: var(--c); color: var(--on); box-shadow: none; }
  .opt[data-state='correct'] { border-color: var(--ok); background: color-mix(in srgb, var(--ok) 15%, var(--panel)); }
  .opt[data-state='correct'] .letter, .opt[data-state='correct'] .mark { color: var(--ok); }
  .opt[data-state='missed'] { border-color: var(--ok); border-style: dashed; }
  .opt[data-state='missed'] .mark { color: var(--ok); }
  .opt[data-state='wrong'] { border-color: var(--bad); background: color-mix(in srgb, var(--bad) 14%, var(--panel)); }
  .opt[data-state='wrong'] .letter, .opt[data-state='wrong'] .mark { color: var(--bad); }
  .whyopt { margin: -3px 0 3px; padding: 0 4px 0 52px; font-size: 0.8125rem; line-height: 1.45; color: var(--ink2); }
  .whyopt[data-tone='ok'] { color: color-mix(in srgb, var(--ok) 70%, #f1f1ed); }
  .whyopt[data-tone='bad'] { color: color-mix(in srgb, var(--bad) 72%, #f1f1ed); }

  .verdict { margin-top: 18px; padding: 14px 16px; border-radius: var(--r-l); background: var(--panel); border: 1px solid var(--edge); }
  .verdict b { font-size: 1.0625rem; margin-right: 10px; }
  .verdict[data-ok='true'] b { color: var(--ok); }
  .verdict[data-ok='false'] b { color: var(--bad); }
  .obj { font: 600 0.75rem/1 var(--mono); color: var(--c); }
  .why { margin: 9px 0 0; color: #e2e3de; line-height: 1.55; font-size: 0.9375rem; }
  .refs { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; margin-top: 12px; }
  .refs a { color: var(--c); font-size: 0.875rem; font-weight: 600; }

  .foot {
    flex: none; display: flex; align-items: center; gap: 8px; border-top: 1px solid var(--edge);
    /* keep the buttons under the 720px question column on wide screens */
    padding: 10px max(14px, calc((100% - 720px) / 2 + 14px)) calc(env(safe-area-inset-bottom) + 10px);
  }
  .foot .btn { background: transparent; color: #f1f1ed; border-color: var(--edge); }
  .foot .btn:hover:not(:disabled) { background: rgba(255, 255, 255, 0.07); border-color: var(--ink3); }
  .foot .btn.ghost { border-color: transparent; color: var(--ink2); }
  .foot .flag.on { color: var(--warn); }
  .btn.primary { background: var(--c); border-color: var(--c); color: var(--on); }
  .foot .btn.primary { background: var(--c); border-color: var(--c); color: var(--on); }
  .foot .btn.primary:hover:not(:disabled) { filter: brightness(1.08); background: var(--c); }

  .grid-panel {
    position: absolute; right: 14px; bottom: calc(env(safe-area-inset-bottom) + 66px); z-index: 4;
    width: min(380px, calc(100vw - 28px)); max-height: 70vh; overflow-y: auto;
    background: var(--panel); border: 1px solid var(--edge); border-radius: var(--r-l); padding: 14px;
    box-shadow: 0 18px 48px rgba(0, 0, 0, 0.55);
  }
  .gp-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 10px; }
  .cells { display: grid; grid-template-columns: repeat(auto-fill, minmax(38px, 1fr)); gap: 6px; }
  .cell {
    height: 34px; border-radius: var(--r); border: 1px solid var(--edge); background: transparent; color: var(--ink2);
    font: 600 0.8125rem/1 var(--mono); cursor: pointer; position: relative;
  }
  .cell.done { background: color-mix(in srgb, var(--c) 22%, transparent); color: #f1f1ed; border-color: color-mix(in srgb, var(--c) 50%, var(--edge)); }
  .cell.flag::after { content: ''; position: absolute; top: 3px; right: 3px; width: 6px; height: 6px; border-radius: 50%; background: var(--warn); }
  .cell.cur { outline: 2px solid #f1f1ed; outline-offset: 1px; }
  .legend { display: flex; flex-wrap: wrap; gap: 6px 14px; margin: 12px 0; color: var(--ink2); }
  .legend span { display: inline-flex; align-items: center; gap: 5px; }
  .sw { display: inline-block; width: 12px; height: 12px; border-radius: 3px; border: 1px solid var(--edge); }
  .sw.done { background: color-mix(in srgb, var(--c) 40%, transparent); }
  .sw.flag { background: var(--warn); border-color: var(--warn); border-radius: 50%; }
  .wide { width: 100%; justify-content: center; }

  .done .kicker { display: inline-block; font: 650 0.75rem/1 var(--sans); text-transform: uppercase; letter-spacing: 0.08em; color: var(--c); margin-bottom: 12px; }
  .score { font-size: clamp(2.5rem, 10vw, 3.5rem); font-weight: 800; letter-spacing: -0.03em; }
  .sub { color: var(--ink2); margin: 4px 0 20px; }
  .dom-list { display: grid; gap: 6px; margin-bottom: 24px; }
  .dom { display: flex; gap: 12px; padding: 9px 12px; background: var(--panel); border: 1px solid var(--edge); border-radius: var(--r); font-size: 0.875rem; }
  .dom .num:first-child { color: var(--c); font-family: var(--mono); }
  .btns { display: flex; flex-wrap: wrap; gap: 10px; }
  .btns .btn { background: transparent; color: #f1f1ed; border-color: var(--edge); }
  .btns .btn.primary { background: var(--c); border-color: var(--c); color: var(--on); }

  .backdrop { position: absolute; inset: 0; z-index: 10; background: rgba(0, 0, 0, 0.6); display: grid; place-items: center; padding: 16px; }
  .dialog { width: min(420px, 100%); background: var(--panel); border: 1px solid var(--edge); border-radius: var(--r-l); padding: 20px; }
  .dialog h2 { font-size: 1.125rem; margin: 0 0 8px; }
  .dialog p { color: var(--ink2); margin: 0 0 18px; line-height: 1.5; }
  .d-btns { display: flex; justify-content: flex-end; gap: 10px; }
  .d-btns .btn { background: transparent; color: #f1f1ed; border-color: var(--edge); }
  .d-btns .btn.primary { background: var(--c); border-color: var(--c); color: var(--on); }

  @media (max-width: 560px) { .hide-sm { display: none; } .inner { padding: 20px 16px 32px; } }
  @media (prefers-reduced-motion: reduce) { .progress i { transition: none; } }
</style>
