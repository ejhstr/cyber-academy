// The academy as a transit network: a path is a line (numbered by curriculum order),
// its labs are the stations. Line colours live in app.css under [data-line].
import { app } from './app.svelte.js'
import { tr } from './i18n.svelte.js'

export function lineOf(pathId) {
  return app.paths.find((p) => p.id === pathId)
}

// data-line value: the path id while the line is open, 'soon' (neutral, dashed) otherwise
export function lineAttr(p) {
  return p && p.status === 'available' ? p.id : 'soon'
}

// station code shown on signs: f00-orientamento -> F00
export function stationCode(labId) {
  return String(labId || '').split('-')[0].toUpperCase()
}

// station name without the code when the title repeats it: "W01 · SQL injection" -> "SQL injection"
export function stationName(lab) {
  const title = tr(lab.title)
  const code = stationCode(lab.id)
  return code ? title.replace(new RegExp('^' + code + '\\s*[·:–-]\\s*', 'i'), '') : title
}

export function labDone(l) {
  return l.flags_all > 0 && l.flags_done >= l.flags_all
}
