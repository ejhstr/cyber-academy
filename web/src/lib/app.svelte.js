// Global app state: platform status (polled) and user settings.
import { api } from './api.js'
import { setLang } from './i18n.svelte.js'

export const app = $state({ status: null, settings: { lang: '', hardcore: false }, offline: false, paths: [] })

let timer
export async function refreshStatus() {
  try {
    app.status = await api.get('/api/status')
    app.offline = false
  } catch {
    app.offline = true
  }
}

export function startPolling() {
  refreshStatus()
  clearInterval(timer)
  // poll faster while an operation (build/start) is running
  const tick = async () => {
    await refreshStatus()
    const busy = app.status?.op && !app.status.op.done
    timer = setTimeout(tick, busy ? 1500 : 8000)
  }
  timer = setTimeout(tick, 1500)
}

// path list (lines): titles, order and status, used by the shell and every line sign
export async function loadPaths() {
  try {
    app.paths = await api.get('/api/paths')
  } catch {}
}

export async function loadSettings() {
  try {
    app.settings = await api.get('/api/settings')
    if (app.settings.lang) setLang(app.settings.lang) // empty until the user picks one
  } catch {}
}

export async function saveSettings(patch) {
  app.settings = await api.put('/api/settings', patch)
  if (patch.lang) setLang(patch.lang)
}
