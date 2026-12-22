package labs

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"academy/internal/store"
)

// The shipped certification banks load, and every reference points at real content.
func TestShippedExamsLoad(t *testing.T) {
	exams, err := LoadExams("../../content")
	if err != nil {
		t.Fatal(err)
	}
	if len(exams) == 0 {
		t.Fatal("no exams loaded")
	}
	_, labs, err := LoadContent("../../content")
	if err != nil {
		t.Fatal(err)
	}
	decks, err := LoadDecks("../../content")
	if err != nil {
		t.Fatal(err)
	}
	guides, err := LoadGuides("../../content")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateExamRefs(exams, labs, decks, guides); err != nil {
		t.Fatal(err)
	}
	for _, e := range exams {
		if len(e.Questions) == 0 {
			t.Errorf("exam %s has no questions", e.ID)
		}
	}
}

// Single-answer questions also run on the Even G2 glasses (576x288, monochrome):
// a question must fit a few screens, an option a 64-character row, an output line
// 45 characters, and only glyphs the glasses font draws are allowed anywhere.
func TestExamsPortable(t *testing.T) {
	exams, err := LoadExams("../../content")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range exams {
		for _, q := range e.Questions {
			w := e.ID + "/" + q.ID
			plain := func(where, s string) {
				for _, r := range s {
					if !portableRune(r) {
						t.Errorf("%s %s: %q (U+%04X) may not render on the glasses", w, where, r, r)
					}
				}
			}
			plain("prompt", q.Prompt)
			plain("output", q.Output)
			plain("why", q.Why)
			for i, o := range q.Options {
				plain(fmt.Sprintf("option %d", i+1), o)
			}
			for i, o := range q.WhyOpt {
				plain(fmt.Sprintf("why_opt %d", i+1), o)
			}
			if q.Type != "single" {
				continue
			}
			if n := utf8.RuneCountInString(q.Prompt); n > 300 {
				t.Errorf("%s prompt: %d characters, max 300 for a single-answer question", w, n)
			}
			for i, o := range q.Options {
				if n := utf8.RuneCountInString(o); n > 64 {
					t.Errorf("%s option %d: %d characters, max 64", w, i+1, n)
				}
			}
			for _, line := range strings.Split(q.Output, "\n") {
				if n := utf8.RuneCountInString(line); n > 45 {
					t.Errorf("%s output line %q: %d characters, max 45", w, line, n)
				}
			}
		}
	}
}

func TestQuotasAddUp(t *testing.T) {
	cc := []ExamDomain{{"1.0", "a", 24}, {"2.0", "b", 17.3}, {"3.0", "c", 20}, {"4.0", "d", 21.3}, {"5.0", "e", 17.3}}
	for _, n := range []int{1, 7, 90, 100} {
		sum := 0
		for _, v := range quotas(cc, n) {
			sum += v
		}
		if sum != n {
			t.Errorf("quotas(%d) add up to %d", n, sum)
		}
	}
	q := quotas([]ExamDomain{{"1.0", "a", 16}, {"2.0", "b", 24}, {"3.0", "c", 19}, {"4.0", "d", 27}, {"5.0", "e", 14}}, 90)
	want := map[string]int{"1.0": 14, "2.0": 22, "3.0": 17, "4.0": 24, "5.0": 13}
	for k, v := range want {
		if q[k] != v {
			t.Errorf("Security+ quota %s = %d, want %d", k, q[k], v)
		}
	}
}

func TestExamValidation(t *testing.T) {
	base := func() *Exam {
		return &Exam{ID: "xx", Code: "X-1", Name: "X", Vendor: "V", Summary: I18n{"it": "a", "en": "b"},
			Sim: ExamSim{Questions: 2, Minutes: 5, ReadyPct: 80}, Domains: []ExamDomain{{"1.0", "D", 100}}}
	}
	q := func() ExamQuestion {
		return ExamQuestion{ID: "q1", Domain: "1.0", Objective: "1.2", Prompt: "p", Why: "w",
			Options: []string{"a", "b", "c", "d"}, Correct: IntList{1}}
	}
	cases := map[string]func(*ExamQuestion){
		"all of the above": func(x *ExamQuestion) { x.Options[3] = "All of the above" },
		"five options":     func(x *ExamQuestion) { x.Options = append(x.Options, "e") },
		"objective":        func(x *ExamQuestion) { x.Objective = "2.1" },
		"two correct":      func(x *ExamQuestion) { x.Correct = IntList{0, 1} },
		"multi one":        func(x *ExamQuestion) { x.Type = "multi" },
		"duplicate option": func(x *ExamQuestion) { x.Options[1] = "A" },
		"why_opt length":   func(x *ExamQuestion) { x.WhyOpt = []string{"only one"} },
	}
	for name, mutate := range cases {
		e := base()
		qq := q()
		mutate(&qq)
		e.Questions = []ExamQuestion{qq}
		if err := validateExam(e); err == nil {
			t.Errorf("%s: invalid question accepted", name)
		}
	}
	e := base()
	e.Questions = []ExamQuestion{q()}
	if err := validateExam(e); err != nil {
		t.Errorf("valid question rejected: %v", err)
	}
}

