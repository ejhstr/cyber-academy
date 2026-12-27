<script>
  import { onMount } from 'svelte'
  import { route, go } from './lib/router.svelte.js'
  import { t, tr } from './lib/i18n.svelte.js'
  import { app, startPolling, loadSettings, loadPaths } from './lib/app.svelte.js'
  import { stationCode } from './lib/lines.js'
  import Icon from './components/Icon.svelte'
  import Confirm from './components/Confirm.svelte'
  import Home from './pages/Home.svelte'
  import Paths from './pages/Paths.svelte'
  import Labs from './pages/Labs.svelte'
  import Lab from './pages/Lab.svelte'
  import TerminalPage from './pages/TerminalPage.svelte'
  import News from './pages/News.svelte'
  import Vuln from './pages/Vuln.svelte'
  import Settings from './pages/Settings.svelte'
  import Guides from './pages/Guides.svelte'
  import Flash from './pages/Flash.svelte'
  import FlashDeck from './pages/FlashDeck.svelte'
  import Maps from './pages/Maps.svelte'
  import Certs from './pages/Certs.svelte'
  import Cert from './pages/Cert.svelte'
  import ExamRun from './pages/ExamRun.svelte'
  import ExamReport from './pages/ExamReport.svelte'

  onMount(() => {
    loadSettings()
    loadPaths()
    startPolling()
  })

  const nav = [
    { id: '', icon: 'home', key: 'nav.home' },
    { id: 'paths', icon: 'compass', key: 'nav.paths' },
    { id: 'labs', icon: 'flask', key: 'nav.labs' },
    { id: 'flash', icon: 'bolt', key: 'nav.flash' },
    { id: 'maps', icon: 'graph', key: 'nav.maps' },
    { id: 'certs', icon: 'award', key: 'nav.certs', short: 'nav.short.certs' },
    { id: 'guides', icon: 'book', key: 'nav.guides' },
    { id: 'terminal', icon: 'terminal', key: 'nav.terminal' },
    { id: 'news', icon: 'news', key: 'nav.news' },
    { id: 'settings', icon: 'settings', key: 'nav.settings', short: 'nav.short.settings' },
  ]
  let section = $derived(route.parts[0] || '')
  let rank = $derived(app.status?.rank)
  let lines = $derived(app.paths.filter((p) => p.status === 'available'))
  let running = $derived(app.status?.running_lab || '')
</script>

