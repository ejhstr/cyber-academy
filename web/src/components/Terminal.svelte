<script>
  import { onMount, onDestroy, untrack } from 'svelte'
  import { Terminal } from '@xterm/xterm'
  import { FitAddon } from '@xterm/addon-fit'
  import '@xterm/xterm/css/xterm.css'
  import { app } from '../lib/app.svelte.js'
  import { t as tUI, tEn } from '../lib/i18n.svelte.js'
  import Icon from './Icon.svelte'

  // WebSocket terminal into the attacker container (tmux session `session`).
  // en: labels stay in English whatever the UI language (used inside certification tests).
  let { session = 'main', height = '440px', en = false } = $props()
  const t = (k, v) => (en ? tEn(k, v) : tUI(k, v))

  let el
  let term, fit, ws, ro
  let dead = false
  let status = $state('idle') // idle | connecting | open | closed
  let error = $state('')
  let full = $state(false)
  let ctrl = $state(false) // sticky Ctrl for touch keyboards
  let scrolledUp = $state(false) // viewport is not at the bottom: show "back to bottom"
  const enc = new TextEncoder()
  const FONT = "'JetBrains Mono', 'DejaVu Sans Mono', monospace"

  function connect() {
    if (!term) return
    try { ws?.close() } catch {}
    error = ''
    status = 'connecting'
    fit.fit()
    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    const url = `${proto}://${location.host}/api/terminal?session=${encodeURIComponent(session)}&cols=${term.cols}&rows=${term.rows}`
    ws = new WebSocket(url)
    ws.binaryType = 'arraybuffer'
    ws.onopen = () => { status = 'open'; term.focus(); sendResize() }
    ws.onmessage = (e) => {
      term.write(typeof e.data === 'string' ? e.data : new Uint8Array(e.data))
    }
    ws.onclose = (e) => {
      status = 'closed'
      if (e.reason) error = e.reason
    }
    ws.onerror = () => { error = error || t('term.closed') }
  }

  function send(data) {
    if (ws?.readyState === WebSocket.OPEN) ws.send(enc.encode(data))
  }

  function sendResize() {
    if (ws?.readyState === WebSocket.OPEN && term) {
      ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }))
    }
  }

  function key(seq) {
    send(seq)
    term?.focus()
  }

  function toggleFull() {
    full = !full
    setTimeout(() => { fit?.fit(); sendResize(); term?.focus() }, 30)
  }

  function init() {
    if (dead) return
    const small = window.innerWidth < 720
    term = new Terminal({
      cursorBlink: false,
      fontFamily: FONT,
      fontSize: small ? 13 : 14,
      lineHeight: 1.15,
      scrollback: 10000,
      smoothScrollDuration: 0,
      allowProposedApi: false,
      theme: {
        background: '#0c0d10', foreground: '#e6e6e1', cursor: '#e6e6e1', cursorAccent: '#0c0d10',
        selectionBackground: '#3b3f47',
        black: '#16181c', red: '#ff6f61', green: '#49c387', yellow: '#f2c230', blue: '#6aa5ff',
        magenta: '#c792ea', cyan: '#4fc8d4', white: '#e6e6e1',
        brightBlack: '#6b6f77', brightRed: '#ff8a7e', brightGreen: '#6fd6a0', brightYellow: '#ffd75e',
        brightBlue: '#8dbaff', brightMagenta: '#d8adf0', brightCyan: '#7fdbe4', brightWhite: '#ffffff',
      },
    })
    fit = new FitAddon()
    term.loadAddon(fit)
    term.open(el)
    fit.fit()
    term.onData((d) => {
      if (ctrl && d.length === 1) {
        const c = d.toUpperCase().charCodeAt(0)
        if (c >= 64 && c <= 95) d = String.fromCharCode(c - 64)
        ctrl = false
      }
      send(d)
    })
    term.onResize(sendResize)
    // Programs can ask a terminal about itself: type, cursor position, colours… tmux answers them.
    // This terminal sees the same questions, and its answers would be typed into the shell.
    for (const id of [
      { final: 'c' }, { prefix: '>', final: 'c' }, { final: 'n' }, { prefix: '?', final: 'n' }, { final: 't' },
      { intermediates: '$', final: 'p' }, { prefix: '?', intermediates: '$', final: 'p' },
    ]) term.parser.registerCsiHandler(id, () => true)
    term.parser.registerDcsHandler({ intermediates: '$', final: 'q' }, () => true)
    for (const id of [4, 10, 11, 12]) term.parser.registerOscHandler(id, (d) => d.split(';').includes('?'))
    // and ten characters are enough to ask for two billion empty lines, which would freeze the page
    for (const final of 'bILMSTZ') term.parser.registerCsiHandler({ final }, (p) => p[0] > 9999)
    // the server replays tmux history on connect, so scrolling back works after a reconnect too
    const updateScrolled = () => {
      const b = term.buffer.active
      scrolledUp = b.viewportY < b.baseY
    }
    term.onScroll(updateScrolled)
    term.onWriteParsed(updateScrolled)
    ro = new ResizeObserver(() => { try { fit.fit() } catch {} })
    ro.observe(el)
    // a link on another site can open this page: start the attacker box only once the owner is here
    if (navigator.userActivation?.hasBeenActive ?? true) connect()
    else window.addEventListener('click', () => { if (status === 'idle' && !dead) connect() }, { once: true })
  }

  onMount(() => {
    // measure the cell size with the real font, not the fallback, or columns drift
    const size = window.innerWidth < 720 ? 13 : 14
    const wait = document.fonts?.load ? document.fonts.load(`${size}px 'JetBrains Mono'`) : Promise.resolve()
    Promise.race([wait, new Promise((r) => setTimeout(r, 1500))]).catch(() => {}).finally(init)
  })

  // phones drop the WebSocket when the app goes to the background: reconnect on return
  function onVisible() {
    if (document.visibilityState === 'visible' && status === 'closed' && term) connect()
  }

  // the start of a lab can replace the attacker box, and that closes this terminal: reconnect after it
  let started = $derived(app.status?.op?.done && app.status.op.kind !== 'stop' ? app.status.op.started : '')
  $effect(() => {
    if (started) untrack(() => { if (status === 'closed') connect() })
  })

  function scrollPage(n) {
    term?.scrollPages(n)
  }
  function toBottom() {
    term?.scrollToBottom()
    term?.focus()
  }

  onDestroy(() => {
    dead = true
    ro?.disconnect()
    try { ws?.close() } catch {}
    term?.dispose()
  })

  // key legends; arrows are drawn icons
  const keys = [
    ['Esc', '\x1b'], ['Tab', '\t'], [{ icon: 'chev-up', label: '↑' }, '\x1b[A'], [{ icon: 'chev-down', label: '↓' }, '\x1b[B'],
    [{ icon: 'back', label: '←' }, '\x1b[D'], [{ icon: 'chevron', label: '→' }, '\x1b[C'],
    ['|', '|'], ['/', '/'], ['-', '-'], ['~', '~'], ['C-c', '\x03'], ['C-d', '\x04'],
  ]