// testExam: 2 domains (60/40), 6+4 questions, a 5-question simulation and
// 3-question practice sessions. q-N's correct answer is always option 0.
func testExam(t *testing.T) (*Manager, *Exam) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &Exam{ID: "demo", Code: "D-1", Name: "Demo", Vendor: "V", Summary: I18n{"it": "a", "en": "b"}, Practice: 3,
		Sim:     ExamSim{Questions: 5, Minutes: 30, ReadyPct: 80, ReadyDomainPct: 50},
		Domains: []ExamDomain{{"1.0", "One", 60}, {"2.0", "Two", 40}}}
	for i := 0; i < 10; i++ {
		d, obj := "1.0", "1.1"
		if i >= 6 {
			d, obj = "2.0", "2.1"
		}
		q := ExamQuestion{ID: fmt.Sprintf("q-%d", i), Domain: d, Objective: obj, Prompt: "p", Why: "w",
			Options: []string{"right", "w1", "w2", "w3"}, Correct: IntList{0}}
		if i == 9 {
			q.Type, q.Options, q.Correct = "multi", []string{"r1", "r2", "w1", "w2", "w3"}, IntList{0, 1}
		}
		e.Questions = append(e.Questions, q)
	}
	if err := validateExam(e); err != nil {
		t.Fatal(err)
	}
	return &Manager{st: st, exams: []*Exam{e}}, e
}

// displayOf returns the display positions of the given original options.
func displayOf(t *testing.T, m *Manager, aid, qid string, orig ...int) []int {
	t.Helper()
	a, err := m.loadAttempt(aid)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := m.Exam(a.Exam); ok {
		a.fit(e) // read the order the server would use after a question changed, as a client would
	}
	it, ok := a.item(qid)
	if !ok {
		t.Fatalf("%s not in attempt", qid)
	}
	var out []int
	for _, o := range orig {
		for d, p := range it.P {
			if p == o {
				out = append(out, d)
			}
		}
	}
	return out
}

