<script>
  import { onMount } from 'svelte'
  import { api } from '../lib/api.js'
  import { t, tr } from '../lib/i18n.svelte.js'
  import { route, go } from '../lib/router.svelte.js'
  import Icon from '../components/Icon.svelte'

  let { area } = $props()

  let data = $state(null)
  let loading = $state(true)
  let err = $state(false)
  let selId = $state(null)

  onMount(async () => {
    try { data = await api.get('/api/maps') } catch { err = true }
    loading = false
  })

  // One stable colour per area (metro-line spirit). Not all areas have a path
  // line colour, so the map carries its own complete palette.
  const COLORS = {
    web: '#1fb866', blue: '#2bb3a3', network: '#c06bdc', ad: '#4a8af0',
    linux: '#e8923d', privesc: '#f2bd00', redteam: '#ff5a52', binary: '#8b8e88',
  }
  const color = (a) => COLORS[a] || '#8b8e88'

  let nodeById = $derived.by(() => {
    const m = {}
    if (data) for (const n of data.nodes) m[n.id] = n
    return m
  })
  let totalUnlocked = $derived(data ? data.areas.reduce((s, a) => s + a.unlocked, 0) : 0)
  let totalAll = $derived(data ? data.areas.reduce((s, a) => s + a.total, 0) : 0)

  // ---- deterministic layout (same input -> same picture every time) ----
  function hashStr(s) { let h = 2166136261 >>> 0; for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 16777619) } return h >>> 0 }
  function mulberry32(a) { return function () { a |= 0; a = (a + 0x6d2b79f5) | 0; let t = Math.imul(a ^ (a >>> 15), 1 | a); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296 } }

  // Force-directed layout in abstract units: linked concepts pull into clusters,
  // everything repels. Returns RAW positions so the group geometry is preserved
  // (scaled uniformly to px later -- no axis stretching that would deform groups).
  function forceLayout(nodes, edges, seed) {
    const n = nodes.length
    if (n === 0) return []
    if (n === 1) return [{ x: 0, y: 0 }]
    const rnd = mulberry32(seed)
    const pos = nodes.map((_, i) => { const a = (i / n) * Math.PI * 2; return { x: Math.cos(a) + (rnd() - 0.5) * 0.4, y: Math.sin(a) + (rnd() - 0.5) * 0.4 } })
    const idx = {}; nodes.forEach((nd, i) => (idx[nd.id] = i))
    const E = []; for (const e of edges) { const a = idx[e.from], b = idx[e.to]; if (a != null && b != null) E.push([a, b]) }
    for (let it = 0; it < 260; it++) {
      for (let i = 0; i < n; i++) for (let j = i + 1; j < n; j++) {
        let dx = pos[i].x - pos[j].x, dy = pos[i].y - pos[j].y
        const d2 = dx * dx + dy * dy || 1e-4, d = Math.sqrt(d2), f = 0.085 / d2
        dx /= d; dy /= d; pos[i].x += dx * f; pos[i].y += dy * f; pos[j].x -= dx * f; pos[j].y -= dy * f
      }
      for (const [a, b] of E) {
        let dx = pos[b].x - pos[a].x, dy = pos[b].y - pos[a].y
        const d = Math.sqrt(dx * dx + dy * dy) || 1e-4, f = (d - 0.8) * 0.07
        dx /= d; dy /= d; pos[a].x += dx * f; pos[a].y += dy * f; pos[b].x -= dx * f; pos[b].y -= dy * f
      }
      for (let i = 0; i < n; i++) { pos[i].x *= 0.99; pos[i].y *= 0.99 }
    }
    return pos
  }

  // Anisotropic de-overlap: labels are wide and short, so only nudge apart the
  // pairs whose label boxes actually overlap, along the shorter axis. Clusters
  // (groups) stay intact because well-spaced pairs are left untouched.
  function relaxBoxes(pts, halfW, halfH, iters) {
    const n = pts.length
    for (let it = 0; it < iters; it++) {
      for (let i = 0; i < n; i++) for (let j = i + 1; j < n; j++) {
        let dx = pts[i].x - pts[j].x, dy = pts[i].y - pts[j].y
        if (dx === 0 && dy === 0) { pts[i].x += 0.7; pts[j].x -= 0.7; dx = 1.4 }
        const ox = 2 * halfW - Math.abs(dx), oy = 2 * halfH - Math.abs(dy)
        if (ox > 0 && oy > 0) {
          if (ox <= oy) { const p = (ox / 2) * (dx < 0 ? -1 : 1); pts[i].x += p; pts[j].x -= p }
          else { const p = (oy / 2) * (dy < 0 ? -1 : 1); pts[i].y += p; pts[j].y -= p }
        }
      }
    }
  }

  // ---- area (level 2) ----
  let areaNodes = $derived.by(() => (data && area ? data.nodes.filter((n) => n.area === area) : []))
  let areaEdges = $derived.by(() => (data && area ? data.edges.filter((e) => nodeById[e.from]?.area === area && nodeById[e.to]?.area === area) : []))

  const PAD = 80 // empty margin around the whole constellation (world px)

  // Build the area constellation once: force layout clusters linked concepts into
  // groups, then a single UNIFORM scale to a target overall extent keeps those
  // group shapes (no axis stretch), an anisotropic pass separates overlapping
  // labels, and the world is sized to the result.
  let areaLayout = $derived.by(() => {
    const ns = areaNodes
    if (!ns.length) return { nodes: [], w: 680, h: 440 }
    const raw = forceLayout(ns, areaEdges, hashStr('area:' + area))
    let minx = Infinity, miny = Infinity, maxx = -Infinity, maxy = -Infinity
    for (const p of raw) { if (p.x < minx) minx = p.x; if (p.x > maxx) maxx = p.x; if (p.y < miny) miny = p.y; if (p.y > maxy) maxy = p.y }
    const span = 150 * Math.sqrt(ns.length)            // target overall extent (px)
    const s = span / Math.max(maxx - minx || 1, maxy - miny || 1)
    const pts = raw.map((p) => ({ x: p.x * s, y: p.y * s }))
    relaxBoxes(pts, 82, 26, 70)                          // half label box ~164x52 px
    let nx = Infinity, ny = Infinity, mx = -Infinity, my = -Infinity
    for (const p of pts) { if (p.x < nx) nx = p.x; if (p.x > mx) mx = p.x; if (p.y < ny) ny = p.y; if (p.y > my) my = p.y }
    const nodes = ns.map((n, i) => ({ node: n, x: Math.round(pts[i].x - nx + PAD), y: Math.round(pts[i].y - ny + PAD) }))
    return { nodes, w: Math.max(Math.round(mx - nx + 2 * PAD), 440), h: Math.max(Math.round(my - ny + 2 * PAD), 320) }
  })
  let areaLayoutPx = $derived(areaLayout.nodes)
  let worldW = $derived(areaLayout.w)
  let worldH = $derived(areaLayout.h)
  let pxById = $derived.by(() => { const m = {}; for (const L of areaLayoutPx) m[L.node.id] = L; return m })

  // Edge segments trimmed to stop at the dot's edge, so links never run into the
  // concept's point.
  let areaEdgeLines = $derived.by(() => {
    const out = []
    for (const e of areaEdges) {
      const a = pxById[e.from], b = pxById[e.to]
      if (!a || !b) continue
      let dx = b.x - a.x, dy = b.y - a.y
      const d = Math.hypot(dx, dy) || 1
      const g = 13
      if (d <= 2 * g + 2) { out.push({ x1: a.x, y1: a.y, x2: b.x, y2: b.y }); continue }
      dx /= d; dy /= d
      out.push({ x1: a.x + dx * g, y1: a.y + dy * g, x2: b.x - dx * g, y2: b.y - dy * g })
    }
    return out
  })
  let areaStat = $derived(data && area ? data.areas.find((a) => a.area === area) : null)

  // ---- pan / zoom (area view) ----
  let viewport = $state(null)
  let zoom = $state(1)
  let panX = $state(0)
  let panY = $state(0)
  let minZoom = $state(0.3)
  const MAX_ZOOM = 3.5
  let active = $state(false) // interacting -> disable transition, hint GPU
  let fittedFor = $state(null)

  let pointers = new Map()
  let pinchPrev = 0
  let pointerMoved = false
  let wheelIdle = null

  const clampZoom = (z) => Math.max(minZoom, Math.min(MAX_ZOOM, z))

  const fitScale = () => Math.min(viewport.clientWidth / worldW, viewport.clientHeight / worldH)
  function centerAt(z) {
    const vw = viewport.clientWidth, vh = viewport.clientHeight
    zoom = z
    panX = vw / 2 - (worldW / 2) * z
    panY = vh / 2 - (worldH / 2) * z
  }
  // "Adatta": zoom out until the whole area is in view (capped so tiny areas don't blow up).
  function fit() {
    if (!viewport || !viewport.clientWidth) return
    const s = Math.min(fitScale(), 1.5)
    minZoom = Math.min(s * 0.8, 0.35)
    centerAt(s)
  }
  // On open: a readable zoom, centred. Dense areas don't fit at a legible size, so
  // start zoomed in enough to read and let the user pan; the fit button shows all.
  function initialView() {
    if (!viewport || !viewport.clientWidth) return
    const fs = fitScale()
    minZoom = Math.min(fs * 0.8, 0.35)
    centerAt(Math.min(Math.max(fs, 0.9), 1.5))
  }

  function zoomAt(factor, cx, cy) {
    const nz = clampZoom(zoom * factor)
    if (nz === zoom) return
    const r = nz / zoom
    panX = cx - (cx - panX) * r
    panY = cy - (cy - panY) * r
    zoom = nz
  }

  function centerBtn(factor) {
    if (!viewport) return
    active = false
    const r = viewport.getBoundingClientRect()
    zoomAt(factor, r.width / 2, r.height / 2)
  }
  const zoomIn = () => centerBtn(1.35)
  const zoomOut = () => centerBtn(1 / 1.35)

  function focusNode(id) {
    const p = pxById[id]
    if (!p || !viewport) return
    panX = viewport.clientWidth / 2 - p.x * zoom
    panY = viewport.clientHeight / 2 - p.y * zoom
  }

  function onWheel(e) {
    e.preventDefault()
    active = true
    if (wheelIdle) clearTimeout(wheelIdle)
    wheelIdle = setTimeout(() => (active = false), 220)
    const r = viewport.getBoundingClientRect()
    zoomAt(Math.exp(-e.deltaY * 0.0015), e.clientX - r.left, e.clientY - r.top)
  }
  function wheelzoom(node) {
    const h = (e) => onWheel(e)
    node.addEventListener('wheel', h, { passive: false })
    return { destroy() { node.removeEventListener('wheel', h) } }
  }

  function onPointerDown(e) {
    pointers.set(e.pointerId, { x: e.clientX, y: e.clientY })
    pointerMoved = false
    active = true
    if (pointers.size === 2) { const [a, b] = [...pointers.values()]; pinchPrev = Math.hypot(a.x - b.x, a.y - b.y) }
  }
  function onPointerMove(e) {
    if (!pointers.has(e.pointerId)) return
    const prev = pointers.get(e.pointerId)
    const cur = { x: e.clientX, y: e.clientY }
    pointers.set(e.pointerId, cur)
    const r = viewport.getBoundingClientRect()
    if (pointers.size >= 2) {
      const [a, b] = [...pointers.values()]
      const dist = Math.hypot(a.x - b.x, a.y - b.y)
      if (pinchPrev > 0) zoomAt(dist / pinchPrev, (a.x + b.x) / 2 - r.left, (a.y + b.y) / 2 - r.top)
      pinchPrev = dist
      pointerMoved = true
    } else {
      const dx = cur.x - prev.x, dy = cur.y - prev.y
      panX += dx; panY += dy
      if (Math.abs(dx) + Math.abs(dy) > 2) pointerMoved = true
    }
  }
  function onPointerUp(e) {
    pointers.delete(e.pointerId)
    if (pointers.size < 2) pinchPrev = 0
    if (pointers.size === 0) active = false
  }

  // Set the initial view once an area's layout is first ready; honour ?n= preselect.
  $effect(() => {
    const ready = viewport && areaLayoutPx.length && worldW && worldH
    if (ready && fittedFor !== area) {
      fittedFor = area
      initialView()
      const n = route.query.get('n')
      if (n && pxById[n]) { selId = n; focusNode(n) }
    }
  })

  onMount(() => {
    const onResize = () => { if (fittedFor === area) requestAnimationFrame(initialView) }
    window.addEventListener('resize', onResize)
    return () => window.removeEventListener('resize', onResize)
  })

  // ---- overview (level 1) ----
  let overviewAreas = $derived.by(() => {
    if (!data) return []
    const A = data.areas, n = A.length
    return A.map((a, i) => { const ang = -Math.PI / 2 + (i / n) * Math.PI * 2; return { area: a, x: 50 + Math.cos(ang) * 33, y: 50 + Math.sin(ang) * 33 } })
  })
  let areaCenter = $derived.by(() => { const m = {}; for (const o of overviewAreas) m[o.area.area] = { x: o.x, y: o.y }; return m })
  let overviewBridges = $derived.by(() => {
    if (!data) return []
    const seen = new Set(), out = []
    for (const e of data.edges) {
      if (!e.cross) continue
      const a = nodeById[e.from]?.area, b = nodeById[e.to]?.area
      if (!a || !b || a === b) continue
      const key = [a, b].sort().join('|'); if (seen.has(key)) continue
      seen.add(key); out.push({ a, b })
    }
    return out
  })

  let sel = $derived(selId ? nodeById[selId] : null)
  let selLinks = $derived.by(() => {
    if (!sel || !data) return []
    const out = [], seen = new Set()
    for (const e of data.edges) {
      let other = e.from === sel.id ? e.to : e.to === sel.id ? e.from : null
      if (!other || seen.has(other)) continue
      seen.add(other)
      const tn = nodeById[other]; if (tn) out.push(tn)
    }
    return out
  })

  function pick(n) { if (n.unlocked) selId = n.id }
  function followLink(tn) {
    if (tn.area === area) { if (tn.unlocked) { selId = tn.id; focusNode(tn.id) } }
    else go('maps/' + tn.area + (tn.unlocked ? '?n=' + encodeURIComponent(tn.id) : ''))
  }
