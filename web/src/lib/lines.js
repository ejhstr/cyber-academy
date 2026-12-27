// The academy as a transit network: a path is a line (numbered by curriculum order),
// its labs are the stations. Line colours live in app.css under [data-line].
import { app } from './app.svelte.js'
import { i18n, t, tr } from './i18n.svelte.js'

export function lineOf(pathId) {
  return app.paths.find((p) => p.id === pathId)
}

// data-line value: the path id while the line is open, 'soon' (neutral, dashed) otherwise
export function lineAttr(p) {
  return p && p.status === 'available' ? p.id : 'soon'
}

// station code shown on signs: f00-orientamento -> F00. Some labs have it only in the title:
// blue-weblog is "BLUE07 · Access-log analysis". Takes a lab, or its id when that is all there is.
export function stationCode(lab) {
  const inTitle = lab?.title && tr(lab.title).match(/^([A-Z]+\d{2})\s*·/)
  return inTitle ? inTitle[1] : String(lab?.id ?? lab ?? '').split('-')[0].toUpperCase()
}

// station name without what the code already says: "W01 · SQL injection" -> "SQL injection",
// "AD · Password spraying" (AD02) -> "Password spraying"
export function stationName(lab) {
  const code = stationCode(lab)
  return tr(lab.title).replace(new RegExp(`^(${code}|${code.replace(/\d+$/, '')})\\s*·\\s*`, 'i'), '')
}

// "Facile → Difficile" (paths.yaml has it in Italian only) with the level names of the current language
const LEVELS = ['base', 'facile', 'medio', 'difficile', 'esperto']
export function levelRange(p) {
  const s = p?.levels || ''
  if (s.includes(' / ')) return s.split(' / ')[i18n.lang === 'it' ? 0 : 1]
  return s.replace(/\p{L}+/gu, (w) => (LEVELS.includes(w.toLowerCase()) ? t('level.' + w.toLowerCase()) : w))
}

export function labDone(l) {
  return l.flags_all > 0 && l.flags_done >= l.flags_all
}