// An update can change the options of a question while an attempt is open.
func TestExamQuestionChanged(t *testing.T) {
	m, e := testExam(t)
	v, err := m.StartExam(e.ID, "sim", "")
	if err != nil {
		t.Fatal(err)
	}
	id := v.Items[0].ID
	q, _ := e.Question(id)
	last := displayOf(t, m, v.ID, id, len(q.Options)-1)
	if q.Type == "multi" {
		last = displayOf(t, m, v.ID, id, len(q.Options)-1, 0)
	}
	if _, err := m.AnswerExam(v.ID, id, last); err != nil {
		t.Fatal(err)
	}
	q.Options = q.Options[:len(q.Options)-1]
	v, err = m.ExamAttempt(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if it := v.Items[0]; len(it.Options) != len(q.Options) || len(it.Chosen) != 0 {
		t.Fatalf("after the change: options %v, chosen %v", it.Options, it.Chosen)
	}
	if _, err := m.AnswerExam(v.ID, id, displayOf(t, m, v.ID, id, q.Correct...)); err != nil {
		t.Fatal(err)
	}
}

func TestExamSimulation(t *testing.T) {
	m, e := testExam(t)
	v, err := m.StartExam(e.ID, "sim", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Items) != 5 || v.Remaining <= 0 || v.Status != "active" {
		t.Fatalf("bad simulation: %d items, remaining %d, status %s", len(v.Items), v.Remaining, v.Status)
	}
	per := map[string]int{}
	for _, it := range v.Items {
		q, _ := e.Question(it.ID)
		per[q.Domain]++
		if it.Revealed || it.Correct != nil || it.Why != "" {
			t.Fatalf("%s: answer key visible before the end", it.ID)
		}
	}
	if per["1.0"] != 3 || per["2.0"] != 2 {
		t.Fatalf("domain split %v, want 3/2", per)
	}
	// answer everything right except the first item; change one answer back and forth
	for i, it := range v.Items {
		q, _ := e.Question(it.ID)
		orig := []int(q.Correct)
		if i == 0 {
			orig = []int{len(q.Options) - 1}
			if q.Type == "multi" {
				orig = []int{2, 3}
			}
		}
		if _, err := m.AnswerExam(v.ID, it.ID, displayOf(t, m, v.ID, it.ID, orig...)); err != nil {
			t.Fatal(err)
		}
	}
	last := v.Items[len(v.Items)-1]
	if _, err := m.AnswerExam(v.ID, last.ID, []int{}); err != nil { // clear...
		t.Fatal(err)
	}
	lq, _ := e.Question(last.ID)
	if _, err := m.AnswerExam(v.ID, last.ID, displayOf(t, m, v.ID, last.ID, lq.Correct...)); err != nil { // ...and answer again
		t.Fatal(err)
	}
	if err := m.FlagExam(v.ID, v.Items[1].ID, true); err != nil {
		t.Fatal(err)
	}
	done, err := m.FinishExam(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "done" || done.Result == nil || done.Result.Score != 4 || done.Result.Total != 5 || done.Result.Pct != 80 {
		t.Fatalf("bad result: %+v", done.Result)
	}
	if !done.Items[1].Flagged || !done.Items[0].Revealed || done.Items[0].Right || !done.Items[1].Right {
		t.Fatal("finished items must be revealed and keep their flags")
	}
	if _, err := m.AnswerExam(v.ID, last.ID, []int{0}); !errors.Is(err, ErrTimeOver) {
		t.Fatalf("answer after submit: %v", err)
	}
	o, err := m.ExamOverview(e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Sims) != 1 || o.Sims[0].Pct != 80 || o.ActiveSim != nil {
		t.Fatalf("history: %+v active %+v", o.Sims, o.ActiveSim)
	}
}

func TestExamSimulationClock(t *testing.T) {
	m, e := testExam(t)
	v, err := m.StartExam(e.ID, "sim", "")
	if err != nil {
		t.Fatal(err)
	}
	// a second start abandons the first, which never reaches the history
	v2, err := m.StartExam(e.ID, "sim", "")
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := m.loadAttempt(v.ID); a.Status != "abandoned" {
		t.Fatalf("first simulation is %s, want abandoned", a.Status)
	}
	// the clock keeps running server-side: once past the deadline the attempt is submitted
	if _, err := m.st.DB.Exec(`UPDATE exam_attempts SET deadline='2000-01-01T00:00:00Z' WHERE id=?`, v2.ID); err != nil {
		t.Fatal(err)
	}
	got, err := m.ExamAttempt(v2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "done" || got.Result == nil || got.Result.Score != 0 {
		t.Fatalf("expired simulation not auto-submitted: %s %+v", got.Status, got.Result)
	}
}

func TestExamPractice(t *testing.T) {
	m, e := testExam(t)
	v, err := m.StartExam(e.ID, "practice", "2.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Items) != 3 {
		t.Fatalf("practice has %d items, want 3", len(v.Items))
	}
	var wrongID string
	for i, it := range v.Items {
		q, _ := e.Question(it.ID)
		if q.Domain != "2.0" {
			t.Fatalf("%s is outside the chosen domain", it.ID)
		}
		if q.Type == "multi" {
			if _, err := m.AnswerExam(v.ID, it.ID, []int{0}); !errors.Is(err, ErrBadChoice) {
				t.Fatalf("multi with one choice: %v", err)
			}
		}
		orig := []int(q.Correct)
		if i == 0 {
			wrongID = it.ID
			orig = []int{len(q.Options) - 1}
			if q.Type == "multi" {
				orig = []int{2, 3}
			}
		}
		iv, err := m.AnswerExam(v.ID, it.ID, displayOf(t, m, v.ID, it.ID, orig...))
		if err != nil {
			t.Fatal(err)
		}
		if !iv.Revealed || iv.Right != (i != 0) || len(iv.Correct) != len(q.Correct) {
			t.Fatalf("practice feedback for %s: %+v", it.ID, iv)
		}
		// a practice answer is final
		again, _ := m.AnswerExam(v.ID, it.ID, displayOf(t, m, v.ID, it.ID, q.Correct...))
		if again.Right != iv.Right {
			t.Fatal("practice answer changed after it was graded")
		}
	}
	got, _ := m.ExamAttempt(v.ID)
	if got.Status != "done" || got.Result.Score != 2 {
		t.Fatalf("practice not closed after the last answer: %s %+v", got.Status, got.Result)
	}
	// the missed question comes back first in the next session
	for round := 0; round < 5; round++ {
		n, err := m.StartExam(e.ID, "practice", "2.0")
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, it := range n.Items {
			found = found || it.ID == wrongID
		}
		if !found {
			t.Fatalf("round %d: missed question %s did not come back", round, wrongID)
		}
	}
}

// testPractical builds a practical exam: 6 labs x 6 typed questions over 4 domains
// (25/25/35/15), simulations of 4 labs x 3 questions, pausable.
func testPractical(t *testing.T) (*Manager, *Exam) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &Exam{ID: "prac", Code: "P-1", Name: "Prac", Vendor: "V", Kind: "practical", Summary: I18n{"it": "a", "en": "b"},
		Practice: 3, Sim: ExamSim{Questions: 12, Minutes: 600, ReadyPct: 70, ReadyDomainPct: 50, Pausable: true, PerLab: 3},
		Domains: []ExamDomain{{"1.0", "Recon", 25}, {"2.0", "Audit", 25}, {"3.0", "Pentest", 35}, {"4.0", "Web", 15}}}
	doms := []string{"1.0", "2.0", "3.0", "3.0", "4.0", "1.0"}
	for l := 0; l < 6; l++ {
		for i := 0; i < 6; i++ {
			e.Questions = append(e.Questions, ExamQuestion{ID: fmt.Sprintf("l%d-q%d", l, i), Domain: doms[(l+i)%6],
				Lab: fmt.Sprintf("lab-%d", l), Prompt: "which port?", Why: "w",
				Answers: []string{fmt.Sprintf("re:%d|port %d", 8000+i, 8000+i)}, Show: fmt.Sprint(8000 + i)})
		}
	}
	if err := validateExam(e); err != nil {
		t.Fatal(err)
	}
	return &Manager{st: st, exams: []*Exam{e}}, e
}

func TestPracticalValidation(t *testing.T) {
	_, base := testPractical(t)
	bad := map[string]func(e *Exam){
		"show not accepted": func(e *Exam) { e.Questions[0].Show = "9999" },
		"bad regex":         func(e *Exam) { e.Questions[0].Answers = []string{"re:(8000"} },
		"no lab":            func(e *Exam) { e.Questions[0].Lab = "" },
		"options":           func(e *Exam) { e.Questions[0].Options = []string{"a", "b", "c", "d"} },
		"choice type":       func(e *Exam) { e.Questions[0].Type = "single" },
		"lab too small":     func(e *Exam) { e.Questions = e.Questions[:2] },
	}
	for name, mutate := range bad {
		e := *base
		e.Questions = append([]ExamQuestion(nil), base.Questions...)
		for i := range e.Questions {
			e.Questions[i].Answers = append([]string(nil), base.Questions[i].Answers...)
		}
		mutate(&e)
		if err := validateExam(&e); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestPracticalSimulation(t *testing.T) {
	m, e := testPractical(t)
	v, err := m.StartExam(e.ID, "sim", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Items) != 12 || len(v.Labs) != 4 || !v.Pausable {
		t.Fatalf("sim has %d items on %d labs (pausable %v), want 12 on 4", len(v.Items), len(v.Labs), v.Pausable)
	}
	for _, l := range v.Labs {
		if l.Questions != 3 {
			t.Fatalf("lab %s has %d questions, want 3", l.ID, l.Questions)
		}
	}
	for _, it := range v.Items {
		if it.Show != "" || it.Revealed || it.Type != "text" {
			t.Fatalf("item %s leaks or has wrong type: %+v", it.ID, it)
		}
	}
	// a choice is refused on a typed question; typed answers are saved, empty clears
	if _, err := m.AnswerExam(v.ID, v.Items[0].ID, []int{0}); !errors.Is(err, ErrBadChoice) {
		t.Fatalf("choice on a text question: %v", err)
	}
	right := map[string]string{}
	for _, it := range v.Items {
		q, _ := e.Question(it.ID)
		right[it.ID] = "Port " + q.Show
	}
	first := v.Items[0].ID
	if _, err := m.AnswerExamText(v.ID, first, "wrong"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.AnswerExamText(v.ID, first, ""); err != nil {
		t.Fatal(err)
	}
	if a, _ := m.loadAttempt(v.ID); a.Texts[first] != "" {
		t.Fatalf("empty answer did not clear: %q", a.Texts[first])
	}
	// pause: the clock stops, answers are refused, resume restores the time left
	p, err := m.PauseExam(v.ID, true)
	if err != nil || !p.Paused || p.Remaining <= 0 {
		t.Fatalf("pause: %v %+v", err, p)
	}
	if _, err := m.AnswerExamText(v.ID, first, "8000"); !errors.Is(err, ErrPaused) {
		t.Fatalf("answer while paused: %v", err)
	}
	// a paused attempt never expires, even long after its old deadline
	if _, err := m.st.DB.Exec(`UPDATE exam_attempts SET deadline='2000-01-01T00:00:00Z' WHERE id=?`, v.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.ExamAttempt(v.ID); got.Status != "active" {
		t.Fatalf("paused attempt expired: %s", got.Status)
	}
	r, err := m.PauseExam(v.ID, false)
	if err != nil || r.Paused || r.Remaining < 590*60 {
		t.Fatalf("resume: %v paused=%v remaining=%d", err, r.Paused, r.Remaining)
	}
	// answer all but one right (case and spacing don't matter)
	for i, it := range v.Items {
		ans := right[it.ID]
		if i == len(v.Items)-1 {
			ans = "nope"
		}
		if _, err := m.AnswerExamText(v.ID, it.ID, "  "+strings.ToUpper(ans)+" "); err != nil {
			t.Fatal(err)
		}
	}
	done, err := m.FinishExam(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Result.Score != 11 || done.Result.Total != 12 {
		t.Fatalf("score %d/%d, want 11/12", done.Result.Score, done.Result.Total)
	}
	last := done.Items[len(done.Items)-1]
	if !last.Revealed || last.Right || last.Show == "" || !strings.EqualFold(last.Text, "nope") {
		t.Fatalf("graded item: %+v", last)
	}
	// a second simulation prefers labs not seen yet
	v2, err := m.StartExam(e.ID, "sim", "")
	if err != nil {
		t.Fatal(err)
	}
	old := map[string]bool{}
	for _, l := range v.Labs {
		old[l.ID] = true
	}
	fresh := 0
	for _, l := range v2.Labs {
		if !old[l.ID] {
			fresh++
		}
	}
	if fresh < 2 {
		t.Fatalf("second simulation reused too many labs: %d fresh of %d", fresh, len(v2.Labs))
	}
}

func TestPracticalPractice(t *testing.T) {
	m, e := testPractical(t)
	v, err := m.StartExam(e.ID, "practice", "3.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Labs) != 1 || len(v.Items) == 0 || len(v.Items) > e.Practice {
		t.Fatalf("practice: %d labs, %d items", len(v.Labs), len(v.Items))
	}
	for _, it := range v.Items {
		if q, _ := e.Question(it.ID); q.Domain != "3.0" {
			t.Fatalf("item %s is in domain %s", it.ID, q.Domain)
		}
	}
	if _, err := m.PauseExam(v.ID, true); !errors.Is(err, ErrBadChoice) {
		t.Fatalf("practice must not pause: %v", err)
	}
	// graded at once: wrong first, the expected answer is revealed
	got, err := m.AnswerExamText(v.ID, v.Items[0].ID, "0")
	if err != nil || !got.Revealed || got.Right || got.Show == "" {
		t.Fatalf("practice answer: %v %+v", err, got)
	}
	// a missed question comes back first in the next session of that domain
	for _, it := range v.Items[1:] {
		q, _ := e.Question(it.ID)
		if _, err := m.AnswerExamText(v.ID, it.ID, q.Show); err != nil {
			t.Fatal(err)
		}
	}
	v2, err := m.StartExam(e.ID, "practice", "3.0")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range v2.Items {
		found = found || it.ID == v.Items[0].ID
	}
	if !found {
		t.Fatalf("missed question %s did not come back", v.Items[0].ID)
	}
}
