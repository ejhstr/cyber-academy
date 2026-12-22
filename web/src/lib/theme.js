// Theme choice per device: 'auto' follows the OS, 'dark' / 'light' force it.
const KEY = 'theme'
const BAR = { dark: '#0f1013', light: '#eae9e4' }

export function getTheme() {
  try {
    const v = localStorage.getItem(KEY)
    if (v === 'dark' || v === 'light') return v
  } catch {}
  return 'auto'
}

export function applyTheme(mode) {
  const root = document.documentElement
  if (mode === 'dark' || mode === 'light') root.dataset.theme = mode
  else delete root.dataset.theme
  for (const m of document.querySelectorAll('meta[name="theme-color"]')) {
    const own = (m.getAttribute('media') || '').includes('light') ? BAR.light : BAR.dark
    m.setAttribute('content', BAR[mode] || own)
  }
}

export function setTheme(mode) {
  try {
    if (mode === 'auto') localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, mode)
  } catch {}
  applyTheme(mode)
}
