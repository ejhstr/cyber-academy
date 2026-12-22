<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { t, tr } from '../lib/i18n.svelte.js'
  import Icon from './Icon.svelte'
  import { confirmDialog } from './Confirm.svelte'

  let data = $state(null)
  let choice = $state(-1)
  let busy = $state(false)

  async function load() { data = await api.get('/api/placement') }
  onMount(load)

  let p = $derived(data?.progress)
  let q = $derived(p?.next)
  // shuffle options for display; we still send the original index
  let order = $derived.by(() => {
    if (!q) return []
    const idx = q.options.map((_, i) => i)
    let seed = [...q.id].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7)
    for (let i = idx.length - 1; i > 0; i--) {
      seed = (seed * 1103515245 + 12345) >>> 0
      const j = seed % (i + 1)
      ;[idx[i], idx[j]] = [idx[j], idx[i]]
    }
    return idx
  })
  let total = $derived(p ? p.answered + p.max_left : 0)
  let pct = $derived(total ? Math.round((p.answered / total) * 100) : 0)

  async function start() {
    if (p?.status === 'done' && !(await confirmDialog({ title: t('pl.restart'), body: t('pl.restart.confirm') }))) return
    await api.post('/api/placement/start')
    choice = -1
    await load()
  }

  async function answer() {
    if (choice < 0 || busy) return
    busy = true
    try {
      await api.post('/api/placement/answer', { id: q.id, choice })
      choice = -1
      await load()
    } finally { busy = false }
  }

  // "I don't know" counts as a wrong answer: better than a lucky guess that inflates the level
  async function dontKnow() {
    if (busy) return
    busy = true
    try {
      await api.post('/api/placement/answer', { id: q.id, choice: -1 })
      choice = -1
      await load()
    } finally { busy = false }
  }

  function practicalState(area) {
    const flag = data.practical_map?.[area]
    if (!flag) return 'notneeded'
    return data.practical?.[flag] ? 'confirmed' : 'unconfirmed'
  }

  // arrow keys move between options, as in a native radio group
  function onOptKey(e, pos) {
    if (!['ArrowDown', 'ArrowUp', 'ArrowRight', 'ArrowLeft'].includes(e.key)) return
    e.preventDefault()
    const step = e.key === 'ArrowDown' || e.key === 'ArrowRight' ? 1 : -1
    const nextPos = (pos + step + order.length) % order.length
    choice = order[nextPos]
    e.currentTarget.parentElement.children[nextPos]?.focus()
  }
</script>

