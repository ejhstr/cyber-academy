<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { app, saveSettings } from '../lib/app.svelte.js'
  import { t, i18n, fmtDate } from '../lib/i18n.svelte.js'
  import { getTheme, setTheme } from '../lib/theme.js'
  import Icon from '../components/Icon.svelte'
  import NewsCredits from '../components/NewsCredits.svelte'

  let msg = $state('')
  let stats = $state(null)
  let theme = $state(getTheme())
  onMount(async () => { try { stats = await api.get('/api/news/stats') } catch {} })

  function pickTheme(m) {
    theme = m
    setTheme(m)
  }
  async function backup() {
    try {
      const r = await api.post('/api/backup')
      msg = t('set.backup.done', { f: r.file })
    } catch (e) { msg = e.message }
  }
  async function reload() {
    try {
      const r = await api.post('/api/reload')
      msg = t('set.reload.done', { n: r.labs })
    } catch (e) { msg = e.message }
  }
  let st = $derived(app.status)
</script>

<div class="page">
<div class="set">
  <div class="page-head"><h1>{t('set.title')}</h1></div>

  <div class="opts">
    <div class="opt">
      <div class="grow"><b>{t('set.lang')}</b></div>
      <div class="seg" role="group" aria-label={t('set.lang')}>
        <button aria-pressed={i18n.lang === 'it'} onclick={() => saveSettings({ lang: 'it' })}>Italiano</button>
        <button aria-pressed={i18n.lang === 'en'} onclick={() => saveSettings({ lang: 'en' })}>English</button>
      </div>
    </div>
    <div class="opt">
      <div class="grow"><b>{t('set.theme')}</b><div class="small muted">{t('set.theme.sub')}</div></div>
      <div class="seg" role="group" aria-label={t('set.theme')}>
        {#each ['auto', 'dark', 'light'] as m}
          <button aria-pressed={theme === m} onclick={() => pickTheme(m)}>{t('set.theme.' + m)}</button>
        {/each}
      </div>
    </div>
    <div class="opt">
      <label class="grow" for="hardcore"><b>{t('set.hardcore')}</b><div class="small muted">{t('set.hardcore.sub')}</div></label>
      <span class="switch">
        <input id="hardcore" type="checkbox" checked={app.settings.hardcore} onchange={(e) => saveSettings({ hardcore: e.currentTarget.checked })} />
        <span></span>
      </span>
    </div>
    <div class="opt">
      <div class="grow"><b>{t('set.backup')}</b><div class="small muted">{t('set.backup.sub')}</div></div>
      <button class="btn" onclick={backup}>{t('set.backup.now')}</button>
    </div>
  </div>
  {#if msg}<p class="notice ok small mono" style="overflow-wrap:anywhere; margin-top:14px" role="status">{msg}</p>{/if}

  <section class="sec">
    <div class="sec-h"><h2>{t('set.system')}</h2>
      <button class="btn sm" onclick={reload}><Icon name="refresh" size={14} />{t('set.reload')}</button></div>
    <dl class="kv">
      <dt>{t('home.docker')}</dt>
      <dd><span class="dot" class:on={st?.docker} class:off={st && !st.docker}></span>{st?.docker ? t('home.docker.ok') : t('home.docker.ko')}</dd>
      <dt>{t('home.memfree')}</dt><dd class="num">{st?.mem_free_mb ?? '–'} / {st?.mem_total_mb ?? '–'} MB</dd>
      <dt>{t('set.access')}</dt>
      <dd class="mono small">http://localhost:{st?.port}{#if st?.tailscale_ip}<br />http://{st.tailscale_ip}:{st.port}{/if}</dd>
    </dl>
    {#if st && !st.docker}
      <p class="notice warn small" style="margin-top:12px">{t('set.docker.fix')}<br /><code>sudo usermod -aG docker $USER</code></p>
    {/if}
  </section>

  {#if stats?.sources}
    <section class="sec">
      <div class="sec-h"><h2>{t('set.sources')}</h2></div>
      <table class="small">
        <tbody>
          {#each stats.sources as s}
            <tr>
              <td class="mono">{s.source}</td>
              <td><span class="dot" class:on={!s.error} class:off={s.error}></span></td>
              <td class="faint">{s.last_ok ? fmtDate(s.last_ok, true) : '–'}</td>
              <td class="faint" style="text-align:right">{s.items}</td>
            </tr>
            {#if s.error}<tr><td colspan="4" class="tiny" style="color:var(--danger)">{s.error.slice(0, 200)}</td></tr>{/if}
          {/each}
        </tbody>
      </table>
      <p class="tiny faint num" style="margin:10px 0 0">CWE: {stats.cwe_cards} · KEV: {stats.kev_total}</p>
    </section>
  {/if}

  <section class="sec">
    <div class="sec-h"><h2>{t('set.about')}</h2></div>
    <dl class="kv">
      <dt>{t('set.version')}</dt><dd class="mono small">{st?.version ?? '–'}</dd>
      <dt>{t('set.licence')}</dt><dd>{t('set.licence.v')}</dd>
    </dl>
    <p class="small muted" style="margin:12px 0 0; max-width:62ch">{t('set.ai')}</p>
  </section>
  <NewsCredits />
</div>
</div>

<style>
  .set { max-width: 760px; }
  .opts { border-top: 1px solid var(--line); }
  .opt { display: flex; align-items: center; gap: 20px; padding: 16px 0; border-bottom: 1px solid var(--line); flex-wrap: wrap; }
  .opt .small { margin-top: 2px; max-width: 52ch; }
  label.grow { cursor: pointer; }
  .kv { display: grid; grid-template-columns: auto 1fr; gap: 8px 20px; margin: 0; }
  .kv dt { color: var(--ink-3); }
  .kv dd { margin: 0; display: flex; align-items: center; gap: 7px; flex-wrap: wrap; overflow-wrap: anywhere; }
  table { width: 100%; border-collapse: collapse; }
  td { padding: 8px 6px 8px 0; border-bottom: 1px solid var(--line); }
  tr:first-child td { border-top: 1px solid var(--line); }
</style>
