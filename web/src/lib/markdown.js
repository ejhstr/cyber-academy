// Lessons, guides and hints are Markdown. HTML in them is shown as written, never interpreted, and
// only https links can be clicked: an http address in a lesson is a lab machine, which this browser
// cannot reach, or the made-up site of an attacker, which somebody could register for real.
import { Marked } from 'marked'

const text = (s) => String(s).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`)

const md = new Marked({
  renderer: {
    html: (token) => text(token.text),
    image: (token) => text(token.text),
    link({ href, tokens }) {
      const label = this.parser.parseInline(tokens)
      return /^https:\/\//i.test(href) ? `<a href="${text(href)}" target="_blank" rel="noopener noreferrer">${label}</a>` : label
    },
  },
})

export const markdown = (s) => md.parse(s || '')
export const markdownInline = (s) => md.parseInline(s || '')
