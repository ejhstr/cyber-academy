// a broken escape in a link ("#/%") must not leave a blank page
function decode(s) {
  try { return decodeURIComponent(s) } catch { return s }
}

// Hash router: #/news/CVE-2026-1234 -> { parts: ['news', 'CVE-2026-1234'], query }
function parse() {
  const raw = location.hash.replace(/^#\/?/, '')
  const [path, qs] = raw.split('?')
  return { parts: path.split('/').filter(Boolean).map(decode), query: new URLSearchParams(qs || '') }
}

export const route = $state(parse())

window.addEventListener('hashchange', () => {
  const r = parse()
  route.parts = r.parts
  route.query = r.query
  window.scrollTo(0, 0)
})

export function go(path) {
  location.hash = '#/' + path.replace(/^\//, '')
}