{#if data}
  <section class="pl">
    {#if !p || p.status === 'none'}
      <div class="sec-h"><h2>{t('pl.title')}</h2></div>
      <p class="intro">{t('pl.intro')}</p>
      <p class="muted small">{t('pl.time')}</p>
      <button class="btn primary" onclick={start} disabled={!data.count}><Icon name="play" size={16} />{t('pl.start')}</button>
    {:else if p.status === 'in_progress' && q}
      <div class="spread small">
        <span class="num muted">{t('pl.question')} {p.answered + 1} {t('pl.of')} {total}</span>
        <span class="tag">{t('area.' + q.area)} · {t('pl.level.' + q.tier)}</span>
      </div>
      <div class="meter" style="margin:10px 0 20px" aria-hidden="true"><i style="width:{pct}%"></i></div>
      <h2 class="q" id="pl-q">{tr(q.q)}</h2>
      <div class="opts" role="radiogroup" aria-labelledby="pl-q">
        {#each order as i, pos}
          <button class="opt" class:on={choice === i} role="radio" aria-checked={choice === i}
            tabindex={choice === i || (choice < 0 && pos === 0) ? 0 : -1}
            onclick={() => (choice = i)} onkeydown={(e) => onOptKey(e, pos)}>
            <span class="radio" aria-hidden="true"></span><span>{tr(q.options[i])}</span>
          </button>
        {/each}
      </div>
      <div class="row" style="margin-top:18px">
        <button class="btn primary" disabled={choice < 0 || busy} onclick={answer}>{t('pl.answer')}</button>
        <button class="btn ghost" disabled={busy} onclick={dontKnow}>{t('pl.dontknow')}</button>
      </div>
    {:else}
      <div class="sec-h"><h2>{t('pl.done')}</h2>
        <button class="btn sm" onclick={start}><Icon name="reset" size={14} />{t('pl.restart')}</button></div>
      <ul class="results">
        {#each p.areas as a}
          {@const ps = practicalState(a.area)}
          <li>
            <b>{t('area.' + a.area)}</b>
            <span class="steps" aria-hidden="true">
              <span class="steps-l"><i style="transform:scaleX({Math.max(0, a.level - 1) / 2})"></i></span>
              {#each [1, 2, 3] as n}<span class="st" class:on={a.level >= n}></span>{/each}
            </span>
            <span class="lv">{t('pl.level.' + a.level)}</span>
            <span class="pr small" class:okc={ps === 'confirmed'} class:warnc={ps === 'unconfirmed'} class:faint={ps === 'notneeded'}>
              {#if a.level > 1}{t('pl.practical')}: {t('pl.' + ps)}{/if}
            </span>
          </li>
        {/each}
      </ul>
      <p class="small muted" style="margin:16px 0 0">{t('pl.effect')}</p>
      {#if data.practical_lab}
        <p class="small muted" style="margin:6px 0 12px">{t('pl.practical.sub')}</p>
        <a class="btn" href="#/labs/{data.practical_lab}"><Icon name="flask" size={16} />{t('pl.go.practical')}</a>
      {/if}
    {/if}
  </section>
{/if}

<style>
  .pl { border-top: 1px solid var(--line); padding: 16px 0 28px; margin-bottom: 28px; border-bottom: 1px solid var(--line); }
  .intro { max-width: var(--measure); }
  .q { font-size: 1.1875rem; line-height: 1.4; margin-bottom: 14px; max-width: var(--measure); }
  .opts { display: grid; gap: 8px; max-width: 720px; }
  .opt {
    display: flex; align-items: center; gap: 12px; text-align: left; padding: 12px 14px; border-radius: var(--r);
    border: 1px solid var(--line-2); background: var(--sunk); color: var(--ink); font: inherit; cursor: pointer;
  }
  .opt:hover { border-color: var(--ink-3); }
  .opt.on { border-color: var(--ink); }
  .radio { width: 18px; height: 18px; border-radius: 50%; border: 2px solid var(--line-2); flex: none; box-sizing: border-box; }
  .opt.on .radio { border: 5px solid var(--ink); }
  .results { list-style: none; padding: 0; border-top: 1px solid var(--line); }
  .results li { display: grid; grid-template-columns: 120px 96px 110px minmax(0, 1fr); align-items: center; gap: 14px; padding: 10px 0; border-bottom: 1px solid var(--line); }
  /* three stations: Base, Intermedio, Avanzato */
  .steps { position: relative; display: flex; justify-content: space-between; width: 84px; }
  .steps-l { position: absolute; left: 6px; right: 6px; top: 50%; height: 3px; margin-top: -1.5px; background: var(--line-2); }
  .steps-l i { position: absolute; inset: 0; background: var(--ink-2); transform-origin: left center; }
  .st { position: relative; width: 12px; height: 12px; border-radius: 50%; border: 3px solid var(--line-2); background: var(--ground); box-sizing: border-box; }
  .st.on { border-color: var(--ink-2); background: var(--ink-2); }
  .lv { font-weight: 600; }
  @media (max-width: 720px) {
    .results li { grid-template-columns: minmax(0, 1fr) 84px; row-gap: 4px; }
    .results li .lv, .results li .pr { grid-column: 1 / -1; }
    .results li .lv { grid-row: 2; }
  }
</style>
