<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { t, tr, i18n } from '../lib/i18n.svelte.js'
  import Icon from '../components/Icon.svelte'
  import Disclaimer from '../components/CertDisclaimer.svelte'

  let exams = $state([])
  let loading = $state(true)

  onMount(async () => {
    try { exams = await api.get('/api/exams') } catch {}
    loading = false
  })
</script>

<div class="page" data-line="certs">
  <header class="page-head">
    <h1>{t('certs.title')}</h1>
    <p>{t('certs.sub')}</p>
  </header>

  {#if i18n.lang === 'it'}
    <aside class="en-note">
      <span class="en-ic" aria-hidden="true">EN</span>
      <div>
        <b>{t('certs.en.title')}</b>
        <p>{t('certs.en.body')}</p>
      </div>
    </aside>
  {/if}

  {#if loading}
    <p class="muted">{t('common.loading')}</p>
  {:else}
    <ul class="exams">
      {#each exams as e (e.id)}
        <li>
          <a class="exam" href="#/certs/{e.id}">
            <div class="e-top">
              <span class="badge">{e.vendor}</span>
              <span class="code num">{e.code}</span>
            </div>
            <h2>{e.name}</h2>
            <p class="sum">{tr(e.summary)}</p>
            <div class="state">
              {#if e.active_sim}
                <span class="pill live"><span class="dot on"></span>{t('certs.running')}</span>
              {:else if e.sims > 0}
                <span class="pill" class:ok={e.ready}>{e.ready ? t('certs.ready') : t('certs.notready')}</span>
                <span class="small muted num">{t('certs.last')}: <b>{e.last_pct}%</b> · {t('certs.best', { n: e.best_pct })}</span>
              {:else}
                <span class="small faint">{t('certs.nosim')}</span>
              {/if}
            </div>
            <div class="meta small">
              <span class="num">{t('certs.bank', { n: e.bank })}</span>
              <span class="num">{e.kind === 'practical' ? t('certs.sim.practical', { q: e.sim_questions, h: Math.round(e.sim_minutes / 60) }) : t('certs.sim', { q: e.sim_questions, m: e.sim_minutes })}</span>
              {#if e.accuracy >= 0}<span class="num">{t('certs.accuracy', { n: e.accuracy })}</span>{/if}
            </div>
            <span class="go" aria-hidden="true"><Icon name="chevron" size={16} /></span>
          </a>
        </li>
      {/each}
    </ul>
  {/if}

  <Disclaimer {exams} />
</div>

<style>
  .en-note {
    display: flex; gap: 14px; align-items: flex-start; max-width: 760px;
    background: var(--rail); border: 1px solid var(--line); border-left: 3px solid var(--c);
    border-radius: var(--r-l); padding: 14px 16px; margin-bottom: 22px;
  }
  .en-ic {
    flex: none; width: 34px; height: 34px; display: grid; place-items: center; border-radius: 8px;
    font: 750 0.75rem/1 var(--sans); letter-spacing: 0.04em;
    background: color-mix(in srgb, var(--c) 18%, transparent); color: var(--c);
  }
  .en-note b { display: block; margin-bottom: 3px; }
  .en-note p { margin: 0; color: var(--ink-2); font-size: 0.875rem; line-height: 1.5; }

  .exams { list-style: none; padding: 0; margin: 0; display: grid; gap: 14px; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); }
  .exam {
    position: relative; display: flex; flex-direction: column; height: 100%; color: var(--ink);
    background: var(--rail); border: 1px solid var(--line); border-radius: var(--r-l); padding: 16px 18px 15px;
  }
  .exam:hover { text-decoration: none; background: var(--raise); border-color: var(--line-2); }
  .e-top { display: flex; align-items: center; gap: 10px; margin-bottom: 10px; }
  .badge {
    font: 650 0.6875rem/1 var(--sans); text-transform: uppercase; letter-spacing: 0.045em;
    padding: 4px 7px; border-radius: 3px; color: var(--on); background: var(--c);
  }
  .code { font: 600 0.8125rem/1 var(--mono); color: var(--ink-2); }
  h2 { font-size: 1.1875rem; font-weight: 750; letter-spacing: -0.01em; margin: 0 0 6px; padding-right: 22px; }
  .sum { color: var(--ink-2); font-size: 0.875rem; line-height: 1.45; margin: 0 0 14px; }
  .state { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; margin-bottom: 12px; }
  .pill {
    display: inline-flex; align-items: center; gap: 6px; font: 650 0.75rem/1 var(--sans);
    padding: 5px 8px; border-radius: 99px; color: var(--ink-2); box-shadow: inset 0 0 0 1px var(--line-2);
  }
  .pill.ok { color: var(--ok); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--ok) 55%, transparent); }
  .pill.live { color: var(--c); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--c) 55%, transparent); }
  .meta { margin-top: auto; display: flex; flex-wrap: wrap; gap: 4px 14px; color: var(--ink-3); }
  .go { position: absolute; top: 16px; right: 14px; color: var(--ink-3); }

  @media (max-width: 720px) { .exams { grid-template-columns: 1fr; } }
</style>
