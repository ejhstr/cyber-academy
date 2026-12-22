package labs

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Exam is one certification-prep track: content/exams/<id>/exam.yaml describes the
// exam (domains and their official weights, simulation format), and every other
// *.yaml file in the same folder holds questions.
//
// The questions are ORIGINAL, written for the academy and mapped to the vendor's
// public objectives. Real exam items are covered by the vendors' NDAs and are never
// reproduced. Test content (prompts, options, explanations, domain names) is English
// only, like the real exams; only the exam summary shown on the section home page is
// bilingual.
//
// Two kinds exist:
//
//	theory    -> multiple-choice questions (single / multi), like Security+.
//	practical -> typed answers about a live lab (type text), like eJPT: every
//	             question names the academy lab it is solved in, and asks about a
//	             fixed fact of that lab (a port, a user, a path), never a random flag.
type Exam struct {
	ID       string       `yaml:"id" json:"id"`
	Code     string       `yaml:"code" json:"code"`     // e.g. SY0-801
	Name     string       `yaml:"name" json:"name"`     // e.g. CompTIA Security+
	Vendor   string       `yaml:"vendor" json:"vendor"` // e.g. CompTIA
	Kind     string       `yaml:"kind" json:"kind"`     // theory | practical
	Order    int          `yaml:"order" json:"order"`
	Summary  I18n         `yaml:"summary" json:"summary"`
	Note     I18n         `yaml:"note" json:"note,omitempty"` // e.g. how the simulation differs from the real exam
	Links    []ExamLink   `yaml:"links" json:"links"`
	Sim      ExamSim      `yaml:"simulation" json:"simulation"`
	Practice int          `yaml:"practice_size" json:"practice_size"`
	Domains  []ExamDomain `yaml:"domains" json:"domains"`

	Questions []ExamQuestion `yaml:"-" json:"-"`
	byID      map[string]*ExamQuestion
}

// ExamLink points to an official resource (objectives PDF, sample questions): we link,
// we never copy.
type ExamLink struct {
	Label I18n   `yaml:"label" json:"label"`
	URL   string `yaml:"url" json:"url"`
}

// ExamSim is the format of a full simulation, mirroring the real exam.
type ExamSim struct {
	Questions      int  `yaml:"questions" json:"questions"`
	Minutes        int  `yaml:"minutes" json:"minutes"`
	ReadyPct       int  `yaml:"ready_pct" json:"ready_pct"`               // overall % that counts as "ready"
	ReadyDomainPct int  `yaml:"ready_domain_pct" json:"ready_domain_pct"` // ...with no domain below this
	ScoreNote      I18n `yaml:"score_note" json:"score_note,omitempty"`   // how this differs from the official score
	Pausable       bool `yaml:"pausable" json:"pausable"`                 // the clock can be paused (long practical exams)
	PerLab         int  `yaml:"per_lab" json:"per_lab,omitempty"`         // practical: questions drawn from each lab
}

// ExamDomain is one official domain. Weight is its share of the exam in percent
// (fractions allowed: some vendors publish 17.3%).
type ExamDomain struct {
	ID     string  `yaml:"id" json:"id"`     // e.g. "1.0"
	Name   string  `yaml:"name" json:"name"` // official domain name (English)
	Weight float64 `yaml:"weight" json:"weight"`
}

// ExamQuestion is one item. Correct, Answers, Show, Why and WhyOpt never leave the
// server before the answer is committed (practice) or the attempt is finished
// (simulation).
type ExamQuestion struct {
	ID        string   `yaml:"id"`
	Domain    string   `yaml:"domain"`    // ExamDomain.ID
	Objective string   `yaml:"objective"` // e.g. "2.4", shown after answering as "SY0-801 2.4" (optional for practical)
	Type      string   `yaml:"type"`      // single | multi | text
	Prompt    string   `yaml:"prompt"`
	Output    string   `yaml:"output"` // optional log / config / command output to read
	Options   []string `yaml:"options"`
	Correct   IntList  `yaml:"correct"` // original option indices
	Why       string   `yaml:"why"`
	WhyOpt    []string `yaml:"why_opt"` // optional, one per option
	Refs      []string `yaml:"refs"`    // deck:<id> | lab:<id> | guide:<id> | concept:<id>

	// practical (type text) only
	Lab         string   `yaml:"lab"`         // academy lab the question is solved in
	Answers     []string `yaml:"answers"`     // accepted answers, case-insensitive; "re:" prefix = regex
	Show        string   `yaml:"show"`        // the expected answer as shown after grading (must be accepted)
	Placeholder string   `yaml:"placeholder"` // input hint, e.g. "port number"
}

