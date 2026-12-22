<script>
  import { t, fmtDate } from '../lib/i18n.svelte.js'
  import Icon from './Icon.svelte'
  let { v, compact = false } = $props()
</script>

<a class="vrow" class:compact href="#/news/{encodeURIComponent(v.id)}">
  <span class="score sev {v.severity}" title={v.severity || 'N/A'}>
    <b class="num">{v.score != null ? v.score.toFixed(1) : '–'}</b>
  </span>
  <span class="body">
    <span class="top">
      <span class="mono id">{v.id}</span>
      {#if v.kev}<span class="tag bad"><Icon name="bolt" size={11} />KEV</span>{/if}
      {#if v.ransomware}<span class="tag bad" title={t('news.ransom')}><Icon name="skull" size={11} />{compact ? '' : t('news.ransom')}</span>{/if}
      {#if v.exploits > 0}<span class="tag warn" title={t('news.exploit')}><Icon name="bug" size={11} />{compact ? v.exploits : t('news.exploit')}</span>{/if}
      {#if !compact && v.patch}<span class="tag ok"><Icon name="check" size={11} />{t('news.patch')}</span>{/if}
      <span class="date small faint num">{fmtDate(v.kev_added && v.kev ? v.kev_added : v.published)}</span>
    </span>
    {#if v.title}<span class="title ellipsis">{v.title}</span>{/if}
    {#if v.products?.length}<span class="prod small faint ellipsis">{v.products.slice(0, 4).join(' · ')}</span>{/if}
    {#if !compact && v.description}<span class="desc small muted">{v.description}</span>{/if}
  </span>
</a>

<style>
  .vrow { display: flex; gap: 14px; padding: 13px 6px; color: var(--ink); border-bottom: 1px solid var(--line); }
  .vrow:hover { background: var(--raise); text-decoration: none; }
  .vrow:hover .id { text-decoration: underline; text-decoration-color: var(--ink-3); }
  .vrow.compact { padding: 10px 4px; gap: 12px; }
  .score { flex: none; width: 44px; height: 30px; border-radius: 3px; display: grid; place-items: center; margin-top: 1px; }
  .score b { font: 700 0.875rem/1 var(--sans); }
  .body { min-width: 0; flex: 1; display: grid; gap: 3px; }
  .top { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 8px; min-width: 0; }
  .id { font-weight: 600; font-size: 0.875rem; text-underline-offset: 3px; }
  .date { margin-left: auto; white-space: nowrap; }
  .title { font-weight: 600; }
  .desc { display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; margin-top: 2px; }
</style>
