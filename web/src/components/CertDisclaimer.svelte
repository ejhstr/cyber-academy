<script>
  // Trademark / affiliation notice shown at the foot of every certification page.
  import { t } from '../lib/i18n.svelte.js'
  let { exams = [] } = $props()
  let marks = $derived.by(() => {
    const seen = new Set()
    return exams.filter((e) => !seen.has(e.name) && seen.add(e.name))
  })
</script>

<footer class="disclaimer tiny faint">
  <p>{t('certs.disclaimer')}</p>
  {#if marks.length}
    <p>{#each marks as e, i}{i ? ' ' : ''}{t('certs.tm', { name: e.name, vendor: e.vendor })}{/each}</p>
  {/if}
</footer>

<style>
  .disclaimer { margin-top: 40px; padding-top: 14px; border-top: 1px solid var(--line); max-width: 760px; line-height: 1.5; }
  .disclaimer p { margin: 0 0 4px; }
</style>