</script>

<svelte:window onkeydown={(e) => { if (full && e.key === 'Escape' && e.shiftKey) toggleFull() }} />
<svelte:document onvisibilitychange={onVisible} />

<div class="term" class:full>
  <div class="bar">
    <span class="dot" class:on={status === 'open'} class:warn={status === 'connecting'} class:off={status === 'closed'}></span>
    <span class="mono who ellipsis grow">attacker · tmux:{session}</span>
    {#if status === 'connecting'}<span class="tiny dim">{t('term.connecting')}</span>{/if}
    {#if status === 'closed' || status === 'idle'}
      <button class="tbtn solid" onclick={connect}><Icon name="refresh" size={14} />
        {status === 'idle' ? t('term.connect') : t('term.reconnect')}</button>
    {/if}
    <button class="tbtn icon" onclick={() => scrollPage(-1)} title={t('term.pgup')} aria-label={t('term.pgup')}><Icon name="page-up" size={16} /></button>
    <button class="tbtn icon" onclick={() => scrollPage(1)} title={t('term.pgdn')} aria-label={t('term.pgdn')}><Icon name="page-down" size={16} /></button>
    <button class="tbtn icon" onclick={toggleFull} title={full ? t('term.exit') : t('term.fullscreen')} aria-label={full ? t('term.exit') : t('term.fullscreen')}>
      <Icon name={full ? 'shrink' : 'expand'} size={16} />
    </button>
  </div>
  {#if error && status === 'closed'}<div class="err small">{error}</div>{/if}
  <div class="screen-wrap" style="height:{full ? 'auto' : height}">
    <div class="screen" bind:this={el}></div>
    {#if scrolledUp}
      <button class="bottom" onclick={toBottom}><Icon name="arrow-down" size={14} />{t('term.bottom')}</button>
    {/if}
  </div>
  <div class="keys" role="toolbar" aria-label={t('term.keys')}>
    <button onclick={() => scrollPage(-1)} aria-label={t('term.pgup')}><Icon name="page-up" size={16} /></button>
    <button onclick={() => scrollPage(1)} aria-label={t('term.pgdn')}><Icon name="page-down" size={16} /></button>
    <button class:on={ctrl} aria-pressed={ctrl} onclick={() => { ctrl = !ctrl; term?.focus() }}>Ctrl</button>
    {#each keys as [k, seq]}
      {#if typeof k === 'string'}
        <button onclick={() => key(seq)}>{k}</button>
      {:else}
        <button onclick={() => key(seq)} aria-label={k.label}><Icon name={k.icon} size={16} /></button>
      {/if}
    {/each}
  </div>
</div>

<style>
  /* the attacker box stays dark in both themes */
  .term {
    --t-bg: #0c0d10; --t-bar: #131418; --t-line: #26282e; --t-line-2: #353840; --t-ink: #e6e6e1; --t-ink-2: #a9aba5;
    border: 1px solid var(--line); border-radius: var(--r-l); overflow: hidden; background: var(--t-bg);
    display: flex; flex-direction: column; color: var(--t-ink); --focus: var(--t-ink);
  }
  .term.full { position: fixed; inset: 0; z-index: 90; border-radius: 0; border: 0; padding-top: env(safe-area-inset-top); padding-bottom: env(safe-area-inset-bottom); }
  .bar { display: flex; align-items: center; gap: 6px; padding: 5px 6px 5px 12px; background: var(--t-bar); border-bottom: 1px solid var(--t-line); min-height: 40px; }
  .who { font-size: 0.8125rem; color: var(--t-ink-2); margin-left: 4px; }
  .dim { color: var(--t-ink-2); }
  .tbtn {
    display: inline-flex; align-items: center; justify-content: center; gap: 6px; height: 28px; padding: 0 10px;
    border-radius: var(--r); border: 1px solid transparent; background: transparent; color: var(--t-ink-2);
    font: 600 0.8125rem/1 var(--sans); cursor: pointer; flex: none;
  }
  .tbtn:hover { background: #1d1f24; color: var(--t-ink); }
  .tbtn.icon { width: 30px; padding: 0; }
  .tbtn.solid { background: var(--t-ink); color: var(--t-bg); }
  .tbtn.solid:hover { background: #ffffff; }
  .err { padding: 6px 12px; color: #ff6f61; background: rgba(255, 111, 97, 0.08); border-bottom: 1px solid var(--t-line); }
  .screen-wrap { position: relative; flex: 1 1 auto; min-height: 200px; display: flex; }
  .screen { padding: 8px 4px 4px 10px; flex: 1; min-width: 0; }
  .full .screen-wrap { height: auto; }
  .bottom {
    position: absolute; right: 18px; bottom: 12px; z-index: 5; display: inline-flex; align-items: center; gap: 6px;
    height: 30px; padding: 0 12px; border-radius: var(--r); border: 1px solid var(--t-line-2);
    background: var(--t-bar); color: var(--t-ink); font: 600 0.8125rem/1 var(--sans); cursor: pointer;
    box-shadow: 0 6px 16px rgba(0, 0, 0, 0.5);
  }
  .bottom:hover { background: #1d1f24; }
  .keys { display: none; gap: 4px; padding: 6px; overflow-x: auto; background: var(--t-bar); border-top: 1px solid var(--t-line); scrollbar-width: none; }
  .keys::-webkit-scrollbar { display: none; }
  .keys button {
    flex: none; min-width: 42px; height: 36px; padding: 0 10px; border-radius: var(--r); border: 1px solid var(--t-line-2);
    background: #1a1c20; color: var(--t-ink); font: 600 0.8125rem/1 var(--mono); cursor: pointer;
    display: inline-flex; align-items: center; justify-content: center;
  }
  .keys button.on { background: var(--t-ink); color: var(--t-bg); border-color: var(--t-ink); }
  @media (pointer: coarse), (max-width: 720px) { .keys { display: flex; } }
  :global(.xterm .xterm-viewport) { background: transparent !important; scrollbar-color: #3b3f47 transparent; }
</style>
