<script>
  import { t } from '../lib/i18n.svelte.js'
  import Terminal from '../components/Terminal.svelte'
  import Icon from '../components/Icon.svelte'

  // Several independent tmux sessions; each tab keeps its own shell.
  const KEY = 'term-tabs'
  function initial() {
    try { const v = JSON.parse(localStorage.getItem(KEY)); if (Array.isArray(v) && v.length) return v } catch {}
    return ['main']
  }
  let tabs = $state(initial())
  let current = $state(initial()[0])
  function save() { try { localStorage.setItem(KEY, JSON.stringify(tabs)) } catch {} }
  function add() {
    let n = 2
    while (tabs.includes('s' + n)) n++
    tabs.push('s' + n)
    current = 's' + n
    save()
  }
  function close(s) {
    tabs = tabs.filter((x) => x !== s)
    if (!tabs.length) tabs = ['main']
    if (current === s) current = tabs[0]
    save()
  }
</script>

<div class="page tpage">
  <div class="page-head">
    <h1>{t('term.title')}</h1>
    <p>{t('term.sub')}</p>
  </div>
  <div class="sessions" role="tablist" aria-label={t('term.session')}>
    {#each tabs as s}
      <span class="tab" class:on={current === s}>
        <button class="name mono" role="tab" aria-selected={current === s} onclick={() => (current = s)}>{s}</button>
        {#if tabs.length > 1}
          <button class="x" aria-label={t('term.close', { s })} title={t('term.close', { s })} onclick={() => close(s)}><Icon name="x" size={13} /></button>
        {/if}
      </span>
    {/each}
    <button class="btn sm ghost add" onclick={add} aria-label={t('term.new')} title={t('term.new')}><Icon name="plus" size={15} />{t('term.new')}</button>
  </div>
  <div class="fill">
    {#key current}
      <Terminal session={current} height="auto" />
    {/key}
  </div>
</div>

<style>
  .tpage { max-width: 1440px; display: flex; flex-direction: column; height: 100vh; height: 100dvh; padding-bottom: 24px; }
  .tpage .page-head { margin-bottom: 18px; }
  .sessions { display: flex; align-items: flex-end; gap: 2px; border-bottom: 1px solid var(--line); margin-bottom: 12px; overflow-x: auto; scrollbar-width: none; flex: none; }
  .tab { display: inline-flex; align-items: center; position: relative; }
  .tab button { background: none; border: 0; color: var(--ink-3); cursor: pointer; font: inherit; }
  .name { padding: 8px 12px 9px; font-size: 0.8125rem; font-weight: 600; }
  .tab.on .name { color: var(--ink); }
  .tab.on::after { content: ''; position: absolute; left: 6px; right: 6px; bottom: -1px; height: 2px; background: var(--ink); }
  .tab:hover .name { color: var(--ink); }
  .x { padding: 6px 8px 6px 0; display: grid; place-items: center; }
  .x:hover { color: var(--ink) !important; }
  .add { margin: 0 0 4px 6px; }
  .fill { flex: 1 1 auto; min-height: 260px; display: flex; flex-direction: column; }
  .fill :global(.term) { flex: 1 1 auto; min-height: 0; }
  @media (max-width: 720px) {
    .tpage { height: calc(100dvh - var(--tab-h) - env(safe-area-inset-bottom)); padding-bottom: 12px; }
    .tpage .page-head { margin-bottom: 10px; }
    .tpage .page-head p { display: none; }
  }
</style>
