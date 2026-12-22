<script>
  import { onMount, onDestroy } from 'svelte'
  import { api } from '../lib/api.js'
  import { app, refreshStatus } from '../lib/app.svelte.js'
  import { t, tr } from '../lib/i18n.svelte.js'
  import { go } from '../lib/router.svelte.js'
  import Icon from '../components/Icon.svelte'

  let { id } = $props()

  let deck = $state(null)
  let solved = $state({}) // qid -> true (earned in a past session)
  let pointsPer = $state(2)
  let conceptCount = $state(0) // concept-map nodes this deck unlocks on completion
  let wasComplete = $state(false) // deck already fully done before this run
  let showToast = $state(false)
  let err = $state(false)
  let answers = $state({}) // qid -> { choice, res } for THIS run
  let current = $state(0)
  let scroller = $state(null)

  onMount(async () => {
    document.body.classList.add('flash-lock')
    window.addEventListener('keydown', onKey)
    try {
      const d = await api.get('/api/decks/' + encodeURIComponent(id))
      deck = d.deck
      solved = d.solved || {}
      pointsPer = d.points_per || 2
      conceptCount = d.concept_count || 0
      wasComplete = deck.quiz.length > 0 && Object.keys(solved).length >= deck.quiz.length
    } catch { err = true }
  })
  onDestroy(() => {
    document.body.classList.remove('flash-lock')
    window.removeEventListener('keydown', onKey)
  })

  // The feed: every slide, then (when there is a test) an intro, the questions, a result.
  let cards = $derived.by(() => {
    if (!deck) return []
    const c = deck.slides.map((s) => ({ kind: 'slide', slide: s }))
    if (deck.quiz.length) {
      c.push({ kind: 'intro' })
      deck.quiz.forEach((q, qi) => c.push({ kind: 'q', q, qi }))
      c.push({ kind: 'result' })
    }
    return c
  })
  let firstQuestion = $derived(deck ? deck.slides.length + 1 : 0) // index of quiz[0]
  let correctCount = $derived(Object.values(answers).filter((a) => a.res?.correct).length)
  let gainedNow = $derived(Object.values(answers).reduce((n, a) => n + (a.res?.points || 0), 0))

  function onScroll() {
    if (!scroller) return
    const h = scroller.clientHeight || 1
    current = Math.round(scroller.scrollTop / h)
  }
  function goTo(i) {
    if (!scroller) return
    const n = Math.max(0, Math.min(cards.length - 1, i))
    scroller.scrollTo({ top: n * scroller.clientHeight, behavior: 'smooth' })
  }
  function close() { go('flash') }

  function onKey(e) {
    if (e.key === 'Escape') { close(); return }
    if (e.key === ' ' && document.activeElement?.tagName === 'BUTTON') return
    if (e.key === 'ArrowDown' || e.key === 'PageDown' || e.key === ' ') { e.preventDefault(); goTo(current + 1) }
    else if (e.key === 'ArrowUp' || e.key === 'PageUp') { e.preventDefault(); goTo(current - 1) }
  }

  async function answer(q, choice) {
    if (answers[q.id]) return
    let res
    try { res = await api.post('/api/decks/' + encodeURIComponent(id) + '/answer', { id: q.id, choice }) }
    catch { return }
    answers = { ...answers, [q.id]: { choice, res } }
    if (res.correct) {
      const ns = { ...solved, [q.id]: true }
      solved = ns
      // first time this run that every question is correct -> the deck's concepts just lit up
      if (conceptCount > 0 && !wasComplete && deck.quiz.length > 0 && Object.keys(ns).length >= deck.quiz.length) {
        wasComplete = true
        showToast = true
      }
    }
    if (res.points > 0) refreshStatus() // keep the rank in the footer live
  }
  function retake() { answers = {}; goTo(firstQuestion) }

  // reveal state for recall slides, keyed by slide index
  let revealed = $state({})
</script>

