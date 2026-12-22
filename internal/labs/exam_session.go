package labs

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"sort"
	"strings"
	"time"

	"academy/internal/store"
)

// Certification prep sessions. Two modes share one engine:
//
//	practice -> a short session (practice_size questions) on one domain or mixed;
//	            each answer is graded at once and explained.
//	sim      -> a full simulation built like the real exam: domain-weighted
//	            questions, a clock that never stops (deadline stored server-side),
//	            free navigation with "flag for review", grading only at the end.
//
// Every attempt draws its own questions (unseen first; in practice, previously
// wrong ones first) and shuffles each question's options. Nothing here awards
// academy points: tests are meant to be repeated.
//
// Practical exams (kind practical) work on live labs: a simulation picks whole labs
// (per_lab questions each) so that the domains come close to their weights, the
// answers are typed, and a pausable clock can be stopped between sessions. A
// practice session is one lab, on one domain or mixed.

var (
	ErrUnknownExam    = errors.New("unknown exam")
	ErrUnknownAttempt = errors.New("unknown attempt")
	ErrAttemptClosed  = errors.New("attempt already finished")
	ErrBadChoice      = errors.New("invalid choice")
	ErrNoQuestions    = errors.New("no questions available")
	ErrPaused         = errors.New("the simulation is paused")
)

// Exams returns every certification track in display order.
func (m *Manager) Exams() []*Exam {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.exams
}

// Exam returns one certification track by id.
func (m *Manager) Exam(id string) (*Exam, bool) {
	for _, e := range m.Exams() {
		if e.ID == id {
			return e, true
		}
	}
	return nil, false
}

type examItem struct {
	Q string `json:"q"`
	P []int  `json:"p"` // P[display position] = original option index
}

type attemptRow struct {
	ID, Exam, Mode, Domain, Status string
	Started, Deadline, Finished    string
	Items                          []examItem
	Answers                        map[string][]int  // original indices
	Texts                          map[string]string // typed answers (practical)
	Flags                          map[string]bool
	Score, Total                   int
	ByDomain                       map[string][2]int // right, total
	LeftSec                        int               // seconds left while paused
	Paused                         bool
}

// answered reports whether the attempt holds an answer to q.
func (a *attemptRow) answered(q *ExamQuestion) bool {
	if q.Type == "text" {
		return strings.TrimSpace(a.Texts[q.ID]) != ""
	}
	return len(a.Answers[q.ID]) > 0
}

// isRight grades one question (a multiple-response item counts only when the chosen
// set is exactly right; a typed answer must match one of the accepted answers).
func (a *attemptRow) isRight(q *ExamQuestion) bool {
	if q.Type == "text" {
		return matchAnswer(q.Answers, a.Texts[q.ID])
	}
	return sameSet(a.Answers[q.ID], q.Correct)
}

func (a *attemptRow) answerCount() int { return len(a.Answers) + len(a.Texts) }

func newAttemptID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *Manager) loadAttempt(id string) (*attemptRow, error) {
	a := &attemptRow{}
	var items, answers, flags, byDomain, texts string
	var paused int
	err := m.st.DB.QueryRow(`SELECT id,exam,mode,domain,status,started,deadline,finished,items,answers,flags,score,total,by_domain,
		texts,left_sec,paused FROM exam_attempts WHERE id=?`, id).Scan(&a.ID, &a.Exam, &a.Mode, &a.Domain, &a.Status, &a.Started,
		&a.Deadline, &a.Finished, &items, &answers, &flags, &a.Score, &a.Total, &byDomain, &texts, &a.LeftSec, &paused)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnknownAttempt
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(items), &a.Items)
	a.Answers, a.Flags, a.ByDomain, a.Texts = map[string][]int{}, map[string]bool{}, map[string][2]int{}, map[string]string{}
	a.Paused = paused == 1
	_ = json.Unmarshal([]byte(texts), &a.Texts)
	_ = json.Unmarshal([]byte(answers), &a.Answers)
	_ = json.Unmarshal([]byte(flags), &a.Flags)
	_ = json.Unmarshal([]byte(byDomain), &a.ByDomain)
	return a, nil
}

func (m *Manager) saveAttempt(a *attemptRow) error {
	answers, _ := json.Marshal(a.Answers)
	flags, _ := json.Marshal(a.Flags)
	byDomain, _ := json.Marshal(a.ByDomain)
	texts, _ := json.Marshal(a.Texts)
	_, err := m.st.DB.Exec(`UPDATE exam_attempts SET status=?,finished=?,answers=?,flags=?,score=?,total=?,by_domain=?,
		texts=?,deadline=?,left_sec=?,paused=? WHERE id=?`,
		a.Status, a.Finished, string(answers), string(flags), a.Score, a.Total, string(byDomain),
		string(texts), a.Deadline, a.LeftSec, b2i(a.Paused), a.ID)
	return err
}

type seenRow struct {
	Seen, Correct int
	LastOK        bool
	LastAt        string
}

func (m *Manager) examSeen(examID string) map[string]seenRow {
	out := map[string]seenRow{}
	rows, err := m.st.DB.Query(`SELECT qid,seen,correct,last_ok,last_at FROM exam_seen WHERE exam=?`, examID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var q string
		var r seenRow
		var ok int
		if rows.Scan(&q, &r.Seen, &r.Correct, &ok, &r.LastAt) == nil {
			r.LastOK = ok == 1
			out[q] = r
		}
	}
	return out
}

