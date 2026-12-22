<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { t, i18n } from '../lib/i18n.svelte.js'
  import LabList from '../components/LabList.svelte'
  import { LEVELS } from '../components/Bits.svelte'

  let labs = $state([])
  let level = $state('')
  let loading = $state(true)
  onMount(async () => {
    try { labs = await api.get('/api/labs') } finally { loading = false }
  })
  let shown = $derived(labs.filter((l) => !level || l.level === level))
</script>

<div class="page">
  <div class="page-head">
    <h1>{t('labs.title')}</h1>
    <p>{t('labs.sub')}{#if i18n.lang === 'en'}{' '}{t('labs.itnote')}{/if}</p>
  </div>
  <div class="filter">
    <div class="seg" role="group" aria-label={t('labs.difficulty')}>
      <button aria-pressed={!level} onclick={() => (level = '')}>{t('common.all')}</button>
      {#each LEVELS as l}<button aria-pressed={level === l} onclick={() => (level = l)}>{t('level.' + l)}</button>{/each}
    </div>
    <span class="small faint num">{shown.length} / {labs.length}</span>
  </div>
  {#if loading}<p class="empty">{t('common.loading')}</p>
  {:else if shown.length}
    <LabList labs={shown} header />
  {:else}<p class="empty">{t('paths.empty')}</p>
  {/if}
</div>

<style>
  .filter { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; margin-bottom: 16px; }
</style>
