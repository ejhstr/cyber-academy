<script module>
  // Promise-based confirm dialog: `await confirmDialog({ title, body, ok, danger })` -> boolean
  let state = $state({ open: false, title: '', body: '', ok: '', danger: false, resolve: null })

  export function confirmDialog({ title, body = '', ok = '', danger = false }) {
    return new Promise((resolve) => {
      Object.assign(state, { open: true, title, body, ok, danger, resolve })
    })
  }
</script>

<script>
  import { t } from '../lib/i18n.svelte.js'

  function close(v) {
    state.open = false
    state.resolve?.(v)
  }
  let cancelBtn = $state(null)
  let okBtn = $state(null)
  // focus the safe choice: Enter on a dangerous dialog cancels unless OK is focused
  $effect(() => {
    if (state.open) setTimeout(() => (state.danger ? cancelBtn : okBtn)?.focus(), 0)
  })
  function onKey(e) {
    if (!state.open) return
    if (e.key === 'Escape') { e.preventDefault(); close(false) }
    // Enter on a focused button is handled by that button's click
    if (e.key === 'Enter' && !(e.target instanceof HTMLButtonElement)) { e.preventDefault(); close(!state.danger) }
  }
</script>

<svelte:window onkeydown={onKey} />

{#if state.open}
  <div class="backdrop" role="presentation" onclick={() => close(false)}>
    <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="dlg-title" tabindex="-1"
      onclick={(e) => e.stopPropagation()} onkeydown={() => {}}>
      <h2 id="dlg-title">{state.title}</h2>
      {#if state.body}<p class="muted">{state.body}</p>{/if}
      <div class="actions">
        <button class="btn ghost" bind:this={cancelBtn} onclick={() => close(false)}>{t('common.cancel')}</button>
        <button class="btn" bind:this={okBtn} class:primary={!state.danger} class:danger={state.danger} onclick={() => close(true)}>
          {state.ok || t('common.confirm')}
        </button>
      </div>
    </div>
  </div>
{/if}

<style>
  .backdrop {
    position: fixed; inset: 0; z-index: 100; background: rgba(8, 9, 11, 0.62);
    display: grid; place-items: center; padding: 16px; animation: fade 0.14s ease-out;
  }
  .dialog {
    width: min(460px, 100%); padding: 22px 22px 18px; border-radius: var(--r-l);
    background: var(--raise); border: 1px solid var(--line-2); box-shadow: var(--shadow);
    animation: rise 0.2s cubic-bezier(0.16, 1, 0.3, 1);
  }
  .dialog h2 { font-size: 1.125rem; margin-bottom: 10px; }
  .dialog p { margin: 0; }
  .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 20px; }
  @keyframes fade { from { opacity: 0; } }
  @keyframes rise { from { opacity: 0; transform: translateY(6px); } }
</style>
