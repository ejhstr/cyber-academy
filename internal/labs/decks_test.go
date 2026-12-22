package labs

import (
	"fmt"
	"testing"
	"unicode/utf8"
)

// Flash decks are meant to also run on small monochrome displays (the planned
// Even Realities G2 port): an answer option must fit a 64-character list row,
// and text may only use glyphs the glasses font is known to have, because a
// missing glyph is dropped there without any placeholder.
func TestDecksPortable(t *testing.T) {
	decks, err := LoadDecks("../../content")
	if err != nil {
		t.Fatal(err)
	}
	if len(decks) == 0 {
		t.Fatal("no decks loaded")
	}
	for _, d := range decks {
		plain := func(where, s string) {
			for _, r := range s {
				if !portableRune(r) {
					t.Errorf("deck %s, %s: %q (U+%04X) may not render on the glasses", d.ID, where, r, r)
				}
			}
		}
		text := func(where string, m I18n) {
			for lang, s := range m {
				plain(where+"/"+lang, s)
			}
		}
		text("title", d.Title)
		text("summary", d.Summary)
		for i, s := range d.Slides {
			w := fmt.Sprintf("slide %d", i+1)
			text(w+" title", s.Title)
			text(w+" text", s.Text)
			text(w+" caption", s.Caption)
			text(w+" prompt", s.Prompt)
			text(w+" answer", s.Answer)
			plain(w+" code", s.Code)
			if s.Diagram == nil {
				continue
			}
			for _, st := range s.Diagram.Steps {
				text(w+" step", st.Label)
				text(w+" step note", st.Note)
			}
			for _, p := range []*DiagramPanel{s.Diagram.Left, s.Diagram.Right} {
				if p != nil {
					text(w+" panel", p.Label)
					text(w+" panel text", p.Text)
					plain(w+" panel code", p.Code)
				}
			}
		}
		for _, q := range d.Quiz {
			w := "question " + q.ID
			text(w+" prompt", q.Prompt)
			plain(w+" output", q.Output)
			text(w+" why", q.Why)
			for _, o := range q.WhyOpt {
				text(w+" why_opt", o)
			}
			for k, o := range q.Options {
				text(fmt.Sprintf("%s option %d", w, k+1), o)
				for lang, s := range o {
					if n := utf8.RuneCountInString(s); n > 64 {
						t.Errorf("deck %s, %s option %d/%s: %d characters, max 64", d.ID, w, k+1, lang, n)
					}
				}
			}
		}
	}
}

// portableRune reports whether the G2 firmware font is known to draw r:
// printable ASCII, Latin-1 letters (Italian accents included), arrows,
// box drawing and a few geometric shapes.
func portableRune(r rune) bool {
	switch {
	case r == '\n', r >= 0x20 && r <= 0x7E:
		return true
	case r >= 0xA1 && r <= 0xFF:
		return r != 0xA8 && r != 0xAF && r != 0xB4 && r != 0xB5 && r != 0xB8
	case r >= 0x2190 && r <= 0x2199, r == 0x21D2, r == 0x21D4:
		return true
	case r >= 0x2500 && r <= 0x2573, r >= 0x2581 && r <= 0x258F:
		return true
	}
	switch r {
	case 0x25A0, 0x25A1, 0x25B2, 0x25B6, 0x25BC, 0x25C0, 0x25CB, 0x25CF, 0x2605, 0x2606:
		return true
	}
	return false
}