// IntList accepts both `correct: 2` and `correct: [0, 3]`.
type IntList []int

func (l *IntList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var v int
		if err := n.Decode(&v); err != nil {
			return err
		}
		*l = IntList{v}
		return nil
	}
	var v []int
	if err := n.Decode(&v); err != nil {
		return err
	}
	*l = v
	return nil
}

// Question returns one question by id.
func (e *Exam) Question(id string) (*ExamQuestion, bool) {
	q, ok := e.byID[id]
	return q, ok
}

// DomainByID returns a domain by id.
func (e *Exam) DomainByID(id string) (ExamDomain, bool) {
	for _, d := range e.Domains {
		if d.ID == id {
			return d, true
		}
	}
	return ExamDomain{}, false
}

var (
	domainIDRe    = regexp.MustCompile(`^[0-9]+\.0$`)
	objectiveIDRe = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)
	// with shuffled options a choice can't refer to the other ones
	positionalOptRe = regexp.MustCompile(`(?i)\b(all|none|both) of the above\b|\b(answers?|options?|choices?)\s+[a-d]\b|^[a-d] and [a-d]$`)
)

// LoadExams reads content/exams/*/exam.yaml and the question files next to each.
func LoadExams(dir string) ([]*Exam, error) {
	metas, _ := filepath.Glob(filepath.Join(dir, "exams", "*", "exam.yaml"))
	var out []*Exam
	seen := map[string]bool{}
	for _, f := range metas {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var e Exam
		if err := decode(b, &e); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		folder := filepath.Dir(f)
		if e.ID != filepath.Base(folder) {
			return nil, fmt.Errorf("%s: id %q must match its folder name", f, e.ID)
		}
		if seen[e.ID] {
			return nil, fmt.Errorf("%s: duplicate exam id %q", f, e.ID)
		}
		seen[e.ID] = true
		files, _ := filepath.Glob(filepath.Join(folder, "*.yaml"))
		sort.Strings(files)
		for _, qf := range files {
			if filepath.Base(qf) == "exam.yaml" {
				continue
			}
			qb, err := os.ReadFile(qf)
			if err != nil {
				return nil, err
			}
			var doc struct {
				Questions []ExamQuestion `yaml:"questions"`
			}
			if err := decode(qb, &doc); err != nil {
				return nil, fmt.Errorf("%s: %w", qf, err)
			}
			e.Questions = append(e.Questions, doc.Questions...)
		}
		if err := validateExam(&e); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		out = append(out, &e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func validateExam(e *Exam) error {
	if !idRe.MatchString(e.ID) {
		return fmt.Errorf("invalid exam id %q", e.ID)
	}
	if e.Kind == "" {
		e.Kind = "theory"
	}
	if e.Kind != "theory" && e.Kind != "practical" {
		return fmt.Errorf("exam %s: kind must be theory or practical, got %q", e.ID, e.Kind)
	}
	if e.Kind == "practical" && e.Sim.PerLab <= 0 {
		e.Sim.PerLab = 5
	}
	if e.Code == "" || e.Name == "" || e.Vendor == "" {
		return fmt.Errorf("exam %s: code, name and vendor are required", e.ID)
	}
	if e.Summary["it"] == "" || e.Summary["en"] == "" {
		return fmt.Errorf("exam %s: summary needs both it and en", e.ID)
	}
	if e.Sim.Questions <= 0 || e.Sim.Minutes <= 0 {
		return fmt.Errorf("exam %s: simulation needs questions and minutes", e.ID)
	}
	if e.Sim.ReadyPct <= 0 || e.Sim.ReadyPct > 100 || e.Sim.ReadyDomainPct < 0 || e.Sim.ReadyDomainPct > 100 {
		return fmt.Errorf("exam %s: ready_pct / ready_domain_pct out of range", e.ID)
	}
	if e.Practice <= 0 {
		e.Practice = 10
	}
	if e.Links == nil {
		e.Links = []ExamLink{}
	}
	for _, l := range e.Links {
		if !strings.HasPrefix(l.URL, "https://") {
			return fmt.Errorf("exam %s: link %q must be https", e.ID, l.URL)
		}
	}
	if len(e.Domains) == 0 {
		return fmt.Errorf("exam %s: no domains", e.ID)
	}
	sum := 0.0
	dom := map[string]bool{}
	for _, d := range e.Domains {
		if !domainIDRe.MatchString(d.ID) {
			return fmt.Errorf("exam %s: domain id %q must look like 1.0", e.ID, d.ID)
		}
		if dom[d.ID] {
			return fmt.Errorf("exam %s: duplicate domain %q", e.ID, d.ID)
		}
		dom[d.ID] = true
		if d.Name == "" || d.Weight <= 0 {
			return fmt.Errorf("exam %s: domain %s needs a name and a positive weight", e.ID, d.ID)
		}
		sum += d.Weight
	}
	if math.Abs(sum-100) > 0.5 {
		return fmt.Errorf("exam %s: domain weights add up to %.1f, want 100", e.ID, sum)
	}
	e.byID = map[string]*ExamQuestion{}
	for i := range e.Questions {
		q := &e.Questions[i]
		if !idRe.MatchString(q.ID) {
			return fmt.Errorf("exam %s: invalid question id %q", e.ID, q.ID)
		}
		if _, dup := e.byID[q.ID]; dup {
			return fmt.Errorf("exam %s: duplicate question id %q", e.ID, q.ID)
		}
		e.byID[q.ID] = q
		if err := validateExamQuestion(e, q); err != nil {
			return fmt.Errorf("exam %s, question %s: %w", e.ID, q.ID, err)
		}
	}
	if e.Kind == "practical" {
		// a simulation takes per_lab questions from each lab it uses
		perLab := map[string]int{}
		for _, q := range e.Questions {
			perLab[q.Lab]++
		}
		for lab, n := range perLab {
			if n < e.Sim.PerLab {
				return fmt.Errorf("exam %s: lab %s has %d questions, needs at least %d (per_lab)", e.ID, lab, n, e.Sim.PerLab)
			}
		}
	}
	return nil
}

func validateExamQuestion(e *Exam, q *ExamQuestion) error {
	if !e.hasDomain(q.Domain) {
		return fmt.Errorf("unknown domain %q", q.Domain)
	}
	if (q.Objective != "" || e.Kind == "theory") &&
		(!objectiveIDRe.MatchString(q.Objective) || strings.Split(q.Objective, ".")[0] != strings.Split(q.Domain, ".")[0]) {
		return fmt.Errorf("objective %q must be N.x inside domain %s", q.Objective, q.Domain)
	}
	if q.Type == "" {
		q.Type = "single"
		if e.Kind == "practical" {
			q.Type = "text"
		}
	}
	if strings.TrimSpace(q.Prompt) == "" || strings.TrimSpace(q.Why) == "" {
		return fmt.Errorf("prompt and why are required")
	}
	if (e.Kind == "practical") != (q.Type == "text") {
		return fmt.Errorf("type %q does not fit a %s exam", q.Type, e.Kind)
	}
	if q.Type == "text" {
		return validateTextQuestion(q)
	}
	switch q.Type {
	case "single":
		if len(q.Options) != 4 {
			return fmt.Errorf("a single-answer question has exactly 4 options, got %d", len(q.Options))
		}
		if len(q.Correct) != 1 {
			return fmt.Errorf("a single-answer question has exactly 1 correct option")
		}
	case "multi":
		if len(q.Options) < 4 || len(q.Options) > 6 {
			return fmt.Errorf("a multiple-response question has 4 to 6 options, got %d", len(q.Options))
		}
		if len(q.Correct) < 2 || len(q.Correct) >= len(q.Options) {
			return fmt.Errorf("a multiple-response question needs 2..%d correct options", len(q.Options)-1)
		}
	default:
		return fmt.Errorf("type must be single or multi, got %q", q.Type)
	}
	used := map[int]bool{}
	for _, c := range q.Correct {
		if c < 0 || c >= len(q.Options) || used[c] {
			return fmt.Errorf("correct index %d out of range or repeated", c)
		}
		used[c] = true
	}
	opts := map[string]bool{}
	for i, o := range q.Options {
		o = strings.TrimSpace(o)
		if o == "" {
			return fmt.Errorf("option %d is empty", i+1)
		}
		if opts[strings.ToLower(o)] {
			return fmt.Errorf("option %d repeats another option", i+1)
		}
		opts[strings.ToLower(o)] = true
		if positionalOptRe.MatchString(o) {
			return fmt.Errorf("option %d refers to other options (%q): options are shuffled", i+1, o)
		}
	}
	if q.WhyOpt != nil && len(q.WhyOpt) != len(q.Options) {
		return fmt.Errorf("why_opt has %d entries for %d options", len(q.WhyOpt), len(q.Options))
	}
	return nil
}

// validateTextQuestion checks a practical question: a lab, accepted answers that
// compile, and a shown answer that the answers accept (so the key can't drift).
func validateTextQuestion(q *ExamQuestion) error {
	if q.Lab == "" {
		return fmt.Errorf("a practical question needs the lab it is solved in")
	}
	if len(q.Options) > 0 || len(q.Correct) > 0 || len(q.WhyOpt) > 0 {
		return fmt.Errorf("a practical question has no options")
	}
	if len(q.Answers) == 0 || strings.TrimSpace(q.Show) == "" {
		return fmt.Errorf("a practical question needs answers and show")
	}
	for _, a := range q.Answers {
		if strings.HasPrefix(a, "re:") {
			if _, err := regexp.Compile("(?i)^(?:" + a[3:] + ")$"); err != nil {
				return fmt.Errorf("answer %q: %w", a, err)
			}
		} else if strings.TrimSpace(a) == "" {
			return fmt.Errorf("empty answer")
		}
	}
	if !matchAnswer(q.Answers, q.Show) {
		return fmt.Errorf("show %q is not accepted by its own answers", q.Show)
	}
	return nil
}

func (e *Exam) hasDomain(id string) bool {
	_, ok := e.DomainByID(id)
	return ok
}

// validateExamRefs checks that every question reference points at real content.
func validateExamRefs(exams []*Exam, labs map[string]*Lab, decks []*Deck, guides []*Guide) error {
	deckIDs, conceptIDs, guideIDs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, d := range decks {
		deckIDs[d.ID] = true
		for _, c := range d.Concepts {
			conceptIDs[c.ID] = true
		}
	}
	for _, g := range guides {
		guideIDs[g.ID] = true
	}
	for _, e := range exams {
		for _, q := range e.Questions {
			if q.Lab != "" {
				l, ok := labs[q.Lab]
				if !ok {
					return fmt.Errorf("exam %s, question %s: unknown lab %q", e.ID, q.ID, q.Lab)
				}
				if l.Exam {
					return fmt.Errorf("exam %s, question %s: lab %s is an academy exam (its clock and points would interfere)", e.ID, q.ID, q.Lab)
				}
			}
			for _, r := range q.Refs {
				kind, id, _ := strings.Cut(r, ":")
				ok := false
				switch kind {
				case "deck":
					ok = deckIDs[id]
				case "lab":
					_, ok = labs[id]
				case "guide":
					ok = guideIDs[id]
				case "concept":
					ok = conceptIDs[id]
				}
				if !ok {
					return fmt.Errorf("exam %s, question %s: unknown reference %q", e.ID, q.ID, r)
				}
			}
		}
	}
	return nil
}
