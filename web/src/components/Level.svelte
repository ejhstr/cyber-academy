<script>
  import { t } from '../lib/i18n.svelte.js'
  // Difficulty: level name and the 1-10 score, with ten ticks when there is room.
  let { level, score = 0, compact = false } = $props()
</script>

<span class="lvl" title="{t('labs.difficulty')}: {score}/10">
  <span class="name">{t('level.' + level)}</span>
  {#if !compact}
    <span class="ticks" aria-hidden="true">
      {#each Array(10) as _, i}<i class:on={i < score}></i>{/each}
    </span>
  {/if}
  <span class="num faint">{score}/10</span>
</span>

<style>
  .lvl { display: inline-flex; align-items: center; gap: 8px; white-space: nowrap; }
  .name { font-weight: 600; }
  .ticks { display: inline-flex; gap: 2px; }
  .ticks i { width: 3px; height: 11px; border-radius: 1px; background: var(--line-2); }
  .ticks i.on { background: var(--ink-2); }
</style>
