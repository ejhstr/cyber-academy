package labs

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

// Deck is a "Flash" micro-learning unit (content/decks/*.yaml): a short sequence of
// full-screen slides consumed like a stories feed, optionally ending in a small
// multiple-choice test that awards a few ranking points (once each).
//
//	kind: learn      -> teaching slides + optional quiz (2 pts per correct answer)
//	kind: challenge  -> lab-like scenario, quiz only, no theory (3 pts per correct answer)
type Deck struct {
	ID      string         `yaml:"id" json:"id"`
	Kind    string         `yaml:"kind" json:"kind"` // learn | challenge
	Area    string         `yaml:"area" json:"area"`
	Level   string         `yaml:"level" json:"level"`
	Order   int            `yaml:"order" json:"order"`
	Minutes int            `yaml:"minutes" json:"minutes,omitempty"`
	Title   I18n           `yaml:"title" json:"title"`
	Summary I18n           `yaml:"summary" json:"summary"`
	Slides  []DeckSlide    `yaml:"slides" json:"slides"`
	Quiz    []DeckQuestion `yaml:"quiz" json:"quiz"`
	// Concepts are the nodes this deck lights up on the area concept map once the
	// deck is fully completed. json:"-": like the answer key, descriptions are never
	// sent with the deck itself — only the /api/maps endpoint reveals a node's desc,
	// and only when it is unlocked.
	Concepts []DeckConcept `yaml:"concepts" json:"-"`
}

// DeckSlide is one full-screen card. Type drives how the UI renders it:
//
//	concept   -> headline + short text
//	scenario  -> context for a challenge (headline + text, optional code)
//	code      -> a monospace block (a request, a payload, a command) with a caption
//	diagram   -> a structured schema (see DeckDiagram)
//	recall    -> active recall: a prompt, tap to reveal the answer
type DeckSlide struct {
	Type    string       `yaml:"type" json:"type"`
	Title   I18n         `yaml:"title" json:"title,omitempty"`
	Text    I18n         `yaml:"text" json:"text,omitempty"`
	Code    string       `yaml:"code" json:"code,omitempty"`
	Caption I18n         `yaml:"caption" json:"caption,omitempty"`
	Prompt  I18n         `yaml:"prompt" json:"prompt,omitempty"` // recall
	Answer  I18n         `yaml:"answer" json:"answer,omitempty"` // recall
	Diagram *DeckDiagram `yaml:"diagram" json:"diagram,omitempty"`
}

// DeckDiagram is a small, phone-friendly schema rendered in pure CSS, not an image.
//
//	style: flow     -> a vertical chain of labelled steps (input -> query -> db ...)
//	style: compare  -> two stacked panels side by side on desktop (safe vs injected)
type DeckDiagram struct {
	Style string        `yaml:"style" json:"style"`
	Steps []DiagramStep `yaml:"steps" json:"steps,omitempty"`
	Left  *DiagramPanel `yaml:"left" json:"left,omitempty"`
	Right *DiagramPanel `yaml:"right" json:"right,omitempty"`
}

type DiagramStep struct {
	Label I18n   `yaml:"label" json:"label"`
	Note  I18n   `yaml:"note" json:"note,omitempty"`
	Tone  string `yaml:"tone" json:"tone,omitempty"` // "" | ok | bad | warn
	Icon  string `yaml:"icon" json:"icon,omitempty"` // glyph name, e.g. server|database|browser
}

type DiagramPanel struct {
	Label I18n   `yaml:"label" json:"label"`
	Code  string `yaml:"code" json:"code,omitempty"`
	Text  I18n   `yaml:"text" json:"text,omitempty"`
	Tone  string `yaml:"tone" json:"tone,omitempty"` // "" | ok | bad | warn
	Icon  string `yaml:"icon" json:"icon,omitempty"` // glyph name
}

// DeckQuestion is one single-answer multiple-choice item. Correct and the
// explanations are json:"-": they never reach the browser on GET, only the
// answer endpoint reveals them, so the right option cannot be read from source.
type DeckQuestion struct {
	ID      string `yaml:"id" json:"id"`
	Kind    string `yaml:"kind" json:"kind,omitempty"` // command | approach | output | ports | identify
	Prompt  I18n   `yaml:"prompt" json:"prompt"`
	Output  string `yaml:"output" json:"output,omitempty"` // terminal block to interpret
	Options []I18n `yaml:"options" json:"options"`
	Correct int    `yaml:"correct" json:"-"`
	Why     I18n   `yaml:"why" json:"-"`
	WhyOpt  []I18n `yaml:"why_opt" json:"-"` // optional, per-option "why this is wrong/right"
}

// DeckConcept is one node of the area concept map. A concept belongs to its deck
// and lights up when the deck is fully completed (every quiz question answered
// correctly at least once). Links name other concept ids (same or another area)
// and are drawn as edges; a link whose target lives in a different area is a bridge.
type DeckConcept struct {
	ID    string   `yaml:"id" json:"id"` // globally unique, e.g. "web.sqli.union"
	Name  I18n     `yaml:"name" json:"name"`
	Desc  I18n     `yaml:"desc" json:"desc"` // short; shown on click, only when unlocked
	Links []string `yaml:"links" json:"links,omitempty"`
}

// conceptIDRe allows dotted slugs like "web.sqli.union": lowercase words joined by
// ., _ or -.
var conceptIDRe = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)