</script>

<div class="page">
  <header class="page-head">
    <h1>{t('maps.title')}</h1>
    <p>{t('maps.sub')}</p>
  </header>

  {#if loading}
    <p class="muted">{t('common.loading')}</p>
  {:else if err || !data}
    <p class="empty muted">{t('common.error')}</p>
  {:else}
    <div class="bar">
      {#if area}
        <button class="back" onclick={() => go('maps')}><Icon name="back" size={15} />{t('maps.back')}</button>
        {#if areaStat}
          <span class="crumb" style="--col:{color(area)}"><span class="cdot"></span>{t('area.' + area)}</span>
          <span class="prog">{t('maps.ofarea', { n: areaStat.unlocked, m: areaStat.total })}</span>
        {/if}
      {:else}
        <span class="prog big">{t('maps.progress', { n: totalUnlocked, m: totalAll })}</span>
      {/if}
    </div>

    {#if !area}
      <!-- LEVEL 1: all areas, joined by bridges -->
      {#if !overviewAreas.length}
        <p class="empty muted">{t('maps.emptyall')}</p>
      {:else}
        <div class="canvas">
          <svg class="edges" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
            {#each overviewBridges as b}
              {@const pa = areaCenter[b.a]}
              {@const pb = areaCenter[b.b]}
              {#if pa && pb}
                <line x1={pa.x} y1={pa.y} x2={pb.x} y2={pb.y} class="bridge" vector-effect="non-scaling-stroke" />
              {/if}
            {/each}
          </svg>
          {#each overviewAreas as o}
            {@const a = o.area}
            {@const frac = a.total ? a.unlocked / a.total : 0}
            <button class="anode" style="left:{o.x}%; top:{o.y}%; --col:{color(a.area)}"
              onclick={() => go('maps/' + a.area)} title={t('area.' + a.area)}>
              <span class="ring" style="background: conic-gradient(var(--col) {frac * 100}%, rgba(255,255,255,0.12) 0)">
                <span class="disc">{a.unlocked}</span>
              </span>
              <span class="alabel">{t('area.' + a.area)}<small>{a.unlocked}/{a.total}</small></span>
            </button>
          {/each}
        </div>
        <p class="legend-note faint"><span class="bridge-chip"></span>{t('maps.legend.bridge')}</p>
      {/if}
    {:else}
      <!-- LEVEL 2: one area's constellation, pan + zoom -->
      {#if !areaLayoutPx.length}
        <p class="empty muted">{t('maps.empty')}</p>
      {:else}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="canvas vp" class:panning={active} bind:this={viewport} style="--col:{color(area)}"
          use:wheelzoom onpointerdown={onPointerDown} onpointermove={onPointerMove}
          onpointerup={onPointerUp} onpointercancel={onPointerUp} onpointerleave={onPointerUp}>
          <div class="stage" class:ready={fittedFor === area}
            style="width:{worldW}px; height:{worldH}px; transform: translate({panX}px, {panY}px) scale({zoom});">
            <svg class="edges" viewBox="0 0 {worldW} {worldH}" width={worldW} height={worldH} aria-hidden="true">
              {#each areaEdgeLines as ln}
                <line x1={ln.x1} y1={ln.y1} x2={ln.x2} y2={ln.y2} class="link" vector-effect="non-scaling-stroke" />
              {/each}
            </svg>
            {#each areaLayoutPx as L (L.node.id)}
              {@const n = L.node}
              <button class="cnode" class:locked={!n.unlocked} class:on={selId === n.id}
                style="left:{L.x}px; top:{L.y}px" disabled={!n.unlocked}
                onclick={() => { if (pointerMoved) return; pick(n) }} aria-label={tr(n.name)}>
                <span class="dot">{#if !n.unlocked}<Icon name="lock" size={10} />{/if}</span>
                <span class="clabel">{tr(n.name)}</span>
              </button>
            {/each}
          </div>
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div class="zoomctl" onpointerdown={(e) => e.stopPropagation()}>
            <button onclick={zoomIn} aria-label={t('maps.zoomin')}><Icon name="plus" size={17} /></button>
            <button onclick={zoomOut} aria-label={t('maps.zoomout')}><Icon name="minus" size={17} /></button>
            <button onclick={fit} aria-label={t('maps.fit')}><Icon name="expand" size={15} /></button>
          </div>
        </div>
        <p class="tap-note faint">{t('maps.panzoom')}</p>
      {/if}
    {/if}
  {/if}
</div>

{#if sel && sel.unlocked}
  <div class="sheet" style="--col:{color(sel.area)}" role="dialog" aria-label={tr(sel.name)}>
    <button class="x" onclick={() => (selId = null)} aria-label={t('common.close')}><Icon name="x" size={18} /></button>
    <span class="s-area"><span class="cdot"></span>{t('area.' + sel.area)}</span>
    <h2>{tr(sel.name)}</h2>
    <p class="s-desc">{tr(sel.desc)}</p>
    {#if selLinks.length}
      <div class="s-links">
        <span class="s-links-h">{t('maps.links')}</span>
        <div class="chips">
          {#each selLinks as tn}
            <button class="chip-link" class:locked={!tn.unlocked} class:cross={tn.area !== sel.area}
              style="--lc:{color(tn.area)}" onclick={() => followLink(tn)} disabled={!tn.unlocked && tn.area === sel.area}>
              {#if tn.area !== sel.area}<span class="cdot sm"></span>{/if}
              {#if !tn.unlocked}<Icon name="lock" size={11} />{/if}
              {tr(tn.name)}
            </button>
          {/each}
        </div>
      </div>
    {/if}
    <button class="btn review" onclick={() => go('flash/' + sel.deck)}><Icon name="bolt" size={15} />{t('maps.review')}</button>
  </div>
{/if}

<style>
  .bar { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; margin-bottom: 14px; min-height: 30px; }
  .bar .back { margin-bottom: 0; }
  .crumb { display: inline-flex; align-items: center; gap: 7px; font-weight: 650; }
  .cdot { width: 10px; height: 10px; border-radius: 50%; background: var(--col); flex: none; box-shadow: 0 0 0 3px color-mix(in srgb, var(--col) 24%, transparent); }
  .cdot.sm { width: 8px; height: 8px; box-shadow: none; background: var(--lc); }
  .prog { color: var(--ink-2); font-size: 0.9375rem; font-weight: 600; }
  .prog.big { font-size: 1rem; }

  /* dark "star map" canvas in both themes, so the area colours pop */
  .canvas {
    position: relative; width: 100%; aspect-ratio: 3 / 2; min-height: 380px; max-height: 72vh;
    background: radial-gradient(120% 120% at 50% 18%, #15171c 0%, #0c0d10 72%);
    border: 1px solid #23262c; border-radius: var(--r-l); overflow: hidden;
  }
  .edges { position: absolute; inset: 0; width: 100%; height: 100%; }
  .edges .bridge { stroke: #6f7681; stroke-width: 1.3; stroke-dasharray: 3 3; opacity: 0.55; }
  .edges .link { stroke: var(--col); stroke-width: 1.3; opacity: 0.3; }

  /* pan/zoom viewport */
  .vp { touch-action: none; cursor: grab; user-select: none; -webkit-user-select: none; }
  .vp.panning { cursor: grabbing; }
  .stage {
    position: absolute; top: 0; left: 0; transform-origin: 0 0;
    opacity: 0; transition: transform 0.18s ease, opacity 0.2s ease;
  }
  .stage.ready { opacity: 1; }
  /* promote to its own layer only while interacting; at rest the layer is
     dropped so text re-rasterises crisply at the current zoom (no blur). */
  .vp.panning .stage { transition: opacity 0.2s ease; will-change: transform; }

  /* zoom controls, fixed in the viewport corner (not transformed) */
  .zoomctl { position: absolute; right: 12px; bottom: 12px; z-index: 5; display: flex; flex-direction: column; gap: 6px; }
  .zoomctl button {
    width: 34px; height: 34px; display: grid; place-items: center; cursor: pointer;
    background: rgba(16, 18, 22, 0.82); color: #e7e9e6; border: 1px solid #2d313a; border-radius: 9px;
    backdrop-filter: blur(4px);
  }
  .zoomctl button:hover { background: rgba(28, 31, 37, 0.92); border-color: #3c414b; color: #fff; }

  /* level 1 area nodes */
  .anode {
    position: absolute; transform: translate(-50%, -50%); display: flex; flex-direction: column; align-items: center; gap: 7px;
    background: none; border: 0; cursor: pointer; padding: 4px; color: #eef0ee; width: 92px;
  }
  .ring { width: 58px; height: 58px; border-radius: 50%; padding: 3px; display: grid; place-items: center; transition: transform 0.14s ease; }
  .disc {
    width: 100%; height: 100%; border-radius: 50%; display: grid; place-items: center;
    background: radial-gradient(circle at 50% 38%, color-mix(in srgb, var(--col) 42%, #0c0d10), #0c0d10);
    color: #fff; font-weight: 750; font-size: 1.0625rem; border: 1.5px solid var(--col);
  }
  .anode:hover .ring { transform: scale(1.08); }
  .anode:hover { text-decoration: none; }
  .alabel { display: flex; flex-direction: column; align-items: center; line-height: 1.2; font-weight: 650; font-size: 0.8125rem; text-align: center; }
  .alabel small { color: #9aa0a8; font-weight: 600; font-size: 0.75rem; }

  .legend-note, .tap-note { margin: 12px 2px 0; font-size: 0.8125rem; display: flex; align-items: center; gap: 8px; }
  .bridge-chip { width: 20px; height: 0; border-top: 1.5px dashed #6f7681; display: inline-block; }

  /* level 2 concept nodes */
  .cnode {
    position: absolute; transform: translate(-50%, -50%); display: flex; flex-direction: column; align-items: center; gap: 5px;
    background: none; border: 0; padding: 3px; cursor: pointer; max-width: 150px; z-index: 1;
  }
  .cnode .dot {
    width: 16px; height: 16px; border-radius: 50%; display: grid; place-items: center;
    background: radial-gradient(circle at 50% 35%, color-mix(in srgb, var(--col) 60%, #0c0d10), var(--col));
    box-shadow: 0 0 10px color-mix(in srgb, var(--col) 55%, transparent); color: #0c0d10;
  }
  .clabel {
    font-size: 0.75rem; font-weight: 600; line-height: 1.15; text-align: center; color: #e7e9e6;
    background: rgba(10, 11, 13, 0.82); padding: 2px 6px; border-radius: 5px; max-width: 150px;
  }
  .cnode:hover { text-decoration: none; z-index: 3; }
  .cnode:hover .clabel { background: rgba(10, 11, 13, 0.9); }
  .cnode.on { z-index: 4; }
  .cnode.on .dot { box-shadow: 0 0 0 3px color-mix(in srgb, var(--col) 45%, transparent), 0 0 14px color-mix(in srgb, var(--col) 60%, transparent); }
  .cnode.on .clabel { background: var(--col); color: #0c0d10; font-weight: 700; }
  .cnode.locked { cursor: default; }
  .cnode.locked .dot { background: #23262c; box-shadow: none; border: 1px solid #3a3e45; color: #70757d; }
  .cnode.locked .clabel { color: #70757d; background: rgba(10, 11, 13, 0.7); }

  /* detail sheet */
  .sheet {
    position: fixed; left: 50%; transform: translateX(-50%); bottom: 16px; z-index: 120; width: min(540px, calc(100vw - 24px));
    background: var(--rail); border: 1px solid color-mix(in srgb, var(--col) 38%, var(--line-2)); border-radius: var(--r-l); padding: 18px 18px 16px;
    box-shadow: 0 16px 48px rgba(0, 0, 0, 0.4);
  }
  .sheet .x { position: absolute; top: 12px; right: 12px; width: 30px; height: 30px; border: 0; background: var(--raise); color: var(--ink-2); border-radius: 50%; cursor: pointer; display: grid; place-items: center; }
  .sheet .x:hover { color: var(--ink); }
  .s-area { display: inline-flex; align-items: center; gap: 7px; font-size: 0.8125rem; font-weight: 650; color: var(--ink-2); }
  .sheet h2 { font-size: 1.1875rem; font-weight: 700; letter-spacing: -0.01em; margin: 7px 0 7px; padding-right: 32px; }
  .s-desc { color: var(--ink-2); line-height: 1.5; margin: 0 0 14px; }
  .s-links { margin: 0 0 15px; }
  .s-links-h { font-size: 0.75rem; font-weight: 650; text-transform: uppercase; letter-spacing: 0.05em; color: var(--ink-3); }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 7px; }
  .chip-link {
    display: inline-flex; align-items: center; gap: 5px; font: 600 0.8125rem/1 var(--sans); cursor: pointer;
    background: var(--raise); color: var(--ink); border: 1px solid var(--line-2); border-radius: 99px; padding: 6px 11px;
  }
  .chip-link:hover { border-color: var(--ink-3); }
  .chip-link.cross { border-color: color-mix(in srgb, var(--lc) 55%, var(--line-2)); }
  .chip-link.locked { color: var(--ink-3); cursor: default; }
  .chip-link.locked:hover { border-color: var(--line-2); }
  .review { width: 100%; justify-content: center; display: inline-flex; align-items: center; gap: 7px; background: var(--col); color: #0c0d10; border-color: var(--col); font-weight: 650; }
  .review:hover { filter: brightness(1.08); background: var(--col); border-color: var(--col); }

  @media (max-width: 720px) {
    .canvas { aspect-ratio: auto; height: 68vh; min-height: 420px; }
    .sheet { bottom: calc(var(--tab-h) + env(safe-area-inset-bottom) + 10px); }
  }
  @media (prefers-reduced-motion: reduce) {
    .ring { transition: none; }
    .stage { transition: opacity 0.2s ease; }
  }
</style>