func (m *Manager) markSeen(examID, qid string, ok bool) {
	_, _ = m.st.DB.Exec(`INSERT INTO exam_seen(exam,qid,seen,correct,last_ok,last_at) VALUES(?,?,1,?,?,?)
		ON CONFLICT(exam,qid) DO UPDATE SET seen=seen+1, correct=correct+excluded.correct,
		last_ok=excluded.last_ok, last_at=excluded.last_at`, examID, qid, b2i(ok), b2i(ok), store.Now())
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---- question selection ----

// ranked orders questions by tier, then oldest-seen first, then at random.
func ranked(qs []*ExamQuestion, tier func(*ExamQuestion) int, seen map[string]seenRow) []*ExamQuestion {
	type k struct {
		q    *ExamQuestion
		tier int
		at   string
		r    float64
	}
	ks := make([]k, len(qs))
	for i, q := range qs {
		ks[i] = k{q, tier(q), seen[q.ID].LastAt, mrand.Float64()}
	}
	sort.Slice(ks, func(i, j int) bool {
		if ks[i].tier != ks[j].tier {
			return ks[i].tier < ks[j].tier
		}
		if ks[i].at != ks[j].at {
			return ks[i].at < ks[j].at
		}
		return ks[i].r < ks[j].r
	})
	out := make([]*ExamQuestion, len(ks))
	for i := range ks {
		out[i] = ks[i].q
	}
	return out
}

// quotas splits n questions across domains by weight (largest remainder).
func quotas(domains []ExamDomain, n int) map[string]int {
	sum := 0.0
	for _, d := range domains {
		sum += d.Weight
	}
	out := map[string]int{}
	type rem struct {
		id string
		r  float64
	}
	var rems []rem
	used := 0
	for _, d := range domains {
		exact := float64(n) * d.Weight / sum
		out[d.ID] = int(exact)
		used += int(exact)
		rems = append(rems, rem{d.ID, exact - float64(int(exact))})
	}
	sort.SliceStable(rems, func(i, j int) bool { return rems[i].r > rems[j].r })
	for i := 0; used < n && i < len(rems); i++ {
		out[rems[i].id]++
		used++
	}
	return out
}

// pickSim builds a simulation: each domain gets its weighted share, unseen questions
// first. A domain with too few questions leaves its gap to the others; a bank smaller
// than the exam yields a shorter simulation.
func pickSim(e *Exam, seen map[string]seenRow) []*ExamQuestion {
	unseenFirst := func(q *ExamQuestion) int {
		if seen[q.ID].Seen == 0 {
			return 0
		}
		return 1
	}
	byDomain := map[string][]*ExamQuestion{}
	for i := range e.Questions {
		q := &e.Questions[i]
		byDomain[q.Domain] = append(byDomain[q.Domain], q)
	}
	quota := quotas(e.Domains, e.Sim.Questions)
	var picked, rest []*ExamQuestion
	for _, d := range e.Domains {
		pool := ranked(byDomain[d.ID], unseenFirst, seen)
		n := min(quota[d.ID], len(pool))
		picked = append(picked, pool[:n]...)
		rest = append(rest, pool[n:]...)
	}
	if gap := e.Sim.Questions - len(picked); gap > 0 && len(rest) > 0 {
		rest = ranked(rest, unseenFirst, seen)
		picked = append(picked, rest[:min(gap, len(rest))]...)
	}
	mrand.Shuffle(len(picked), func(i, j int) { picked[i], picked[j] = picked[j], picked[i] })
	return picked
}

// pickPractice builds a short session: questions answered wrong last time come
// first (they come back until they are answered right), then unseen ones, then the
// least recently seen.
func pickPractice(e *Exam, domain string, seen map[string]seenRow) []*ExamQuestion {
	var pool []*ExamQuestion
	for i := range e.Questions {
		if q := &e.Questions[i]; domain == "" || q.Domain == domain {
			pool = append(pool, q)
		}
	}
	tier := func(q *ExamQuestion) int {
		s := seen[q.ID]
		switch {
		case s.Seen > 0 && !s.LastOK:
			return 0
		case s.Seen == 0:
			return 1
		}
		return 2
	}
	pool = ranked(pool, tier, seen)
	pool = pool[:min(e.Practice, len(pool))]
	mrand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	return pool
}

// labsOf groups a practical exam's questions by lab, in authored order.
func labsOf(e *Exam) (map[string][]*ExamQuestion, []string) {
	by := map[string][]*ExamQuestion{}
	var ids []string
	for i := range e.Questions {
		q := &e.Questions[i]
		if _, ok := by[q.Lab]; !ok {
			ids = append(ids, q.Lab)
		}
		by[q.Lab] = append(by[q.Lab], q)
	}
	return by, ids
}

// chooseFromLab takes n questions of one lab: questions of domains still short
// first, then unseen ones, at random among equals. They keep the lab's authored
// order, which usually follows the attack (recon first).
func chooseFromLab(qs []*ExamQuestion, need map[string]int, n int, seen map[string]seenRow) []*ExamQuestion {
	left := map[string]int{}
	for k, v := range need {
		left[k] = v
	}
	pos := map[*ExamQuestion]int{}
	for i, q := range qs {
		pos[q] = i
	}
	pool := append([]*ExamQuestion(nil), qs...)
	var out []*ExamQuestion
	for len(out) < n && len(pool) > 0 {
		best, bestKey := -1, 0.0
		for i, q := range pool {
			key := mrand.Float64()
			if left[q.Domain] > 0 {
				key += 4
			}
			if seen[q.ID].Seen == 0 {
				key += 2
			}
			if best < 0 || key > bestKey {
				best, bestKey = i, key
			}
		}
		q := pool[best]
		out = append(out, q)
		left[q.Domain]--
		pool = append(pool[:best], pool[best+1:]...)
	}
	sort.Slice(out, func(i, j int) bool { return pos[out[i]] < pos[out[j]] })
	return out
}

// pickPracticalSim builds a practical simulation from whole labs: one lab at a
// time, it takes the lab whose questions best fill the domains still short,
// preferring labs with unseen questions, until the exam size is reached.
func pickPracticalSim(e *Exam, seen map[string]seenRow) []*ExamQuestion {
	byLab, ids := labsOf(e)
	per := e.Sim.PerLab
	nLabs := e.Sim.Questions / per
	need := quotas(e.Domains, nLabs*per)
	used := map[string]bool{}
	var picked []*ExamQuestion
	for len(used) < nLabs {
		best, bestScore := "", -1.0
		for _, id := range ids {
			if used[id] {
				continue
			}
			fill := 0
			for _, q := range chooseFromLab(byLab[id], need, per, seen) {
				if need[q.Domain] > 0 {
					fill++
				}
			}
			unseen := 0
			for _, q := range byLab[id] {
				if seen[q.ID].Seen == 0 {
					unseen++
				}
			}
			score := float64(fill) + 3*float64(unseen)/float64(len(byLab[id])) + mrand.Float64()
			if score > bestScore {
				best, bestScore = id, score
			}
		}
		if best == "" {
			break
		}
		used[best] = true
		for _, q := range chooseFromLab(byLab[best], need, per, seen) {
			need[q.Domain]--
			picked = append(picked, q)
		}
	}
	return picked
}

// pickPracticalPractice builds a practice session on ONE lab (only one lab runs at a
// time): the lab with the most questions answered wrong last time in the domain,
// then the most unseen ones; its questions in that domain, wrong ones first.
func pickPracticalPractice(e *Exam, domain string, seen map[string]seenRow) []*ExamQuestion {
	byLab, ids := labsOf(e)
	tier := func(q *ExamQuestion) int {
		s := seen[q.ID]
		switch {
		case s.Seen > 0 && !s.LastOK:
			return 0
		case s.Seen == 0:
			return 1
		}
		return 2
	}
	best, bestScore := "", -1.0
	for _, id := range ids {
		score, n := 0.0, 0
		for _, q := range byLab[id] {
			if domain != "" && q.Domain != domain {
				continue
			}
			n++
			switch tier(q) {
			case 0:
				score += 3
			case 1:
				score++
			}
		}
		if n == 0 {
			continue
		}
		score += mrand.Float64()
		if score > bestScore {
			best, bestScore = id, score
		}
	}
	if best == "" {
		return nil
	}
	var pool []*ExamQuestion
	for _, q := range byLab[best] {
		if domain == "" || q.Domain == domain {
			pool = append(pool, q)
		}
	}
	pos := map[*ExamQuestion]int{}
	for i, q := range pool {
		pos[q] = i
	}
	pool = ranked(pool, tier, seen)
	pool = pool[:min(e.Practice, len(pool))]
	sort.Slice(pool, func(i, j int) bool { return pos[pool[i]] < pos[pool[j]] })
	return pool
}

// ---- attempts ----

// StartExam opens a new practice session or simulation. Only one attempt per exam
// and mode is active: starting a new one abandons the previous (it leaves no score).
func (m *Manager) StartExam(examID, mode, domain string) (*AttemptView, error) {
	e, ok := m.Exam(examID)
	if !ok {
		return nil, ErrUnknownExam
	}
	if mode != "practice" && mode != "sim" {
		return nil, fmt.Errorf("%w: mode must be practice or sim", ErrBadChoice)
	}
	if mode == "sim" {
		domain = ""
	}
	if domain != "" && !e.hasDomain(domain) {
		return nil, fmt.Errorf("%w: unknown domain", ErrBadChoice)
	}
	m.examMu.Lock()
	defer m.examMu.Unlock()
	m.expireSims(e)
	seen := m.examSeen(e.ID)
	var qs []*ExamQuestion
	switch {
	case e.Kind == "practical" && mode == "sim":
		qs = pickPracticalSim(e, seen)
	case e.Kind == "practical":
		qs = pickPracticalPractice(e, domain, seen)
	case mode == "sim":
		qs = pickSim(e, seen)
	default:
		qs = pickPractice(e, domain, seen)
	}
	if len(qs) == 0 {
		return nil, ErrNoQuestions
	}
	items := make([]examItem, len(qs))
	for i, q := range qs {
		items[i] = examItem{Q: q.ID, P: mrand.Perm(len(q.Options))}
	}
	a := &attemptRow{
		ID: newAttemptID(), Exam: e.ID, Mode: mode, Domain: domain, Status: "active", Started: store.Now(),
		Items: items, Answers: map[string][]int{}, Texts: map[string]string{}, Flags: map[string]bool{}, ByDomain: map[string][2]int{},
	}
	if mode == "sim" {
		a.Deadline = time.Now().UTC().Add(time.Duration(e.Sim.Minutes) * time.Minute).Format(time.RFC3339)
	}
	if _, err := m.st.DB.Exec(`UPDATE exam_attempts SET status='abandoned' WHERE exam=? AND mode=? AND status='active'`, e.ID, mode); err != nil {
		return nil, err
	}
	itemsJSON, _ := json.Marshal(a.Items)
	if _, err := m.st.DB.Exec(`INSERT INTO exam_attempts(id,exam,mode,domain,status,started,deadline,items) VALUES(?,?,?,?,?,?,?,?)`,
		a.ID, a.Exam, a.Mode, a.Domain, a.Status, a.Started, a.Deadline, string(itemsJSON)); err != nil {
		return nil, err
	}
	if mode == "sim" {
		m.st.Log("exam_sim_start", "", e.ID)
	}
	return m.attemptView(e, a), nil
}

// remaining returns the seconds left on an active simulation (-1 when untimed).
func (a *attemptRow) remaining() int {
	if a.Mode != "sim" || a.Status != "active" {
		return -1
	}
	if a.Paused {
		return a.LeftSec
	}
	if a.Deadline == "" {
		return -1
	}
	d, err := time.Parse(time.RFC3339, a.Deadline)
	if err != nil {
		return 0
	}
	return max(0, int(time.Until(d).Seconds()))
}

// expireSims auto-submits every simulation of an exam whose clock has run out.
// Caller holds examMu.
func (m *Manager) expireSims(e *Exam) {
	rows, err := m.st.DB.Query(`SELECT id FROM exam_attempts WHERE exam=? AND mode='sim' AND status='active' AND paused=0 AND deadline<>'' AND deadline<=?`,
		e.ID, store.Now())
	if err != nil {
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if a, err := m.loadAttempt(id); err == nil {
			_ = m.finishAttempt(e, a)
		}
	}
}

// attempt loads an attempt with its exam, auto-submitting an expired simulation.
// Caller holds examMu.
func (m *Manager) attempt(id string) (*Exam, *attemptRow, error) {
	a, err := m.loadAttempt(id)
	if err != nil {
		return nil, nil, err
	}
	e, ok := m.Exam(a.Exam)
	if !ok {
		return nil, nil, ErrUnknownExam
	}
	a.fit(e)
	if a.Mode == "sim" && a.Status == "active" && !a.Paused && a.remaining() == 0 {
		if err := m.finishAttempt(e, a); err != nil {
			return nil, nil, err
		}
	}
	return e, a, nil
}

// fit adapts an attempt to the questions of today: when an update of the academy added or removed
// options, their saved order and the saved answer no longer mean anything.
func (a *attemptRow) fit(e *Exam) {
	for i, it := range a.Items {
		q, ok := e.Question(it.Q)
		if !ok || len(it.P) == len(q.Options) {
			continue
		}
		a.Items[i].P = make([]int, len(q.Options))
		for o := range q.Options {
			a.Items[i].P[o] = o
		}
		delete(a.Answers, it.Q)
	}
}

// ExamAttempt returns the public view of an attempt.
func (m *Manager) ExamAttempt(id string) (*AttemptView, error) {
	m.examMu.Lock()
	defer m.examMu.Unlock()
	e, a, err := m.attempt(id)
	if err != nil {
		return nil, err
	}
	return m.attemptView(e, a), nil
}

func (a *attemptRow) item(qid string) (examItem, bool) {
	for _, it := range a.Items {
		if it.Q == qid {
			return it, true
		}
	}
	return examItem{}, false
}

// AnswerExam records an answer given as DISPLAY positions. In practice the answer is
// final and the graded, explained item comes back; in a simulation it can be changed
// (an empty choice clears it) until the attempt is submitted. Returns the item view.
func (m *Manager) AnswerExam(id, qid string, display []int) (*ExamItemView, error) {
	m.examMu.Lock()
	defer m.examMu.Unlock()
	e, a, err := m.attempt(id)
	if err != nil {
		return nil, err
	}
	it, ok := a.item(qid)
	q, qok := e.Question(qid)
	if !ok || !qok {
		return nil, fmt.Errorf("%w: question not in this attempt", ErrBadChoice)
	}
	if q.Type == "text" {
		return nil, fmt.Errorf("%w: this question takes a typed answer", ErrBadChoice)
	}
	if a.Mode == "practice" && a.answered(q) {
		v := m.itemView(e, a, it, q) // a practice answer is final: show it again
		return &v, nil
	}
	if err := a.writable(); err != nil {
		return nil, err
	}
	orig, err := toOriginal(display, it.P)
	if err != nil {
		return nil, err
	}
	need := 1
	if q.Type == "multi" {
		need = len(q.Correct)
	}
	switch {
	case len(orig) == 0 && a.Mode == "sim":
		delete(a.Answers, qid)
	case len(orig) != need:
		return nil, fmt.Errorf("%w: choose exactly %d", ErrBadChoice, need)
	default:
		a.Answers[qid] = orig
	}
	if a.Mode == "practice" {
		m.markSeen(e.ID, qid, sameSet(orig, q.Correct))
		if a.answerCount() >= len(a.Items) {
			if err := m.finishAttempt(e, a); err != nil {
				return nil, err
			}
		} else if err := m.saveAttempt(a); err != nil {
			return nil, err
		}
	} else if err := m.saveAttempt(a); err != nil {
		return nil, err
	}
	v := m.itemView(e, a, it, q)
	return &v, nil
}

// writable reports why an attempt cannot take answers right now, if it can't.
func (a *attemptRow) writable() error {
	if a.Status != "active" {
		if a.Mode == "sim" && a.Status == "done" {
			return ErrTimeOver
		}
		return ErrAttemptClosed
	}
	if a.Paused {
		return ErrPaused
	}
	return nil
}

// AnswerExamText records a typed answer to a practical question. Practice grades it
// at once (final); a simulation keeps it editable until submitted (empty clears it).
func (m *Manager) AnswerExamText(id, qid, text string) (*ExamItemView, error) {
	text = strings.TrimSpace(text)
	if len(text) > 200 {
		return nil, fmt.Errorf("%w: answer too long", ErrBadChoice)
	}
	m.examMu.Lock()
	defer m.examMu.Unlock()
	e, a, err := m.attempt(id)
	if err != nil {
		return nil, err
	}
	it, ok := a.item(qid)
	q, qok := e.Question(qid)
	if !ok || !qok {
		return nil, fmt.Errorf("%w: question not in this attempt", ErrBadChoice)
	}
	if q.Type != "text" {
		return nil, fmt.Errorf("%w: this question takes a choice", ErrBadChoice)
	}
	if a.Mode == "practice" && a.answered(q) {
		v := m.itemView(e, a, it, q)
		return &v, nil
	}
	if err := a.writable(); err != nil {
		return nil, err
	}
	switch {
	case text == "" && a.Mode == "sim":
		delete(a.Texts, qid)
	case text == "":
		return nil, fmt.Errorf("%w: empty answer", ErrBadChoice)
	default:
		a.Texts[qid] = text
	}
	if a.Mode == "practice" {
		m.markSeen(e.ID, qid, a.isRight(q))
		if a.answerCount() >= len(a.Items) {
			if err := m.finishAttempt(e, a); err != nil {
				return nil, err
			}
		} else if err := m.saveAttempt(a); err != nil {
			return nil, err
		}
	} else if err := m.saveAttempt(a); err != nil {
		return nil, err
	}
	v := m.itemView(e, a, it, q)
	return &v, nil
}

// PauseExam stops (on) or restarts (off) the clock of a pausable simulation. While
// paused, the attempt takes no answers.
func (m *Manager) PauseExam(id string, on bool) (*AttemptView, error) {
	m.examMu.Lock()
	defer m.examMu.Unlock()
	e, a, err := m.attempt(id)
	if err != nil {
		return nil, err
	}
	if a.Mode != "sim" || !e.Sim.Pausable {
		return nil, fmt.Errorf("%w: this attempt cannot be paused", ErrBadChoice)
	}
	if a.Status != "active" {
		return nil, ErrAttemptClosed
	}
	switch {
	case on && !a.Paused:
		a.LeftSec, a.Deadline, a.Paused = a.remaining(), "", true
	case !on && a.Paused:
		a.Deadline = time.Now().UTC().Add(time.Duration(a.LeftSec) * time.Second).Format(time.RFC3339)
		a.LeftSec, a.Paused = 0, false
	}
	if err := m.saveAttempt(a); err != nil {
		return nil, err
	}
	if on {
		m.st.Log("exam_sim_pause", "", e.ID)
	}
	return m.attemptView(e, a), nil
}

// toOriginal maps display positions to original option indices.
func toOriginal(display []int, perm []int) ([]int, error) {
	out := make([]int, 0, len(display))
	used := map[int]bool{}
	for _, d := range display {
		if d < 0 || d >= len(perm) || used[d] {
			return nil, fmt.Errorf("%w: option out of range or repeated", ErrBadChoice)
		}
		used[d] = true
		out = append(out, perm[d])
	}
	return out, nil
}

func sameSet(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	in := map[int]bool{}
	for _, x := range a {
		in[x] = true
	}
	for _, x := range b {
		if !in[x] {
			return false
		}
	}
	return true
}

// FlagExam marks or unmarks a simulation question for review.
func (m *Manager) FlagExam(id, qid string, on bool) error {
	m.examMu.Lock()
	defer m.examMu.Unlock()
	_, a, err := m.attempt(id)
	if err != nil {
		return err
	}
	if err := a.writable(); err != nil {
		return err
	}
	if _, ok := a.item(qid); !ok {
		return fmt.Errorf("%w: question not in this attempt", ErrBadChoice)
	}
	if on {
		a.Flags[qid] = true
	} else {
		delete(a.Flags, qid)
	}
	return m.saveAttempt(a)
}

// FinishExam submits an attempt and returns its graded view.
func (m *Manager) FinishExam(id string) (*AttemptView, error) {
	m.examMu.Lock()
	defer m.examMu.Unlock()
	e, a, err := m.attempt(id)
	if err != nil {
		return nil, err
	}
	if a.Status == "active" {
		if err := m.finishAttempt(e, a); err != nil {
			return nil, err
		}
	} else if a.Status != "done" {
		return nil, ErrAttemptClosed
	}
	return m.attemptView(e, a), nil
}

// finishAttempt grades every item (see isRight; unanswered counts as wrong). A
// simulation updates the per-question history here; practice already did it answer
// by answer.
func (m *Manager) finishAttempt(e *Exam, a *attemptRow) error {
	a.Score, a.Total, a.ByDomain = 0, 0, map[string][2]int{}
	for _, it := range a.Items {
		q, ok := e.Question(it.Q)
		if !ok {
			continue // question removed from the bank since the attempt began
		}
		right := a.isRight(q)
		bd := a.ByDomain[q.Domain]
		bd[1]++
		a.Total++
		if right {
			bd[0]++
			a.Score++
		}
		a.ByDomain[q.Domain] = bd
		if a.Mode == "sim" && a.answered(q) {
			m.markSeen(e.ID, q.ID, right)
		}
	}
	a.Status, a.Finished = "done", store.Now()
	a.Paused, a.LeftSec = false, 0
	if err := m.saveAttempt(a); err != nil {
		return err
	}
	if a.Mode == "sim" {
		m.st.Log("exam_sim_done", "", fmt.Sprintf("%s %d%%", e.ID, pct(a.Score, a.Total)))
	}
	return nil
}

func pct(n, d int) int {
	if d == 0 {
		return 0
	}
	return (n*100 + d/2) / d
}

// ---- views ----

// RefView is a resolved pointer to academy content suggested for review.
type RefView struct {
	Kind  string `json:"kind"` // deck | lab | guide | concept
	ID    string `json:"id"`
	Title I18n   `json:"title"`
	Href  string `json:"href"`
	Count int    `json:"count,omitempty"` // how many missed questions point here
}

func (m *Manager) resolveRef(r string) (RefView, bool) {
	kind, id, _ := strings.Cut(r, ":")
	v := RefView{Kind: kind, ID: id}
	switch kind {
	case "deck":
		d, ok := m.Deck(id)
		if !ok {
			return v, false
		}
		v.Title, v.Href = d.Title, "#/flash/"+id
	case "lab":
		l, ok := m.Lab(id)
		if !ok {
			return v, false
		}
		v.Title, v.Href = l.Title, "#/labs/"+id
	case "guide":
		g, ok := m.Guide(id)
		if !ok {
			return v, false
		}
		v.Title, v.Href = g.Title, "#/guides/"+id
	case "concept":
		for _, d := range m.Decks() {
			for _, c := range d.Concepts {
				if c.ID == id {
					v.Title, v.Href = c.Name, "#/maps/"+d.Area+"?n="+id
					return v, true
				}
			}
		}
		return v, false
	default:
		return v, false
	}
	return v, true
}

// ExamItemView is one question as the browser sees it. The grading fields are
// filled only once the item is revealed: after answering in practice, or when the
// attempt is finished.
type ExamItemView struct {
	N         int       `json:"n"`
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Choose    int       `json:"choose"`
	Prompt    string    `json:"prompt"`
	Output    string    `json:"output,omitempty"`
	Options   []string  `json:"options"` // display order
	Chosen    []int     `json:"chosen"`  // display positions
	Flagged   bool      `json:"flagged"`
	Revealed  bool      `json:"revealed"`
	Correct   []int     `json:"correct,omitempty"` // display positions
	Right     bool      `json:"right"`
	Why       string    `json:"why,omitempty"`
	WhyOpt    []string  `json:"why_opt,omitempty"` // display order
	Objective string    `json:"objective,omitempty"`
	Domain    string    `json:"domain,omitempty"`
	Refs      []RefView `json:"refs,omitempty"`

	// practical (type text)
	Lab         string `json:"lab,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	Text        string `json:"text,omitempty"` // the typed answer
	Show        string `json:"show,omitempty"` // expected answer, once revealed
}

func (m *Manager) itemView(e *Exam, a *attemptRow, it examItem, q *ExamQuestion) ExamItemView {
	if q.Type == "text" {
		v := ExamItemView{ID: q.ID, Type: q.Type, Prompt: q.Prompt, Output: q.Output, Options: []string{}, Chosen: []int{},
			Flagged: a.Flags[q.ID], Lab: q.Lab, Placeholder: q.Placeholder, Text: a.Texts[q.ID]}
		if a.Status == "done" || (a.Mode == "practice" && a.answered(q)) {
			v.Revealed, v.Right, v.Show = true, a.isRight(q), q.Show
			v.Why, v.Objective, v.Domain = q.Why, q.Objective, q.Domain
			v.Refs = m.refViews(q.Refs)
		}
		return v
	}
	toDisplay := make(map[int]int, len(it.P))
	opts := make([]string, len(it.P))
	for d, o := range it.P {
		toDisplay[o] = d
		opts[d] = q.Options[o]
	}
	choose := 1
	if q.Type == "multi" {
		choose = len(q.Correct)
	}
	v := ExamItemView{ID: q.ID, Type: q.Type, Choose: choose, Prompt: q.Prompt, Output: q.Output,
		Options: opts, Chosen: []int{}, Flagged: a.Flags[q.ID]}
	chosen, answered := a.Answers[q.ID]
	for _, c := range chosen {
		v.Chosen = append(v.Chosen, toDisplay[c])
	}
	sort.Ints(v.Chosen)
	if a.Status == "done" || (a.Mode == "practice" && answered) {
		v.Revealed = true
		for _, c := range q.Correct {
			v.Correct = append(v.Correct, toDisplay[c])
		}
		sort.Ints(v.Correct)
		v.Right = sameSet(chosen, q.Correct)
		v.Why, v.Objective, v.Domain = q.Why, q.Objective, q.Domain
		if len(q.WhyOpt) == len(q.Options) {
			v.WhyOpt = make([]string, len(it.P))
			for d, o := range it.P {
				v.WhyOpt[d] = q.WhyOpt[o]
			}
		}
		v.Refs = m.refViews(q.Refs)
	}
	return v
}

func (m *Manager) refViews(refs []string) []RefView {
	var out []RefView
	for _, r := range refs {
		if rv, ok := m.resolveRef(r); ok {
			out = append(out, rv)
		}
	}
	return out
}

// ExamDomainResult is one domain's share of a graded attempt.
type ExamDomainResult struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Right int    `json:"right"`
	Total int    `json:"total"`
	Pct   int    `json:"pct"`
}

// ExamResult is the graded summary of a finished attempt.
type ExamResult struct {
	Score   int                `json:"score"`
	Total   int                `json:"total"`
	Pct     int                `json:"pct"`
	Domains []ExamDomainResult `json:"domains"`
	Ready   bool               `json:"ready"` // simulation only
	Review  []RefView          `json:"review"`
}

func (m *Manager) result(e *Exam, a *attemptRow) *ExamResult {
	r := &ExamResult{Score: a.Score, Total: a.Total, Pct: pct(a.Score, a.Total), Domains: []ExamDomainResult{}, Review: []RefView{}}
	for _, d := range e.Domains {
		bd, ok := a.ByDomain[d.ID]
		if !ok || bd[1] == 0 {
			continue
		}
		r.Domains = append(r.Domains, ExamDomainResult{ID: d.ID, Name: d.Name, Right: bd[0], Total: bd[1], Pct: pct(bd[0], bd[1])})
	}
	r.Ready = a.Mode == "sim" && ready(e, r)
	// what to review: the content the missed questions point to, most-missed first
	count := map[string]int{}
	var order []string
	for _, it := range a.Items {
		q, ok := e.Question(it.Q)
		if !ok || a.isRight(q) {
			continue
		}
		for _, ref := range q.Refs {
			if count[ref] == 0 {
				order = append(order, ref)
			}
			count[ref]++
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return count[order[i]] > count[order[j]] })
	for _, ref := range order {
		if rv, ok := m.resolveRef(ref); ok {
			rv.Count = count[ref]
			r.Review = append(r.Review, rv)
		}
		if len(r.Review) == 8 {
			break
		}
	}
	return r
}

// ready: the overall score reaches the exam's threshold and no domain falls under
// the per-domain floor.
func ready(e *Exam, r *ExamResult) bool {
	if r.Total == 0 || r.Pct < e.Sim.ReadyPct {
		return false
	}
	for _, d := range r.Domains {
		if d.Pct < e.Sim.ReadyDomainPct {
			return false
		}
	}
	return true
}

// AttemptLab is one lab of a practical attempt, with its scope.
type AttemptLab struct {
	ID        string   `json:"id"`
	Title     I18n     `json:"title"`
	Scope     []string `json:"scope"` // subnets the attacker box is attached to
	Questions int      `json:"questions"`
	Answered  int      `json:"answered"`
}

// AttemptView is an attempt as the browser sees it.
type AttemptView struct {
	ID         string         `json:"id"`
	Exam       string         `json:"exam"`
	Code       string         `json:"code"`
	Name       string         `json:"name"`
	Kind       string         `json:"kind"`
	Mode       string         `json:"mode"`
	Domain     string         `json:"domain"`
	DomainName string         `json:"domain_name,omitempty"`
	Status     string         `json:"status"`
	Started    string         `json:"started"`
	Finished   string         `json:"finished,omitempty"`
	Minutes    int            `json:"minutes,omitempty"`
	Remaining  int            `json:"remaining"` // seconds left on an active simulation, -1 otherwise
	Pausable   bool           `json:"pausable"`
	Paused     bool           `json:"paused"`
	Labs       []AttemptLab   `json:"labs,omitempty"` // practical: in the order they are worked
	Items      []ExamItemView `json:"items"`
	Result     *ExamResult    `json:"result,omitempty"`
}

func (m *Manager) attemptView(e *Exam, a *attemptRow) *AttemptView {
	v := &AttemptView{ID: a.ID, Exam: e.ID, Code: e.Code, Name: e.Name, Kind: e.Kind, Mode: a.Mode, Domain: a.Domain,
		Status: a.Status, Started: a.Started, Finished: a.Finished, Remaining: a.remaining(), Items: []ExamItemView{},
		Pausable: a.Mode == "sim" && e.Sim.Pausable, Paused: a.Paused}
	if d, ok := e.DomainByID(a.Domain); ok {
		v.DomainName = d.Name
	}
	if a.Mode == "sim" {
		v.Minutes = e.Sim.Minutes
	}
	n := 0
	for _, it := range a.Items {
		q, ok := e.Question(it.Q)
		if !ok {
			continue
		}
		n++
		iv := m.itemView(e, a, it, q)
		iv.N = n
		v.Items = append(v.Items, iv)
		if q.Lab != "" {
			if len(v.Labs) == 0 || v.Labs[len(v.Labs)-1].ID != q.Lab {
				al := AttemptLab{ID: q.Lab, Scope: []string{}}
				if l, ok := m.Lab(q.Lab); ok {
					al.Title = l.Title
					for _, nw := range l.Networks {
						if nw.Attacker {
							al.Scope = append(al.Scope, nw.Subnet)
						}
					}
				}
				v.Labs = append(v.Labs, al)
			}
			cur := &v.Labs[len(v.Labs)-1]
			cur.Questions++
			if a.answered(q) {
				cur.Answered++
			}
		}
	}
	if a.Status == "done" {
		v.Result = m.result(e, a)
	}
	return v
}

// ---- overview ----

// ExamDomainStat is a domain with its bank size and the learner's practice record.
type ExamDomainStat struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Weight   float64 `json:"weight"`
	Count    int     `json:"count"`    // questions in the bank
	Seen     int     `json:"seen"`     // distinct questions answered at least once
	Answers  int     `json:"answers"`  // answers given, all attempts
	Correct  int     `json:"correct"`  // of which right
	Accuracy int     `json:"accuracy"` // percent, -1 when never answered
}

// ExamSimSummary is one finished simulation in the history.
type ExamSimSummary struct {
	ID       string         `json:"id"`
	Finished string         `json:"finished"`
	Score    int            `json:"score"`
	Total    int            `json:"total"`
	Pct      int            `json:"pct"`
	Ready    bool           `json:"ready"`
	Domains  map[string]int `json:"domains"` // domain id -> pct
}

// ExamActive is an attempt that can be resumed.
type ExamActive struct {
	ID        string `json:"id"`
	Domain    string `json:"domain"`
	Answered  int    `json:"answered"`
	Total     int    `json:"total"`
	Remaining int    `json:"remaining"`
	Paused    bool   `json:"paused,omitempty"`
}

// ExamOverview is everything the certification page shows.
type ExamOverview struct {
	Exam           *Exam            `json:"exam"`
	Bank           int              `json:"bank"`
	Single         int              `json:"single"`         // single-answer questions (the ones that also run on the glasses)
	Labs           int              `json:"labs,omitempty"` // practical: labs in the pool
	Domains        []ExamDomainStat `json:"domains"`
	Sims           []ExamSimSummary `json:"sims"` // newest first
	ActiveSim      *ExamActive      `json:"active_sim,omitempty"`
	ActivePractice *ExamActive      `json:"active_practice,omitempty"`
}

// ExamOverview returns an exam with bank stats, practice accuracy per domain,
// simulation history and resumable attempts.
func (m *Manager) ExamOverview(id string) (*ExamOverview, error) {
	e, ok := m.Exam(id)
	if !ok {
		return nil, ErrUnknownExam
	}
	m.examMu.Lock()
	defer m.examMu.Unlock()
	m.expireSims(e)
	o := &ExamOverview{Exam: e, Bank: len(e.Questions), Domains: []ExamDomainStat{}, Sims: []ExamSimSummary{}}
	seen := m.examSeen(e.ID)
	stat := map[string]*ExamDomainStat{}
	for _, d := range e.Domains {
		o.Domains = append(o.Domains, ExamDomainStat{ID: d.ID, Name: d.Name, Weight: d.Weight, Accuracy: -1})
	}
	for i := range o.Domains {
		stat[o.Domains[i].ID] = &o.Domains[i]
	}
	if e.Kind == "practical" {
		_, ids := labsOf(e)
		o.Labs = len(ids)
	}
	for _, q := range e.Questions {
		if q.Type == "single" {
			o.Single++
		}
		s := stat[q.Domain]
		s.Count++
		if r, ok := seen[q.ID]; ok && r.Seen > 0 {
			s.Seen++
			s.Answers += r.Seen
			s.Correct += r.Correct
		}
	}
	for i := range o.Domains {
		if d := &o.Domains[i]; d.Answers > 0 {
			d.Accuracy = pct(d.Correct, d.Answers)
		}
	}
	rows, err := m.st.DB.Query(`SELECT id FROM exam_attempts WHERE exam=? AND (status='done' AND mode='sim' OR status='active') ORDER BY started DESC`, e.ID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var aid string
		if rows.Scan(&aid) == nil {
			ids = append(ids, aid)
		}
	}
	rows.Close()
	for _, aid := range ids {
		a, err := m.loadAttempt(aid)
		if err != nil {
			continue
		}
		if a.Status == "active" {
			act := &ExamActive{ID: a.ID, Domain: a.Domain, Answered: a.answerCount(), Total: len(a.Items), Remaining: a.remaining(), Paused: a.Paused}
			if a.Mode == "sim" && o.ActiveSim == nil {
				o.ActiveSim = act
			} else if a.Mode == "practice" && o.ActivePractice == nil {
				o.ActivePractice = act
			}
			continue
		}
		r := m.result(e, a)
		s := ExamSimSummary{ID: a.ID, Finished: a.Finished, Score: r.Score, Total: r.Total, Pct: r.Pct, Ready: r.Ready, Domains: map[string]int{}}
		for _, d := range r.Domains {
			s.Domains[d.ID] = d.Pct
		}
		o.Sims = append(o.Sims, s)
	}
	return o, nil
}
