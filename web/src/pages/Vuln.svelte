<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { t, tr, fmtDate } from '../lib/i18n.svelte.js'
  import Icon from '../components/Icon.svelte'
  import LabList from '../components/LabList.svelte'
  import NewsCredits from '../components/NewsCredits.svelte'

  let { id } = $props()
  let v = $state(null)
  let labs = $state([])
  let err = $state('')

  onMount(async () => {
    try {
      const r = await api.get('/api/news/' + encodeURIComponent(id))
      v = r.vuln
      labs = r.labs
    } catch (e) { err = e.message }
  })

  // feed data is untrusted: only plain web links may become clickable (no javascript:, data:, …)
  function safeUrl(u) {
    return typeof u === 'string' && /^https?:\/\//i.test(u) ? u : undefined
  }
  function refHost(u) {
    try { return new URL(u).hostname.replace(/^www\./, '') } catch { return u }
  }
</script>

<div class="page">
  <a class="back" href="#/news" onclick={(e) => { if (history.length > 1) { e.preventDefault(); history.back() } }}><Icon name="back" size={15} />{t('nav.news')}</a>
  {#if err}<p class="notice bad">{err}</p>{/if}
  {#if v}
    <header class="head">
      <div class="big sev {v.severity}">
        <b class="num">{v.score != null ? v.score.toFixed(1) : '–'}</b><span>{v.severity || 'N/A'}</span>
      </div>
      <div class="grow">
        <h1 class="mono">{v.id}</h1>
        {#if v.title}<p class="title">{v.title}</p>{/if}
        <p class="small faint dates">
          <span>{t('vuln.published')}: {fmtDate(v.published)}</span>
          {#if v.modified}<span>{t('vuln.modified')}: {fmtDate(v.modified)}</span>{/if}
          {#if v.status}<span>{v.status}</span>{/if}
        </p>
      </div>
    </header>

    <div class="cols">
      <div class="col-main">
        <section class="sec">
          <div class="sec-h"><h2>{t('vuln.status')}</h2></div>
          <ul class="status">
            <li class:bad={v.kev}><Icon name={v.kev ? 'bolt' : 'check'} size={17} /><span>{v.kev ? t('vuln.kev.yes') : t('vuln.kev.no')}</span>
              {#if v.ransomware}<span class="tag bad"><Icon name="skull" size={12} />{t('news.ransom')}</span>{/if}</li>
            <li class:warn={v.exploits > 0}><Icon name={v.exploits > 0 ? 'bug' : 'check'} size={17} /><span>{v.exploits > 0 ? t('vuln.exploit.yes', { n: v.exploits }) : t('vuln.exploit.no')}</span></li>
            <li class:good={v.patch} class:warn={!v.patch}><Icon name={v.patch ? 'shield' : 'alert'} size={17} /><span>{v.patch ? t('vuln.patch.yes') : t('vuln.patch.no')}</span></li>
          </ul>
        </section>

        <section class="sec">
          <div class="sec-h"><h2>{t('vuln.weakness')}</h2></div>
          {#each v.cwe_info as c}
            <div class="cwe">
              <div class="cwe-h">
                <a class="tag code" href={safeUrl(c.url)} target="_blank" rel="noopener noreferrer">CWE-{c.id}<Icon name="external" size={11} /></a>
                {#if c.card}<h3>{tr(c.card.name)}</h3>{/if}
                <a class="small muted all" href="#/news?cwe={c.id}&days=0">{t('common.all')}</a>
              </div>
              {#if c.card}
                <dl>
                  <dt>{t('vuln.what')}</dt><dd>{tr(c.card.what)}</dd>
                  <dt>{t('vuln.how')}</dt><dd>{tr(c.card.exploit)}</dd>
                  <dt>{t('vuln.fix')}</dt><dd>{tr(c.card.prevent)}</dd>
                </dl>
              {:else}
                <p class="small muted" style="margin-top:8px">{t('vuln.nocard')}</p>
              {/if}
            </div>
          {:else}
            <p class="small muted">{t('vuln.noweak')}</p>
          {/each}
        </section>

        {#if v.explain?.length}
          <section class="sec">
            <div class="sec-h"><h2>{t('vuln.cvss')}</h2></div>
            <ul class="cvss">
              {#each v.explain as p}<li class={p.level}><span class="mark" aria-hidden="true"></span>{tr(p.text)}</li>{/each}
            </ul>
            <p class="tiny faint mono" style="margin:12px 0 0; overflow-wrap:anywhere">{v.vector}</p>
          </section>
        {/if}

        <section class="sec">
          <div class="sec-h"><h2>{t('vuln.description')}</h2><span class="small faint">{t('news.en')}</span></div>
          <p class="desc">{v.full_description}</p>
          {#if v.products?.length}
            <h3 class="sub-h">{t('vuln.products')}</h3>
            <div class="row tight">{#each v.products as p}<span class="tag">{p}</span>{/each}</div>
          {/if}
        </section>

        {#if v.kev_info}
          <section class="sec">
            <div class="sec-h"><h2>{t('vuln.kevinfo')}</h2></div>
            <p><b>{v.kev_info.Name}</b> — {v.kev_info.Vendor} {v.kev_info.Product}</p>
            <p class="muted">{v.kev_info.Description}</p>
            <dl class="kv small">
              <dt>{t('vuln.added')}</dt><dd>{fmtDate(v.kev_info.DateAdded)}</dd>
              <dt>{t('vuln.due')}</dt><dd>{fmtDate(v.kev_info.Due)}</dd>
              <dt>{t('vuln.action')}</dt><dd>{v.kev_info.Action}</dd>
            </dl>
          </section>
        {/if}
      </div>

      <div class="col-side">
        <section class="sec">
          <div class="sec-h"><h2>{t('vuln.lab')}</h2></div>
          {#if labs.length}<LabList {labs} />{:else}<p class="small muted">{t('vuln.nolab')}</p>{/if}
        </section>

        {#if v.advisories?.length}
          <section class="sec">
            <div class="sec-h"><h2>{t('vuln.advisories')}</h2></div>
            {#each v.advisories as a}
              <div class="adv">
                <a class="mono small ext" href={safeUrl(a.html_url)} target="_blank" rel="noopener noreferrer">{a.ghsa_id}<Icon name="external" size={12} /></a>
                <p class="small" style="margin:4px 0">{a.summary}</p>
                {#each a.vulnerabilities || [] as p}
                  <div class="tiny mono muted">{p.package.ecosystem}/{p.package.name} <span class="faint">{p.vulnerable_version_range}</span>
                    {#if p.first_patched_version}<span class="okc"> · {t('vuln.fixed')} {p.first_patched_version}</span>{/if}</div>
                {/each}
              </div>
            {/each}
          </section>
        {/if}

        {#if v.exploit_list?.length}
          <section class="sec">
            <div class="sec-h"><h2>{t('vuln.exploits')}</h2></div>
            {#each v.exploit_list as e}
              <a class="exp" href={safeUrl(e.url)} target="_blank" rel="noopener noreferrer">
                <span class="mono tiny faint">EDB-{e.edb_id}</span>
                <span class="small et">{e.title}</span>
                <span class="tiny faint">{e.type} · {e.platform} · {fmtDate(e.published)}{e.verified ? ' · ' + t('vuln.verified') : ''}</span>
              </a>
            {/each}
          </section>
        {/if}

        {#if v.refs?.length}
          <section class="sec">
            <div class="sec-h"><h2>{t('vuln.refs')}</h2></div>
            <ul class="refs">
              {#each v.refs.slice(0, 15) as r}
                <li><a href={safeUrl(r.url)} target="_blank" rel="noopener noreferrer" class="small ext">{refHost(r.url)}<Icon name="external" size={11} /></a>
                  {#each (r.tags || []).slice(0, 2) as tg}<span class="tag">{tg}</span>{/each}</li>
              {/each}
            </ul>
          </section>
        {/if}
      </div>
    </div>
    <NewsCredits />
  {/if}
</div>

<style>
  .head { display: flex; gap: 18px; align-items: center; margin: 0 0 32px; }
  .big { width: 76px; height: 76px; border-radius: var(--r-l); display: grid; place-content: center; text-align: center; flex: none; }
  .big b { font: 700 1.625rem/1 var(--sans); }
  .big span { font: 650 0.6875rem/1 var(--sans); font-stretch: 85%; letter-spacing: 0.08em; margin-top: 5px; }
  .head h1 { overflow-wrap: anywhere; font-size: 1.625rem; }
  .title { font-weight: 600; font-size: 1.0625rem; margin: 4px 0; }
  .dates { display: flex; flex-wrap: wrap; margin: 0; }
  .dates span + span::before { content: '·'; margin: 0 8px; }
  .cols { display: grid; grid-template-columns: minmax(0, 1fr) 340px; gap: 56px; align-items: start; }
  .col-main, .col-side { min-width: 0; }
  .col-main p, .col-main li, .col-main dd { max-width: var(--measure); }
  /* the side facts stay in view while the long weakness text scrolls */
  @media (min-width: 981px) {
    .col-side { position: sticky; top: 0; max-height: 100dvh; overflow-y: auto; padding: 24px 4px 24px 0; margin-top: -24px; }
  }
  .sub-h { font-size: 0.9375rem; margin: 18px 0 8px; }
  .status { list-style: none; margin: 0; padding: 0; display: grid; gap: 10px; }
  .status li { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; color: var(--ink-2); }
  .status li.bad { color: var(--danger); font-weight: 600; }
  .status li.warn { color: var(--warn); }
  .status li.good { color: var(--ok); }
  .cwe + .cwe { margin-top: 20px; padding-top: 16px; border-top: 1px solid var(--line); }
  .cwe-h { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; }
  .cwe-h h3 { font-size: 1rem; }
  .all { margin-left: auto; }
  .cwe dl { margin: 12px 0 0; display: grid; gap: 4px; max-width: var(--measure); }
  .cwe dt { font-size: 0.8125rem; font-weight: 650; color: var(--ink-2); margin-top: 8px; }
  .cwe dd { margin: 0; }
  .cvss { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
  .cvss li { display: flex; gap: 10px; align-items: baseline; }
  .mark { width: 9px; height: 9px; border-radius: 2px; flex: none; transform: translateY(1px); background: var(--ink-3); }
  .cvss li.bad .mark { background: var(--danger); }
  .cvss li.warn .mark { background: var(--warn); }
  .cvss li.ok .mark { background: var(--ok); }
  .desc { white-space: pre-line; overflow-wrap: anywhere; max-width: var(--measure); }
  .kv { display: grid; grid-template-columns: auto 1fr; gap: 6px 14px; margin: 10px 0 0; }
  .kv dt { color: var(--ink-3); }
  .kv dd { margin: 0; }
  .ext { display: inline-flex; align-items: center; gap: 5px; }
  .ext :global(svg) { color: var(--ink-3); }
  .adv + .adv { margin-top: 12px; padding-top: 12px; border-top: 1px solid var(--line); }
  .exp { display: grid; gap: 2px; padding: 9px 0; border-bottom: 1px solid var(--line); color: inherit; }
  .exp:first-of-type { border-top: 1px solid var(--line); }
  .exp:hover { text-decoration: none; }
  .exp:hover .et { text-decoration: underline; text-decoration-color: var(--ink-3); }
  .refs { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
  .refs li { display: flex; gap: 6px; align-items: center; flex-wrap: wrap; overflow-wrap: anywhere; }
  @media (max-width: 980px) { .cols { grid-template-columns: minmax(0, 1fr); gap: 0; } .col-side { margin-top: 36px; } }
  @media (max-width: 720px) { .big { width: 62px; height: 62px; } .big b { font-size: 1.3rem; } .head { gap: 14px; } .head h1 { font-size: 1.4375rem; } }
</style>