{#snippet rich(str)}{#each (str || '').split('`') as part, i}{#if i % 2}<code>{part}</code>{:else}{part}{/if}{/each}{/snippet}

{#snippet glyph(name)}<svg class="g" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
{#if name === 'browser'}<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 8.5h18M6.5 6.2h.01M9 6.2h.01"/>{/if}
{#if name === 'server'}<rect x="3" y="4" width="18" height="7" rx="1.5"/><rect x="3" y="13" width="18" height="7" rx="1.5"/><path d="M6.5 7.5h.01M6.5 16.5h.01"/>{/if}
{#if name === 'database'}<ellipse cx="12" cy="5.2" rx="7" ry="2.6"/><path d="M5 5.2v13.6c0 1.4 3.1 2.6 7 2.6s7-1.2 7-2.6V5.2"/><path d="M5 12c0 1.4 3.1 2.6 7 2.6s7-1.2 7-2.6"/>{/if}
{#if name === 'globe'}<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.6 2.7 2.6 15.3 0 18M12 3c-2.6 2.7-2.6 15.3 0 18"/>{/if}
{#if name === 'terminal'}<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 9l3 3-3 3M13.5 15H17"/>{/if}
{#if name === 'user'}<circle cx="12" cy="8" r="4"/><path d="M4.5 20c0-4 3.5-6 7.5-6s7.5 2 7.5 6"/>{/if}
{#if name === 'users'}<circle cx="9" cy="8" r="3.2"/><path d="M3 19c0-3.3 3-5 6-5s6 1.7 6 5"/><path d="M15.5 5.3a3.2 3.2 0 0 1 0 6M17.5 19c0-2.6-1-4.3-2.6-5.2"/>{/if}
{#if name === 'lock'}<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>{/if}
{#if name === 'key'}<circle cx="7.5" cy="12" r="3.5"/><path d="M11 12H21M18 12v3M21 12v3"/>{/if}
{#if name === 'shield'}<path d="M12 3l8 3v5c0 5-3.5 8.6-8 10-4.5-1.4-8-5-8-10V6z"/>{/if}
{#if name === 'bug'}<rect x="8" y="8" width="8" height="10" rx="4"/><path d="M12 8V5M9 6 8 4M15 6l1-2M8 12H4M16 12h4M8 16l-3 2M16 16l3 2"/>{/if}
{#if name === 'file'}<path d="M7 3h7l4 4v14H7z"/><path d="M14 3v4h4"/>{/if}
{#if name === 'network'}<circle cx="12" cy="5" r="2.2"/><circle cx="5" cy="19" r="2.2"/><circle cx="19" cy="19" r="2.2"/><path d="M11 7 6.3 16.9M13 7l4.7 9.9M7 19h10"/>{/if}
{#if name === 'firewall'}<rect x="3" y="5" width="18" height="14" rx="1"/><path d="M3 9.6h18M3 14.3h18M8 5v4.6M14 9.6v4.7M8 14.3V19"/>{/if}
{#if name === 'flag'}<path d="M6 21V4M6 4h11l-2 3 2 3H6"/>{/if}
{#if name === 'clock'}<circle cx="12" cy="12" r="9"/><path d="M12 7.5V12l3 2"/>{/if}
{#if name === 'hash'}<path d="M9.5 3 7.5 21M16.5 3l-2 18M4 8.2h16M3.5 15.8h16"/>{/if}
{#if name === 'crown'}<path d="M4 8l3.2 9h9.6L20 8l-5 4-3-6-3 6z"/>{/if}
{#if name === 'cloud'}<path d="M7 18a4 4 0 0 1 0-8 5 5 0 0 1 9.6-1.4A3.5 3.5 0 0 1 18 18z"/>{/if}
{#if name === 'search'}<circle cx="11" cy="11" r="6"/><path d="M20 20l-4.3-4.3"/>{/if}
</svg>{/snippet}

<div class="player" data-line="flash">
  <div class="topbar">
    <div class="segs" aria-hidden="true">
      {#each cards as _, i}<span class="seg" class:on={i <= current}></span>{/each}
    </div>
    <button class="x" onclick={close} aria-label={t('common.close')}><Icon name="x" size={20} /></button>
  </div>

  {#if err}
    <div class="mid"><p>{t('common.error')}</p><button class="btn" onclick={close}>{t('common.close')}</button></div>
  {:else if !deck}
    <div class="mid muted">{t('common.loading')}</div>
  {:else}
    <div class="scroller" bind:this={scroller} onscroll={onScroll}>
      {#each cards as card, i}
        <section class="slide">
          <div class="inner">
            {#if card.kind === 'slide'}
              {@const s = card.slide}
              {#if s.type === 'concept' || s.type === 'scenario'}
                {#if s.type === 'scenario'}<span class="kicker">{t('flash.badge.challenge')}</span>{/if}
                {#if s.title}<h2 class="big">{@render rich(tr(s.title))}</h2>{/if}
                {#if s.text}<p class="lead">{@render rich(tr(s.text))}</p>{/if}
                {#if s.code}<pre class="code">{s.code}</pre>{/if}

              {:else if s.type === 'code'}
                {#if s.title}<h2 class="big">{@render rich(tr(s.title))}</h2>{/if}
                <pre class="code">{s.code}</pre>
                {#if s.caption}<p class="cap">{@render rich(tr(s.caption))}</p>{/if}

              {:else if s.type === 'recall'}
                <span class="kicker">{s.title ? tr(s.title) : ''}</span>
                <h2 class="big">{@render rich(tr(s.prompt))}</h2>
                {#if revealed[i]}
                  <p class="lead answer">{@render rich(tr(s.answer))}</p>
                {:else}
                  <button class="reveal" onclick={() => (revealed = { ...revealed, [i]: true })}>
                    <Icon name="help" size={16} />{t('flash.tap')}
                  </button>
                {/if}

              {:else if s.type === 'diagram' && s.diagram}
                {#if s.title}<h2 class="big">{@render rich(tr(s.title))}</h2>{/if}
                {#if s.diagram.style === 'flow'}
                  <div class="flow">
                    {#each s.diagram.steps as step, si}
                      <div class="node" class:with-icon={step.icon} data-tone={step.tone || ''}>
                        {#if step.icon}<span class="gi">{@render glyph(step.icon)}</span>{/if}
                        <span class="n-body">
                          <b>{@render rich(tr(step.label))}</b>
                          {#if step.note}<span class="note">{@render rich(tr(step.note))}</span>{/if}
                        </span>
                      </div>
                      {#if si < s.diagram.steps.length - 1}<div class="down"><Icon name="arrow-down" size={18} /></div>{/if}
                    {/each}
                  </div>
                {:else if s.diagram.style === 'compare'}
                  <div class="compare">
                    {#each [s.diagram.left, s.diagram.right] as panel}
                      {#if panel}
                        <div class="panel" data-tone={panel.tone || ''}>
                          <div class="p-h">{#if panel.icon}<span class="gi sm">{@render glyph(panel.icon)}</span>{/if}<span>{@render rich(tr(panel.label))}</span></div>
                          {#if panel.code}<pre class="code sm">{panel.code}</pre>{/if}
                          {#if panel.text}<p>{@render rich(tr(panel.text))}</p>{/if}
                        </div>
                      {/if}
                    {/each}
                  </div>
                {/if}
              {/if}

            {:else if card.kind === 'intro'}
              <span class="kicker">{deck.kind === 'challenge' ? t('flash.badge.challenge') : t('flash.badge.learn')}</span>
              <h2 class="big">{t('flash.testintro')}</h2>
              <p class="lead">{t('flash.testsub', { n: deck.quiz.length, p: pointsPer })}</p>
              <button class="btn primary big-btn" onclick={() => goTo(i + 1)}>{t('flash.begin')}<Icon name="arrow-down" size={16} /></button>

            {:else if card.kind === 'q'}
              {@const q = card.q}
              {@const a = answers[q.id]}
              <div class="q-top">
                {t('flash.q', { n: card.qi + 1, m: deck.quiz.length })}
                {#if solved[q.id] && !a}<span class="mini">· {t('flash.already')}</span>{/if}
              </div>
              <h2 class="q-prompt">{@render rich(tr(q.prompt))}</h2>
              {#if q.output}<pre class="term">{q.output}</pre>{/if}
              <div class="opts">
                {#each q.options as opt, oi}
                  {@const done = !!a}
                  {@const isCorrect = done && oi === a.res.correct_index}
                  {@const isChosen = done && oi === a.choice}
                  <button class="opt" data-state={!done ? '' : isCorrect ? 'correct' : isChosen ? 'wrong' : ''}
                    disabled={done} onclick={() => answer(q, oi)}>
                    <span class="mark">
                      {#if isCorrect}<Icon name="check" size={15} />{:else if isChosen}<Icon name="x" size={15} />{/if}
                    </span>
                    <span class="otext">{@render rich(tr(opt))}</span>
                  </button>
                  {#if done && a.res.why_opt && a.res.why_opt[oi] && (isCorrect || isChosen)}
                    <p class="whyopt" data-tone={isCorrect ? 'ok' : 'bad'}>{@render rich(tr(a.res.why_opt[oi]))}</p>
                  {/if}
                {/each}
              </div>
              {#if a}
                <div class="verdict" data-ok={a.res.correct}>
                  <b>{a.res.correct ? t('flash.correct') : t('flash.wrong')}</b>
                  {#if a.res.points > 0}<span class="pts">{t('flash.ptsnow', { n: a.res.points })}</span>
                  {:else if a.res.correct}<span class="faint">· {t('flash.already')}</span>{/if}
                  {#if a.res.why}<p class="why">{@render rich(tr(a.res.why))}</p>{/if}
                </div>
                <button class="btn next" onclick={() => goTo(i + 1)}>{t('flash.next')}<Icon name="arrow-down" size={16} /></button>
              {/if}

            {:else if card.kind === 'result'}
              <span class="kicker">{t('flash.result')}</span>
              <div class="score">{t('flash.score', { n: correctCount, m: deck.quiz.length })}</div>
              {#if gainedNow > 0}<p class="gain">{t('flash.ptsnow', { n: gainedNow })} <span class="faint">· {t('flash.gained')}</span></p>{/if}
              {#if app.status?.rank}
                <p class="faint rankline">{t('home.rankof')}: <b>{tr(app.status.rank.name)}</b> · {app.status.points} {t('common.pts')}</p>
              {/if}
              <div class="res-btns">
                <button class="btn" onclick={retake}>{t('flash.retake')}</button>
                <button class="btn primary" onclick={close}>{t('flash.finish')}</button>
              </div>
            {/if}
          </div>
        </section>
      {/each}
    </div>

    {#if current === 0 && cards.length > 1}
      <div class="hint" aria-hidden="true"><Icon name="chev-up" size={16} />{t('flash.swipe')}</div>
    {/if}
  {/if}

  {#if showToast && deck}
    <div class="toast" role="status">
      <span class="t-ic"><Icon name="graph" size={18} /></span>
      <span class="t-body">{conceptCount === 1 ? t('flash.maps.toast.one') : t('flash.maps.toast.many', { n: conceptCount })}</span>
      <button class="t-see" onclick={() => go('maps/' + deck.area)}>{t('flash.maps.see')}</button>
      <button class="t-x" onclick={() => (showToast = false)} aria-label={t('common.close')}><Icon name="x" size={16} /></button>
    </div>
  {/if}
</div>

<style>
  :global(body.flash-lock) { overflow: hidden; }

  .player {
    position: fixed; inset: 0; z-index: 100; display: flex; flex-direction: column;
    background: #0b0c0e; color: #f1f1ed;
    --edge: #2a2d33; --panel: #16181c; --ink2: #b6b8b2; --ink3: #8b8e88;
    --ok: #49c387; --bad: #ff6b6b;
    font-family: var(--sans);
  }
  .faint { color: var(--ink3); }

  .topbar {
    position: absolute; top: 0; left: 0; right: 0; z-index: 3; display: flex; align-items: center; gap: 12px;
    padding: calc(env(safe-area-inset-top) + 12px) 16px 12px;
    background: linear-gradient(#0b0c0e 55%, transparent);
  }
  .segs { flex: 1; display: flex; gap: 4px; }
  .seg { flex: 1; height: 3px; border-radius: 2px; background: rgba(255, 255, 255, 0.16); transition: background 0.2s; }
  .seg.on { background: var(--c); }
  .x {
    flex: none; width: 36px; height: 36px; display: inline-flex; align-items: center; justify-content: center;
    border-radius: 50%; border: 0; background: rgba(255, 255, 255, 0.08); color: #f1f1ed; cursor: pointer;
  }
  .x:hover { background: rgba(255, 255, 255, 0.16); }

  .mid { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 14px; }

  .scroller { flex: 1; overflow-y: auto; scroll-snap-type: y mandatory; scrollbar-width: none; }
  .scroller::-webkit-scrollbar { display: none; }
  .slide { height: 100%; scroll-snap-align: start; scroll-snap-stop: always; display: flex; flex-direction: column; overflow-y: auto; scrollbar-width: none; }
  .slide::-webkit-scrollbar { display: none; }
  /* single child + margin:auto centers when it fits, scrolls (no clipping) when it doesn't */
  .inner { margin: auto; width: 100%; max-width: 560px; padding: 78px 22px calc(env(safe-area-inset-bottom) + 32px); }

  .kicker { display: inline-block; font: 650 0.75rem/1 var(--sans); text-transform: uppercase; letter-spacing: 0.08em; color: var(--c); margin-bottom: 14px; }
  .big { font-size: clamp(1.5rem, 6vw, 2rem); font-weight: 750; letter-spacing: -0.02em; line-height: 1.15; margin: 0 0 16px; text-wrap: balance; }
  .lead { font-size: 1.125rem; line-height: 1.5; color: #e7e8e3; margin: 0 0 8px; }
  .lead.answer { color: var(--c); font-weight: 550; }
  .cap { color: var(--ink2); font-size: 0.9375rem; margin: 14px 0 0; }

  code { font-family: var(--mono); background: rgba(255, 255, 255, 0.1); padding: 0.1em 0.35em; border-radius: 3px; font-size: 0.86em; }
  .code {
    font-family: var(--mono); font-size: 0.9375rem; line-height: 1.5; color: #f1f1ed; background: var(--panel);
    border: 1px solid var(--edge); border-radius: var(--r-l); padding: 14px 16px; margin: 4px 0 0;
    overflow-x: auto; white-space: pre; -webkit-overflow-scrolling: touch;
  }
  .code.sm { font-size: 0.875rem; padding: 10px 12px; }

  .reveal {
    display: inline-flex; align-items: center; gap: 8px; margin-top: 8px; cursor: pointer;
    background: transparent; color: var(--c); border: 1px solid var(--c); border-radius: var(--r);
    padding: 10px 16px; font: 600 0.9375rem/1 var(--sans);
  }
  .reveal:hover { background: color-mix(in srgb, var(--c) 14%, transparent); }

  /* flow diagram: a vertical chain of labelled steps */
  .flow { display: grid; gap: 0; margin-top: 4px; }
  .node {
    display: flex; flex-direction: column; gap: 3px; background: var(--panel); border: 1px solid var(--edge);
    border-radius: var(--r-l); padding: 13px 15px;
  }
  .node b { font-weight: 650; font-size: 1.0625rem; }
  .node .note { color: var(--ink2); font-size: 0.875rem; }
  .node[data-tone='bad'] { border-color: color-mix(in srgb, var(--bad) 52%, var(--edge)); }
  .node[data-tone='bad'] b { color: var(--bad); }
  .node[data-tone='ok'] { border-color: color-mix(in srgb, var(--ok) 52%, var(--edge)); }
  .node[data-tone='ok'] b { color: var(--ok); }
  .node[data-tone='warn'] { border-color: color-mix(in srgb, var(--warn) 52%, var(--edge)); }
  .node[data-tone='warn'] b { color: var(--warn); }
  .down { display: flex; justify-content: center; color: var(--ink3); padding: 5px 0; }
  /* schema glyphs (simple themed line-icons / "logos") */
  .node.with-icon { flex-direction: row; align-items: center; gap: 13px; }
  .n-body { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
  .gi { flex: none; display: inline-flex; color: var(--c); }
  .gi :global(.g) { width: 27px; height: 27px; display: block; }
  .gi.sm :global(.g) { width: 20px; height: 20px; }
  .node[data-tone='bad'] .gi { color: var(--bad); }
  .node[data-tone='ok'] .gi { color: var(--ok); }
  .node[data-tone='warn'] .gi { color: var(--warn); }

  /* compare diagram: two panels, stacked on phones */
  .compare { display: grid; gap: 12px; margin-top: 4px; grid-template-columns: 1fr; }
  .panel { background: var(--panel); border: 1px solid var(--edge); border-radius: var(--r-l); padding: 13px 15px; }
  .panel[data-tone='ok'] { border-color: color-mix(in srgb, var(--ok) 48%, var(--edge)); }
  .panel[data-tone='bad'] { border-color: color-mix(in srgb, var(--bad) 48%, var(--edge)); }
  .panel .p-h { display: flex; align-items: center; gap: 8px; font-weight: 700; margin-bottom: 9px; }
  .panel .p-h .gi { color: inherit; }
  .panel[data-tone='ok'] .p-h { color: var(--ok); }
  .panel[data-tone='bad'] .p-h { color: var(--bad); }
  .panel p { margin: 10px 0 0; color: var(--ink2); font-size: 0.9375rem; }
  @media (min-width: 560px) { .compare { grid-template-columns: 1fr 1fr; align-items: start; } }

  /* quiz */
  .q-top { font-size: 0.8125rem; font-weight: 600; color: var(--ink3); text-transform: uppercase; letter-spacing: 0.05em; margin-bottom: 12px; }
  .q-top .mini { color: var(--c); }
  .q-prompt { font-size: clamp(1.25rem, 4.6vw, 1.5rem); font-weight: 700; line-height: 1.25; letter-spacing: -0.01em; margin: 0 0 14px; text-wrap: balance; }
  .term {
    font-family: var(--mono); font-size: 0.875rem; line-height: 1.5; color: #d7f0e0; background: #06201a;
    border: 1px solid #0e3a2d; border-radius: var(--r-l); padding: 12px 14px; margin: 0 0 16px;
    overflow-x: auto; white-space: pre; -webkit-overflow-scrolling: touch;
  }
  .opts { display: grid; gap: 9px; }
  .opt {
    display: flex; align-items: center; gap: 11px; width: 100%; text-align: left; cursor: pointer;
    background: var(--panel); border: 1px solid var(--edge); border-radius: var(--r-l);
    padding: 13px 15px; color: #f1f1ed; font: 500 0.9375rem/1.35 var(--sans);
  }
  .opt:hover:not(:disabled) { border-color: var(--c); }
  .opt:disabled { cursor: default; }
  .opt .mark { flex: none; width: 18px; height: 18px; display: inline-flex; align-items: center; justify-content: center; color: var(--ink3); }
  .opt .otext { min-width: 0; }
  .opt[data-state='correct'] { border-color: var(--ok); background: color-mix(in srgb, var(--ok) 15%, var(--panel)); }
  .opt[data-state='correct'] .mark { color: var(--ok); }
  .opt[data-state='wrong'] { border-color: var(--bad); background: color-mix(in srgb, var(--bad) 15%, var(--panel)); }
  .opt[data-state='wrong'] .mark { color: var(--bad); }
  .whyopt { margin: -2px 0 2px; padding: 0 2px 0 44px; font-size: 0.8125rem; line-height: 1.4; color: var(--ink2); }
  .whyopt[data-tone='ok'] { color: color-mix(in srgb, var(--ok) 70%, #f1f1ed); }
  .whyopt[data-tone='bad'] { color: color-mix(in srgb, var(--bad) 72%, #f1f1ed); }

  .verdict { margin-top: 16px; }
  .verdict b { font-size: 1.0625rem; }
  .verdict[data-ok='true'] b { color: var(--ok); }
  .verdict[data-ok='false'] b { color: var(--bad); }
  .verdict .pts { margin-left: 8px; font-weight: 650; color: var(--c); }
  .verdict .why { margin: 8px 0 0; color: var(--ink2); line-height: 1.5; font-size: 0.9375rem; }
  .next { margin-top: 18px; background: transparent; color: #f1f1ed; border-color: var(--edge); }
  .next:hover { background: rgba(255, 255, 255, 0.07); border-color: var(--ink3); }
  .big-btn { margin-top: 10px; }

  /* result */
  .score { font-size: clamp(2rem, 9vw, 3rem); font-weight: 800; letter-spacing: -0.03em; }
  .gain { font-size: 1.125rem; font-weight: 650; color: var(--c); margin: 10px 0 0; }
  .rankline { margin: 16px 0 0; }
  .res-btns { display: flex; gap: 10px; margin-top: 28px; flex-wrap: wrap; }

  .btn.primary { background: var(--c); border-color: var(--c); color: var(--on); }
  .btn.primary:hover { filter: brightness(1.08); background: var(--c); border-color: var(--c); }

  .toast {
    position: absolute; left: 50%; transform: translateX(-50%); z-index: 6;
    bottom: calc(env(safe-area-inset-bottom) + 20px);
    display: flex; align-items: center; gap: 10px; width: min(460px, calc(100vw - 28px));
    background: #16181c; border: 1px solid color-mix(in srgb, var(--c) 42%, var(--edge));
    border-radius: var(--r-l); padding: 12px 14px; box-shadow: 0 14px 40px rgba(0, 0, 0, 0.5);
    animation: toastup 0.3s cubic-bezier(0.16, 1, 0.3, 1);
  }
  .t-ic { flex: none; color: var(--c); display: inline-flex; }
  .t-body { flex: 1; font-size: 0.875rem; line-height: 1.35; color: #f1f1ed; min-width: 0; }
  .t-see { flex: none; background: var(--c); color: var(--on); border: 0; border-radius: var(--r); padding: 8px 12px; font: 650 0.8125rem/1 var(--sans); cursor: pointer; }
  .t-see:hover { filter: brightness(1.08); }
  .t-x { flex: none; width: 28px; height: 28px; border: 0; background: transparent; color: var(--ink3); border-radius: 50%; cursor: pointer; display: grid; place-items: center; }
  .t-x:hover { background: rgba(255, 255, 255, 0.08); color: #f1f1ed; }
  @keyframes toastup { from { opacity: 0; transform: translate(-50%, 16px); } to { opacity: 1; transform: translate(-50%, 0); } }

  .hint {
    position: absolute; left: 0; right: 0; bottom: calc(env(safe-area-inset-bottom) + 18px); z-index: 2;
    display: flex; align-items: center; justify-content: center; gap: 6px;
    color: var(--ink2); font-size: 0.8125rem; pointer-events: none; animation: bob 1.8s ease-in-out infinite;
  }
  @keyframes bob { 0%, 100% { transform: translateY(0); opacity: 0.6; } 50% { transform: translateY(-5px); opacity: 1; } }
  @media (prefers-reduced-motion: reduce) { .hint { animation: none; } .seg { transition: none; } .toast { animation: none; } }
</style>