// PointsPer is how much one correct answer is worth: challenges ask for reasoning,
// so they pay a little more. Kept deliberately small (Flash is a light top-up).
// PointsPer is the score for one correct answer. It scales with difficulty so
// harder decks are worth more: base is 2 (learn) / 3 (challenge), plus a bump
// per level. Kept deliberately modest — Flash tops up ranks, labs carry weight.
func (d *Deck) PointsPer() int {
	base := 2
	if d.Kind == "challenge" {
		base = 3
	}
	switch d.Level {
	case "medio":
		base += 1
	case "difficile":
		base += 2
	case "esperto":
		base += 3
	}
	return base
}

// QuizMax is the most a deck's test can ever add to the ranking.
func (d *Deck) QuizMax() int { return len(d.Quiz) * d.PointsPer() }

var deckSlideTypes = map[string]bool{
	"concept": true, "scenario": true, "code": true, "diagram": true, "recall": true,
}

// LoadDecks reads content/decks/*.yaml, sorted by order then id.
func LoadDecks(dir string) ([]*Deck, error) {
	files, _ := filepath.Glob(filepath.Join(dir, "decks", "*.yaml"))
	var out []*Deck
	seen := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var d Deck
		if err := decode(b, &d); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if err := validateDeck(&d); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if seen[d.ID] {
			return nil, fmt.Errorf("%s: duplicate deck id %q", f, d.ID)
		}
		seen[d.ID] = true
		out = append(out, &d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})
	// Concept-map integrity across all decks: ids are globally unique (links resolve
	// by id, and a node belongs to exactly one deck) and every link points somewhere.
	conceptDeck := map[string]string{}
	for _, d := range out {
		for _, c := range d.Concepts {
			if prev, dup := conceptDeck[c.ID]; dup {
				return nil, fmt.Errorf("concept id %q is used by both %s and %s", c.ID, prev, d.ID)
			}
			conceptDeck[c.ID] = d.ID
		}
	}
	for _, d := range out {
		for _, c := range d.Concepts {
			for _, l := range c.Links {
				if l == c.ID {
					return nil, fmt.Errorf("deck %s: concept %s links to itself", d.ID, c.ID)
				}
				if _, ok := conceptDeck[l]; !ok {
					return nil, fmt.Errorf("deck %s: concept %s links to unknown concept %q", d.ID, c.ID, l)
				}
			}
		}
	}
	return out, nil
}

func validateDeck(d *Deck) error {
	if !idRe.MatchString(d.ID) {
		return fmt.Errorf("invalid id %q", d.ID)
	}
	if d.Kind == "" {
		d.Kind = "learn"
	}
	if d.Kind != "learn" && d.Kind != "challenge" {
		return fmt.Errorf("deck %s: kind must be learn or challenge, got %q", d.ID, d.Kind)
	}
	if d.Area == "" {
		return fmt.Errorf("deck %s: area is required", d.ID)
	}
	if d.Level != "" && LevelIndex(d.Level) < 0 {
		return fmt.Errorf("deck %s: invalid level %q", d.ID, d.Level)
	}
	if d.Title["it"] == "" || d.Title["en"] == "" {
		return fmt.Errorf("deck %s: title needs both it and en", d.ID)
	}
	// JSON: empty lists, never null
	if d.Slides == nil {
		d.Slides = []DeckSlide{}
	}
	if d.Quiz == nil {
		d.Quiz = []DeckQuestion{}
	}
	for i := range d.Slides {
		s := &d.Slides[i]
		if s.Type == "" {
			s.Type = "concept"
		}
		if !deckSlideTypes[s.Type] {
			return fmt.Errorf("deck %s: slide %d has unknown type %q", d.ID, i+1, s.Type)
		}
		if s.Diagram != nil && s.Diagram.Style != "flow" && s.Diagram.Style != "compare" {
			return fmt.Errorf("deck %s: slide %d diagram style must be flow or compare", d.ID, i+1)
		}
	}
	qids := map[string]bool{}
	for i := range d.Quiz {
		q := &d.Quiz[i]
		if q.ID == "" {
			return fmt.Errorf("deck %s: quiz question %d has no id", d.ID, i+1)
		}
		if qids[q.ID] {
			return fmt.Errorf("deck %s: duplicate question id %q", d.ID, q.ID)
		}
		qids[q.ID] = true
		if len(q.Options) < 2 {
			return fmt.Errorf("deck %s: question %s needs at least 2 options", d.ID, q.ID)
		}
		if q.Correct < 0 || q.Correct >= len(q.Options) {
			return fmt.Errorf("deck %s: question %s correct index %d out of range", d.ID, q.ID, q.Correct)
		}
		if q.Prompt["it"] == "" || q.Prompt["en"] == "" {
			return fmt.Errorf("deck %s: question %s prompt needs both it and en", d.ID, q.ID)
		}
	}
	if d.Concepts == nil {
		d.Concepts = []DeckConcept{}
	}
	cids := map[string]bool{}
	for i := range d.Concepts {
		c := &d.Concepts[i]
		if !conceptIDRe.MatchString(c.ID) {
			return fmt.Errorf("deck %s: concept %d has invalid id %q", d.ID, i+1, c.ID)
		}
		if cids[c.ID] {
			return fmt.Errorf("deck %s: duplicate concept id %q", d.ID, c.ID)
		}
		cids[c.ID] = true
		if c.Name["it"] == "" || c.Name["en"] == "" {
			return fmt.Errorf("deck %s: concept %s name needs both it and en", d.ID, c.ID)
		}
		if c.Desc["it"] == "" || c.Desc["en"] == "" {
			return fmt.Errorf("deck %s: concept %s desc needs both it and en", d.ID, c.ID)
		}
	}
	return nil
}
