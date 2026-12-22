<script>
  import { t, tr } from '../lib/i18n.svelte.js'
  import { lineOf, stationCode, stationName, labDone } from '../lib/lines.js'
  import Level from './Level.svelte'
  import Icon from './Icon.svelte'

  // Labs as a timetable: one ruled row per station. Adapts to the width of its container,
  // so the same list works full-width and in a narrow side column.
  let { labs = [], header = false, line = true } = $props()
</script>

<div class="list">
  {#if header && labs.length}
    <div class="row head" aria-hidden="true">
      <span></span>
      <span>{t('labs.col.lab')}</span>
      <span>{t('labs.difficulty')}</span>
      <span class="r">{t('labs.col.flags')}</span>
      <span class="r">{t('labs.col.points')}</span>
    </div>
  {/if}
  {#each labs as lab (lab.id)}
    <a class="row lab" href="#/labs/{lab.id}" data-line={lab.path}>
      <span class="c-id">
        {#if line}<span class="chip s">{lineOf(lab.path)?.order ?? ''}</span>{/if}
        <span class="code">{stationCode(lab.id)}</span>
      </span>
      <span class="c-main">
        <span class="title">
          <span class="t">{stationName(lab)}</span>
          {#if lab.status !== 'stopped'}
            <span class="st"><span class="dot" class:on={lab.status === 'running'} class:warn={lab.status === 'paused'}></span>{t('status.' + lab.status)}</span>
          {/if}
          {#if lab.exam}<span class="tag warn"><Icon name="clock" size={12} />{t('labs.exam')}{lab.time_limit_min ? ` · ${lab.time_limit_min} min` : ''}</span>{/if}
          {#if lab.tested_out}<span class="tag ok"><Icon name="check" size={12} />{t('labs.testedout')}</span>{/if}
        </span>
        <span class="sum">{tr(lab.summary)}</span>
      </span>
      <span class="c-facts">
        <span class="c-lvl"><Level level={lab.level} score={lab.score} compact /></span>
        <span class="c-flag num r" class:done={labDone(lab)}>
          {#if labDone(lab)}<Icon name="check" size={14} />{/if}{lab.flags_done}/{lab.flags_all}<span class="unit">&nbsp;{t('labs.col.flags').toLowerCase()}</span>
        </span>
        <span class="c-pts num r">{Math.max(lab.earned, 0)}/{lab.max}<span class="unit">&nbsp;{t('common.pts')}</span></span>
      </span>
    </a>
  {/each}
</div>

<style>
  .list { container-type: inline-size; border-top: 1px solid var(--line); }
  .row {
    display: grid; grid-template-columns: 76px minmax(0, 1fr) 112px 64px 92px; column-gap: 16px; align-items: baseline;
    padding: 13px 6px; border-bottom: 1px solid var(--line); color: var(--ink); font-size: 0.875rem;
  }
  .head { padding: 9px 6px; font-size: 0.75rem; font-weight: 600; color: var(--ink-3); }
  .r { text-align: right; justify-content: flex-end; }
  .lab:hover { background: var(--raise); text-decoration: none; }
  .lab:hover .t { text-decoration: underline; text-decoration-color: var(--ink-3); }
  .c-id { display: flex; align-items: center; gap: 8px; align-self: start; }
  .c-id .code { color: var(--ink-2); }
  .c-main { display: grid; gap: 3px; min-width: 0; }
  .title { display: flex; align-items: baseline; flex-wrap: wrap; gap: 4px 10px; }
  .t { font-size: 0.9375rem; font-weight: 650; text-underline-offset: 3px; }
  .st { display: inline-flex; align-items: center; gap: 6px; font-size: 0.8125rem; font-weight: 600; color: var(--ink-2); }
  .title .tag { align-self: center; }
  .sum { color: var(--ink-2); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .c-facts { display: contents; }
  .c-flag, .c-pts { color: var(--ink-2); white-space: nowrap; }
  .c-flag { display: inline-flex; align-items: center; gap: 4px; }
  .c-flag.done { color: var(--ink); }
  .unit { display: none; }

  /* narrow container (side column, phone): the facts move under the summary */
  @container (max-width: 620px) {
    .row { grid-template-columns: auto minmax(0, 1fr); padding: 12px 4px; }
    .head { display: none; }
    .c-facts { display: flex; flex-wrap: wrap; gap: 4px 16px; grid-column: 2; margin-top: 6px; font-size: 0.8125rem; }
    .r { text-align: left; justify-content: flex-start; }
    .unit { display: inline; }
  }
</style>
