// Package placement runs the adaptive entry test.
//
// Each area has three tiers (1 base, 2 intermediate, 3 advanced) of multiple-choice questions.
// The test asks QuestionsPerTier questions of tier 1 in an area; with at least PassPerTier
// correct it moves on to the next tier, otherwise the area stops there. The area level is the
// highest tier passed (0-3). Answers are never revealed during the test.
package placement

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"

	"academy/internal/store"
)

const (
	QuestionsPerTier = 3
	PassPerTier      = 2
	MaxTier          = 3
)

type I18n map[string]string

type Question struct {
	ID      string `yaml:"id" json:"id"`
	Area    string `yaml:"area" json:"area"`
	Tier    int    `yaml:"tier" json:"tier"`
	Q       I18n   `yaml:"q" json:"q"`
	Options []I18n `yaml:"options" json:"options"`
	Answer  int    `yaml:"answer" json:"-"`
}

type Bank struct {
	Areas     []string   `yaml:"areas"`
	Questions []Question `yaml:"questions"`
	// Practical maps an area to the flag id in the practical lab that confirms it.
	PracticalLab string            `yaml:"practical_lab"`
	Practical    map[string]string `yaml:"practical"`
}

type Engine struct {
	st   *store.Store
	bank Bank
	byID map[string]Question
}

func Load(st *store.Store, contentDir string) (*Engine, error) {
	e := &Engine{st: st, byID: map[string]Question{}}
	b, err := os.ReadFile(filepath.Join(contentDir, "placement.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return e, nil
	}
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(b, &e.bank); err != nil {
		return nil, fmt.Errorf("placement.yaml: %w", err)
	}
	for _, q := range e.bank.Questions {
		if q.Answer < 0 || q.Answer >= len(q.Options) {
			return nil, fmt.Errorf("placement %s: answer out of range", q.ID)
		}
		if _, dup := e.byID[q.ID]; dup {
			return nil, fmt.Errorf("placement: duplicate id %s", q.ID)
		}
		e.byID[q.ID] = q
	}
	return e, nil
}

func (e *Engine) session() string { return e.st.Setting("placement_session", "") }

// Start begins a new session (previous answers are kept in the DB but no longer used).
func (e *Engine) Start() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	_ = e.st.SetSetting("placement_session", id)
	_ = e.st.SetSetting("placement_done", "0")
	return id
}

type areaState struct {
	Area     string `json:"area"`
	Level    int    `json:"level"` // highest tier passed
	Tier     int    `json:"tier"`  // tier currently being asked
	Done     bool   `json:"done"`
	Answered int    `json:"answered"`
}

func (e *Engine) answers() map[string]bool {
	out := map[string]bool{}
	rows, err := e.st.DB.Query(`SELECT qid, correct FROM placement_answers WHERE session=?`, e.session())
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var q string
		var c int
		if rows.Scan(&q, &c) == nil {
			out[q] = c == 1
		}
	}
	return out
}

// states replays the answers to compute each area's progress.
func (e *Engine) states() []areaState {
	ans := e.answers()
	var out []areaState
	for _, area := range e.bank.Areas {
		st := areaState{Area: area, Tier: 1}
		for st.Tier <= MaxTier {
			qs := e.tierQuestions(area, st.Tier)
			if len(qs) == 0 {
				st.Done = true
				break
			}
			asked, correct := 0, 0
			for _, q := range qs {
				if c, ok := ans[q.ID]; ok {
					asked++
					st.Answered++
					if c {
						correct++
					}
				}
			}
			need := min(QuestionsPerTier, len(qs))
			if asked < need {
				break // still asking this tier
			}
			if correct >= min(PassPerTier, need) {
				st.Level = st.Tier
				st.Tier++
				continue
			}
			st.Done = true
			break
		}
		if st.Tier > MaxTier {
			st.Done = true
		}
		out = append(out, st)
	}
	return out
}

func (e *Engine) tierQuestions(area string, tier int) []Question {
	var qs []Question
	for _, q := range e.bank.Questions {
		if q.Area == area && q.Tier == tier {
			qs = append(qs, q)
		}
	}
	sort.Slice(qs, func(i, j int) bool { return qs[i].ID < qs[j].ID })
	if len(qs) > QuestionsPerTier {
		qs = qs[:QuestionsPerTier]
	}
	return qs
}

type Progress struct {
	Session  string      `json:"session"`
	Status   string      `json:"status"` // none | in_progress | done
	Areas    []areaState `json:"areas"`
	Answered int         `json:"answered"`
	MaxLeft  int         `json:"max_left"` // upper bound of remaining questions
	Next     *Question   `json:"next,omitempty"`
}

func (e *Engine) Progress() Progress {
	p := Progress{Session: e.session(), Status: "none"}
	if len(e.bank.Questions) == 0 {
		return p
	}
	if p.Session == "" {
		p.Areas = []areaState{}
		return p
	}
	ans := e.answers()
	p.Areas = e.states()
	for _, a := range p.Areas {
		p.Answered += a.Answered
		if a.Done {
			continue
		}
		p.MaxLeft += (MaxTier - a.Tier + 1) * QuestionsPerTier
		if p.Next == nil {
			for _, q := range e.tierQuestions(a.Area, a.Tier) {
				if _, ok := ans[q.ID]; !ok {
					qq := q
					p.Next = &qq
					break
				}
			}
		}
	}
	if p.Next == nil {
		p.Status = "done"
		if e.st.Setting("placement_done", "0") != "1" {
			_ = e.st.SetSetting("placement_done", "1")
			e.st.Log("placement_done", "", "")
		}
	} else {
		p.Status = "in_progress"
	}
	return p
}

var ErrNoSession = errors.New("no placement session")

func (e *Engine) Answer(qid string, choice int) (Progress, error) {
	s := e.session()
	if s == "" {
		return Progress{}, ErrNoSession
	}
	q, ok := e.byID[qid]
	if !ok {
		return Progress{}, fmt.Errorf("unknown question")
	}
	_, err := e.st.DB.Exec(`INSERT OR IGNORE INTO placement_answers(session,qid,area,tier,correct,at) VALUES(?,?,?,?,?,?)`,
		s, qid, q.Area, q.Tier, b2i(choice == q.Answer), store.Now())
	if err != nil {
		return Progress{}, err
	}
	return e.Progress(), nil
}

// Levels returns the result per area (only meaningful once the test is done).
func (e *Engine) Levels() map[string]int {
	out := map[string]int{}
	if e.session() == "" || e.st.Setting("placement_done", "0") != "1" {
		return out
	}
	for _, a := range e.states() {
		out[a.Area] = a.Level
	}
	return out
}

func (e *Engine) PracticalLab() string         { return e.bank.PracticalLab }
func (e *Engine) Practical() map[string]string { return e.bank.Practical }
func (e *Engine) Count() int                   { return len(e.bank.Questions) }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