<div class="shell">
  <aside class="rail">
    <a class="brand" href="#/">
      <b>Cyber Academy</b>
      <small>{t('brand.sub')}</small>
    </a>
    <nav class="nav" aria-label="Menu">
      {#each nav as n}
        <a href="#/{n.id}" class:on={section === n.id} aria-current={section === n.id ? 'page' : undefined}>
          <Icon name={n.icon} size={18} />{t(n.key)}
        </a>
      {/each}
    </nav>

    {#if lines.length}
      <div class="legend">
        <h2>{t('nav.lines')}</h2>
        <ul>
          {#each lines as p (p.id)}
            <li data-line={p.id}>
              <a href="#/paths/{p.id}" class:on={section === 'paths' && route.parts[1] === p.id}>
                <span class="chip s">{p.order}</span><span class="ellipsis">{tr(p.title)}</span>
              </a>
            </li>
          {/each}
        </ul>
      </div>
    {/if}

    <div class="foot">
      {#if running}
        <a class="running" href="#/labs/{running}">
          <span class="dot on"></span><span class="code">{stationCode(running)}</span>
          <span class="faint small">{t('status.running')}</span>
        </a>
      {/if}
      {#if rank}
        <div class="small"><span class="faint">{t('home.rankof')}</span> <b>{tr(rank.name)}</b>
          <span class="faint num">· {app.status.points} {t('common.pts')}</span></div>
      {/if}
      <div class="tiny faint row tight">
        <span class="dot" class:on={app.status?.docker} class:off={app.status && !app.status.docker}></span>
        <span class="num">Docker · {app.status?.mem_free_mb ?? '–'} MB {t('common.free')}</span>
      </div>
    </div>
  </aside>

  <main>
    {#if app.offline}
      <div class="offline" role="status"><Icon name="alert" size={15} />{t('app.offline')}</div>
    {/if}
    {#key route.parts.join('/')}
      {#if section === ''}<Home />
      {:else if section === 'paths'}<Paths id={route.parts[1]} />
      {:else if section === 'labs' && route.parts[1]}<Lab id={route.parts[1]} />
      {:else if section === 'labs'}<Labs />
      {:else if section === 'terminal'}<TerminalPage />
      {:else if section === 'news' && route.parts[1]}<Vuln id={route.parts[1]} />
      {:else if section === 'news'}<News />
      {:else if section === 'settings'}<Settings />
      {:else if section === 'guides'}<Guides id={route.parts[1]} />
      {:else if section === 'flash' && route.parts[1]}<FlashDeck id={route.parts[1]} />
      {:else if section === 'flash'}<Flash />
      {:else if section === 'maps'}<Maps area={route.parts[1]} />
      {:else if section === 'certs' && route.parts[2] === 'run' && route.parts[3]}<ExamRun exam={route.parts[1]} id={route.parts[3]} />
      {:else if section === 'certs' && route.parts[2] === 'report' && route.parts[3]}<ExamReport exam={route.parts[1]} id={route.parts[3]} />
      {:else if section === 'certs' && route.parts[1]}<Cert id={route.parts[1]} />
      {:else if section === 'certs'}<Certs />
      {:else}<div class="page"><h1>404</h1><p class="muted">{location.hash}</p><button class="btn" onclick={() => go('')}>{t('nav.home')}</button></div>
      {/if}
    {/key}
  </main>

  <nav class="tabs" aria-label="Menu">
    {#each nav as n}
      <a href="#/{n.id}" class:on={section === n.id} aria-current={section === n.id ? 'page' : undefined}>
        <Icon name={n.icon} size={20} /><span>{t(n.short || n.key)}</span>
      </a>
    {/each}
  </nav>
</div>

<Confirm />

<style>
  .shell { display: grid; grid-template-columns: var(--rail-w) minmax(0, 1fr); min-height: 100vh; min-height: 100dvh; }
  .rail {
    position: sticky; top: 0; height: 100vh; height: 100dvh; overflow-y: auto; display: flex; flex-direction: column;
    background: var(--rail); border-right: 1px solid var(--line); padding: 20px 12px 16px;
  }
  .brand { display: block; padding: 2px 10px 22px; color: var(--ink); }
  .brand:hover { text-decoration: none; }
  .brand b { display: block; font-size: 1.0625rem; font-weight: 750; letter-spacing: -0.01em; }
  .brand small { display: block; font-size: 0.75rem; color: var(--ink-3); margin-top: 1px; }

  .nav { display: grid; gap: 2px; }
  .nav a {
    display: flex; align-items: center; gap: 11px; height: 36px; padding: 0 10px; border-radius: var(--r);
    color: var(--ink-2); font-weight: 550;
  }
  .nav a :global(svg) { color: var(--ink-3); }
  .nav a:hover { background: var(--raise); color: var(--ink); text-decoration: none; }
  .nav a.on { background: var(--raise); color: var(--ink); font-weight: 650; }
  .nav a.on :global(svg) { color: var(--ink); }

  .legend { margin-top: 28px; padding: 0 10px; }
  .legend h2 { font-size: 0.75rem; font-weight: 600; color: var(--ink-3); margin-bottom: 6px; }
  .legend ul { list-style: none; padding: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 1px; }
  .legend a { display: flex; align-items: center; gap: 10px; height: 30px; color: var(--ink-2); font-size: 0.875rem; font-stretch: 84%; min-width: 0; }
  .legend a:hover { color: var(--ink); text-decoration: none; }
  .legend a.on { color: var(--ink); font-weight: 650; }

  .foot { margin-top: auto; padding: 16px 10px 0; display: grid; gap: 8px; }
  .running { display: flex; align-items: center; gap: 8px; color: var(--ink); }
  .running:hover { text-decoration: none; }
  .running:hover .code { text-decoration: underline; }

  main { min-width: 0; }
  .offline {
    display: flex; align-items: center; justify-content: center; gap: 8px; padding: 8px 16px;
    background: var(--raise); color: var(--warn); border-bottom: 1px solid var(--line); font-size: 0.875rem;
  }
  .tabs { display: none; }

  @media (max-width: 720px) {
    .shell { grid-template-columns: minmax(0, 1fr); }
    .rail { display: none; }
    .tabs {
      display: grid; grid-template-columns: repeat(10, minmax(0, 1fr)); position: fixed; left: 0; right: 0; bottom: 0; z-index: 50;
      height: calc(var(--tab-h) + env(safe-area-inset-bottom)); padding-bottom: env(safe-area-inset-bottom);
      background: var(--rail); border-top: 1px solid var(--line);
    }
    .tabs a {
      position: relative; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 4px;
      color: var(--ink-3); font: 600 0.6875rem/1 var(--sans); font-stretch: 82%; min-width: 0;
    }
    .tabs a:hover { text-decoration: none; }
    .tabs a.on { color: var(--ink); }
    .tabs a.on::before { content: ''; position: absolute; top: -1px; left: 24%; right: 24%; height: 2px; background: var(--ink); border-radius: 0 0 2px 2px; }
    .tabs span { max-width: 100%; padding: 0 2px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  }
</style>
