package server

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"academy/internal/labs"
	"academy/internal/news"
	"academy/internal/store"
)

// ---- ranks ----

type Rank struct {
	ID   string            `json:"id"`
	Min  int               `json:"min"`
	Name map[string]string `json:"name"`
}

var Ranks = []Rank{
	{"recluta", 0, map[string]string{"it": "Recluta", "en": "Recruit"}},
	{"cadetto", 100, map[string]string{"it": "Cadetto", "en": "Cadet"}},
	{"operatore", 400, map[string]string{"it": "Operatore", "en": "Operator"}},
	{"specialista", 1000, map[string]string{"it": "Specialista", "en": "Specialist"}},
	{"esperto", 2500, map[string]string{"it": "Esperto", "en": "Expert"}},
	{"elite", 5000, map[string]string{"it": "Elite", "en": "Elite"}},
}

func rankFor(points int) (Rank, *Rank) {
	cur := Ranks[0]
	var next *Rank
	for i, r := range Ranks {
		if points >= r.Min {
			cur = r
			if i+1 < len(Ranks) {
				n := Ranks[i+1]
				next = &n
			} else {
				next = nil
			}
		}
	}
	return cur, next
}

var Areas = []string{"linux", "network", "web", "privesc", "ad", "blue", "redteam", "binary"}

// ---- system ----

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	dockerOK := s.dk.Ping(ctx) == nil
	var points int
	_ = s.st.DB.QueryRow(`SELECT COALESCE(SUM(delta),0) FROM points`).Scan(&points)
	cur, next := rankFor(points)
	s.mu.Lock()
	tail := s.tailIP
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{
		"docker":       dockerOK,
		"mem_free_mb":  labs.MemAvailableMB(),
		"mem_total_mb": labs.MemTotalMB(),
		"running_lab":  s.labs.RunningLab(),
		"op":           s.labs.CurrentOp(),
		"points":       points,
		"rank":         cur,
		"next_rank":    next,
		"tailscale_ip": tail,
		"port":         s.cfg.Port,
		"idle_minutes": int(s.cfg.IdleTimeout.Minutes()),
		"version":      s.cfg.Version,
	})
}

func (s *Server) settings() map[string]any {
	return map[string]any{
		"lang":     s.st.Setting("lang", ""), // empty until the user picks one: the UI follows the browser
		"hardcore": s.st.Setting("hardcore", "0") == "1",
	}
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.settings())
}

func (s *Server) handleSettingsPut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Lang     *string `json:"lang"`
		Hardcore *bool   `json:"hardcore"`
	}
	if err := readJSON(r, &in); err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	if in.Lang != nil && (*in.Lang == "it" || *in.Lang == "en") {
		_ = s.st.SetSetting("lang", *in.Lang)
	}
	if in.Hardcore != nil {
		v := "0"
		if *in.Hardcore {
			v = "1"
		}
		_ = s.st.SetSetting("hardcore", v)
	}
	writeJSON(w, 200, s.settings())
}

func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request) {
	var total int
	_ = s.st.DB.QueryRow(`SELECT COALESCE(SUM(delta),0) FROM points`).Scan(&total)
	cur, next := rankFor(total)

	// per-area earned vs available
	earned := map[string]int{}
	rows, err := s.st.DB.Query(`SELECT area, SUM(delta) FROM points GROUP BY area`)
	if err == nil {
		for rows.Next() {
			var a string
			var n int
			if rows.Scan(&a, &n) == nil {
				earned[a] = n
			}
		}
		rows.Close()
	}
	avail := map[string]int{}
	for _, l := range s.labs.Labs() {
		avail[l.Area] += l.PointsMax()
	}
	for _, d := range s.labs.Decks() {
		avail[d.Area] += d.QuizMax()
	}
	type areaStat struct {
		Area      string `json:"area"`
		Earned    int    `json:"earned"`
		Available int    `json:"available"`
	}
	var areas []areaStat
	for _, a := range Areas {
		areas = append(areas, areaStat{a, max(earned[a], 0), avail[a]})
	}

	type act struct {
		At     string `json:"at"`
		Kind   string `json:"kind"`
		LabID  string `json:"lab_id"`
		Detail string `json:"detail"`
	}
	recent := []act{}
	if rows, err := s.st.DB.Query(`SELECT at,kind,lab_id,detail FROM activity ORDER BY id DESC LIMIT 25`); err == nil {
		for rows.Next() {
			var a act
			if rows.Scan(&a.At, &a.Kind, &a.LabID, &a.Detail) == nil {
				recent = append(recent, a)
			}
		}
		rows.Close()
	}
	var labsDone int
	_ = s.st.DB.QueryRow(`SELECT COUNT(DISTINCT lab_id) FROM points WHERE kind='flag'`).Scan(&labsDone)
	writeJSON(w, 200, map[string]any{
		"points": total, "rank": cur, "next_rank": next, "ranks": Ranks,
		"areas": areas, "recent": recent, "labs_with_flags": labsDone,
	})
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.Backup(14)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"file": p})
}

func (s *Server) handleReload(w http.ResponseWriter, r *http.Request) {
	if err := s.labs.Reload(); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]int{"labs": len(s.labs.Labs())})
}

// ---- academy ----

func (s *Server) handlePaths(w http.ResponseWriter, r *http.Request) {
	type pathOut struct {
		labs.Path
		Labs   int `json:"labs"`
		Earned int `json:"earned"`
		Max    int `json:"max"`
	}
	all := s.labs.Labs()
	out := []pathOut{}
	for _, p := range s.labs.Paths() {
		po := pathOut{Path: p}
		for _, l := range all {
			if l.Path == p.ID {
				po.Labs++
				po.Max += l.PointsMax()
				_, _, e := s.labs.Solved(l.ID)
				po.Earned += e
			}
		}
		out = append(out, po)
	}
	writeJSON(w, 200, out)
}

type labSummary struct {
	ID        string    `json:"id"`
	Title     labs.I18n `json:"title"`
	Summary   labs.I18n `json:"summary"`
	Path      string    `json:"path"`
	Area      string    `json:"area"`
	Level     string    `json:"level"`
	Score     int       `json:"score"`
	Exam      bool      `json:"exam"`
	Tags      []string  `json:"tags"`
	MemoryMB  int       `json:"memory_mb"`
	Hosts     int       `json:"hosts"`
	Status    string    `json:"status"`
	Earned    int       `json:"earned"`
	Max       int       `json:"max"`
	FlagsDone int       `json:"flags_done"`
	FlagsAll  int       `json:"flags_all"`
	TestedOut bool      `json:"tested_out"`
	TimeLimit int       `json:"time_limit_min"`
}

// testedOut: labs below the level shown in the placement test count as already known.
// An area needs the practical check (if one exists) to go beyond level 1. Exams never test out.
func (s *Server) testedOut(l *labs.Lab, levels map[string]int, practical map[string]bool) bool {
	if l.Exam || len(levels) == 0 || l.Path == "ingresso" || l.ID == s.pl.PracticalLab() {
		return false
	}
	lv := levels[l.Area]
	if flag, ok := s.pl.Practical()[l.Area]; ok && !practical[flag] && lv > 1 {
		lv = 1
	}
	return labs.LevelIndex(l.Level) < lv
}

func (s *Server) placementState() (map[string]int, map[string]bool) {
	levels := s.pl.Levels()
	practical := map[string]bool{}
	if pl := s.pl.PracticalLab(); pl != "" && len(levels) > 0 {
		practical, _, _ = s.labs.Solved(pl)
	}
	return levels, practical
}

func (s *Server) summary(l *labs.Lab) labSummary {
	f, _, earned := s.labs.Solved(l.ID)
	levels, practical := s.placementState()
	return labSummary{
		TestedOut: s.testedOut(l, levels, practical), TimeLimit: l.TimeLimitMin,
		ID: l.ID, Title: l.Title, Summary: l.Summary, Path: l.Path, Area: l.Area, Level: l.Level, Score: l.Score,
		Exam: l.Exam, Tags: l.Tags, MemoryMB: l.MemoryMB(), Hosts: len(l.Hosts), Status: s.labs.State(l.ID).Status,
		Earned: earned, Max: l.PointsMax(), FlagsDone: len(f), FlagsAll: len(l.Flags),
	}
}

func (s *Server) handleLabs(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	out := []labSummary{}
	for _, l := range s.labs.Labs() {
		if path != "" && l.Path != path {
			continue
		}
		out = append(out, s.summary(l))
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleLab(w http.ResponseWriter, r *http.Request) {
	l, ok := s.labs.Lab(r.PathValue("id"))
	if !ok {
		writeErr(w, labs.ErrUnknownLab)
		return
	}
	st := s.labs.State(l.ID)
	flags, questions, earned := s.labs.Solved(l.ID)
	hardcore := s.st.Setting("hardcore", "0") == "1"
	surrendered := st.Surrendered != ""
	unlocked := st.HintsUnlocked
	if surrendered {
		unlocked = len(l.Hints) // giving up reveals everything for free
	}
	hints := []labs.Hint{}
	for i := 0; i < unlocked && i < len(l.Hints); i++ {
		hints = append(hints, l.Hints[i])
	}
	nextCost := 0
	if unlocked < len(l.Hints) {
		nextCost = l.Hints[unlocked].Cost
	}
	// the walkthrough is shown after giving up, or as a review once every flag is found
	var solution labs.I18n
	if surrendered || (len(l.Flags) > 0 && len(flags) == len(l.Flags)) {
		solution = l.Solution
	}
	covered := labs.CoveredFindings(l, s.labs.ReportText(l.ID))
	type netOut struct {
		Name       string `json:"name"`
		Subnet     string `json:"subnet"`
		AttackerIP string `json:"attacker_ip"`
	}
	nets := []netOut{}
	for _, n := range l.Networks {
		if n.Attacker {
			nets = append(nets, netOut{n.Name, n.Subnet, n.AttackerIP})
		}
	}
	writeJSON(w, 200, map[string]any{
		"lab":              s.summary(l),
		"briefing":         l.Briefing,
		"lesson":           l.Lesson,
		"findings":         labs.Findings(l, covered, solution != nil),
		"time_left":        s.labs.TimeLeft(l),
		"report":           s.labs.ReportText(l.ID),
		"covered":          covered,
		"flags":            l.Flags,
		"questions":        l.Questions,
		"cwes":             l.CWEs,
		"cves":             l.CVEs,
		"time_limit_min":   l.TimeLimitMin,
		"reset_penalty":    l.ResetPenalty,
		"networks":         nets,
		"state":            st,
		"solved_flags":     flags,
		"solved_questions": questions,
		"earned":           earned,
		"hints":            hints,
		"hints_total":      len(l.Hints),
		"hint_next_cost":   nextCost,
		"hints_allowed":    !hardcore && !l.Exam,
		"surrendered":      surrendered,
		"solution":         solution,
		"has_solution":     len(l.Solution) > 0,
		"solved_sol":       s.labs.SolvedWithSolution(l.ID),
		"guides":           s.guideRefs(l),
	})
}

// guideRefs returns id + title of the guides a lab recommends.
func (s *Server) guideRefs(l *labs.Lab) []map[string]any {
	out := []map[string]any{}
	for _, id := range l.Guides {
		if g, ok := s.labs.Guide(id); ok {
			out = append(out, map[string]any{"id": g.ID, "title": g.Title, "minutes": g.Minutes})
		}
	}
	return out
}

func (s *Server) handleLabStart(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if err := s.labs.Start(r.PathValue("id"), q.Get("switch") == "1", q.Get("force") == "1"); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 202, s.labs.CurrentOp())
}

func (s *Server) handleLabStop(w http.ResponseWriter, r *http.Request) {
	if err := s.labs.Stop(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 202, s.labs.CurrentOp())
}

func (s *Server) handleLabReset(w http.ResponseWriter, r *http.Request) {
	if err := s.labs.Reset(r.PathValue("id"), r.URL.Query().Get("switch") == "1"); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 202, s.labs.CurrentOp())
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if err := readJSON(r, &in); err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	covered, gained, err := s.labs.Report(r.PathValue("id"), in.Text)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"covered": covered, "points": gained})
}

// ---- placement ----

func (s *Server) handlePlacement(w http.ResponseWriter, r *http.Request) {
	levels, practical := s.placementState()
	writeJSON(w, 200, map[string]any{
		"progress": s.pl.Progress(), "levels": levels, "practical": practical,
		"practical_lab": s.pl.PracticalLab(), "practical_map": s.pl.Practical(), "count": s.pl.Count(),
	})
}

func (s *Server) handlePlacementStart(w http.ResponseWriter, r *http.Request) {
	s.pl.Start()
	s.st.Log("placement_start", "", "")
	writeJSON(w, 200, s.pl.Progress())
}

func (s *Server) handlePlacementAnswer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string `json:"id"`
		Choice int    `json:"choice"`
	}
	if err := readJSON(r, &in); err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	p, err := s.pl.Answer(in.ID, in.Choice)
	if err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) handleOp(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.labs.CurrentOp())
}

func (s *Server) handleFlag(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Flag string `json:"flag"`
	}
	if err := readJSON(r, &in); err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	res, err := s.labs.SubmitFlag(r.PathValue("id"), in.Flag)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleAnswer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string `json:"id"`
		Answer string `json:"answer"`
	}
	if err := readJSON(r, &in); err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	res, err := s.labs.Answer(r.PathValue("id"), in.ID, in.Answer)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleHint(w http.ResponseWriter, r *http.Request) {
	n, err := s.labs.UnlockHint(r.PathValue("id"), s.st.Setting("hardcore", "0") == "1")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]int{"unlocked": n})
}

func (s *Server) handleSurrender(w http.ResponseWriter, r *http.Request) {
	if err := s.labs.Surrender(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- guides ----

func (s *Server) handleGuides(w http.ResponseWriter, r *http.Request) {
	out := []labs.Guide{}
	for _, g := range s.labs.Guides() {
		c := *g
		c.Body = nil // the list only needs titles and summaries
		out = append(out, c)
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleGuide(w http.ResponseWriter, r *http.Request) {
	g, ok := s.labs.Guide(r.PathValue("id"))
	if !ok {
		writeJSON(w, 404, apiErr{Error: "unknown guide", Code: "unknown_guide"})
		return
	}
	related := []labSummary{}
	for _, l := range s.labs.Labs() {
		for _, id := range l.Guides {
			if id == g.ID {
				related = append(related, s.summary(l))
			}
		}
	}
	writeJSON(w, 200, map[string]any{"guide": g, "labs": related})
}

// ---- decks (Flash) ----

type deckSummary struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Area      string    `json:"area"`
	Level     string    `json:"level"`
	Order     int       `json:"order"`
	Minutes   int       `json:"minutes"`
	Title     labs.I18n `json:"title"`
	Summary   labs.I18n `json:"summary"`
	Slides    int       `json:"slides"`
	Quiz      int       `json:"quiz"`
	PointsMax int       `json:"points_max"`
	Earned    int       `json:"earned"`
	Done      int       `json:"done"`          // quiz questions answered correctly so far
	Concepts  int       `json:"concept_count"` // how many concept-map nodes this deck feeds
}

func (s *Server) deckSummary(d *labs.Deck) deckSummary {
	correct, earned := s.labs.DeckSolved(d.ID)
	return deckSummary{
		ID: d.ID, Kind: d.Kind, Area: d.Area, Level: d.Level, Order: d.Order, Minutes: d.Minutes,
		Title: d.Title, Summary: d.Summary, Slides: len(d.Slides), Quiz: len(d.Quiz),
		PointsMax: d.QuizMax(), Earned: earned, Done: len(correct), Concepts: len(d.Concepts),
	}
}

func (s *Server) handleDecks(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	out := []deckSummary{}
	for _, d := range s.labs.Decks() {
		if kind != "" && d.Kind != kind {
			continue
		}
		out = append(out, s.deckSummary(d))
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleDeck(w http.ResponseWriter, r *http.Request) {
	d, ok := s.labs.Deck(r.PathValue("id"))
	if !ok {
		writeJSON(w, 404, apiErr{Error: "unknown deck", Code: "unknown_deck"})
		return
	}
	correct, earned := s.labs.DeckSolved(d.ID)
	// d marshals with the correct index and explanations stripped (json:"-"):
	// the browser gets the options but never the answer key.
	writeJSON(w, 200, map[string]any{
		"deck": d, "solved": correct, "earned": earned, "points_per": d.PointsPer(),
		"concept_count": len(d.Concepts),
	})
}

func (s *Server) handleDeckAnswer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string `json:"id"`
		Choice int    `json:"choice"`
	}
	if err := readJSON(r, &in); err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	res, err := s.labs.AnswerDeck(r.PathValue("id"), in.ID, in.Choice)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, res)
}

// ---- concept maps ----

type mapNode struct {
	ID       string    `json:"id"`
	Area     string    `json:"area"`
	Deck     string    `json:"deck"`
	Name     labs.I18n `json:"name"`
	Unlocked bool      `json:"unlocked"`
	Desc     labs.I18n `json:"desc,omitempty"` // only sent when the node is unlocked
}

type mapEdge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Cross bool   `json:"cross"` // links two different areas (a bridge)
}

type mapArea struct {
	Area     string `json:"area"`
	Total    int    `json:"total"`
	Unlocked int    `json:"unlocked"`
}

// handleMaps assembles the concept-map graph from every deck. A node is unlocked
// when its deck is fully completed; a locked node carries no description. The
// browser lays the graph out itself, so no coordinates are sent.
func (s *Server) handleMaps(w http.ResponseWriter, r *http.Request) {
	decks := s.labs.Decks()
	nodeArea := map[string]string{}
	areaTotal := map[string]int{}
	areaUnlocked := map[string]int{}
	areaOrder := []string{}
	nodes := []mapNode{}
	for _, d := range decks {
		if len(d.Concepts) == 0 {
			continue
		}
		correct, _ := s.labs.DeckSolved(d.ID)
		unlocked := len(d.Quiz) > 0 && len(correct) >= len(d.Quiz)
		if _, seen := areaTotal[d.Area]; !seen {
			areaOrder = append(areaOrder, d.Area)
		}
		for _, c := range d.Concepts {
			nodeArea[c.ID] = d.Area
			areaTotal[d.Area]++
			n := mapNode{ID: c.ID, Area: d.Area, Deck: d.ID, Name: c.Name, Unlocked: unlocked}
			if unlocked {
				n.Desc = c.Desc
				areaUnlocked[d.Area]++
			}
			nodes = append(nodes, n)
		}
	}
	seen := map[string]bool{}
	edges := []mapEdge{}
	for _, d := range decks {
		for _, c := range d.Concepts {
			for _, l := range c.Links {
				a, b := c.ID, l
				if a > b {
					a, b = b, a
				}
				key := a + "|" + b
				if seen[key] {
					continue
				}
				seen[key] = true
				edges = append(edges, mapEdge{From: a, To: b, Cross: nodeArea[a] != nodeArea[b]})
			}
		}
	}
	areas := []mapArea{}
	for _, a := range areaOrder {
		areas = append(areas, mapArea{Area: a, Total: areaTotal[a], Unlocked: areaUnlocked[a]})
	}
	writeJSON(w, 200, map[string]any{"areas": areas, "nodes": nodes, "edges": edges})
}

// ---- news ----

func (s *Server) handleNews(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := news.Filter{
		Q: strings.TrimSpace(q.Get("q")), KEV: q.Get("kev") == "1", Exploit: q.Get("exploit") == "1",
		Patch: q.Get("patch"), Sort: q.Get("sort"),
	}
	if sv := q.Get("severity"); sv != "" {
		f.Severity = strings.Split(sv, ",")
	}
	f.Days, _ = strconv.Atoi(q.Get("days"))
	f.CWE, _ = strconv.Atoi(q.Get("cwe"))
	f.Page, _ = strconv.Atoi(q.Get("page"))
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	items, total, err := s.news.List(f)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total})
}

func (s *Server) handleNewsStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.news.Stats())
}

func (s *Server) handleNewsRefresh(w http.ResponseWriter, r *http.Request) {
	go s.news.Refresh(context.Background())
	writeJSON(w, 202, map[string]bool{"started": true})
}

func (s *Server) handleNewsItem(w http.ResponseWriter, r *http.Request) {
	id := strings.ToUpper(r.PathValue("id"))
	if strings.HasPrefix(id, "GHSA-") {
		id = "GHSA-" + strings.ToLower(id[5:])
	}
	d, err := s.news.Get(id)
	if err != nil {
		writeJSON(w, 404, apiErr{Error: "not found"})
		return
	}
	// labs teaching this CVE or one of its weakness classes
	related := []labSummary{}
	for _, l := range s.labs.Labs() {
		match := false
		for _, c := range l.CVEs {
			if strings.EqualFold(c, d.ID) {
				match = true
			}
		}
		for _, c := range l.CWEs {
			for _, dc := range d.CWEs {
				if c == dc {
					match = true
				}
			}
		}
		if match {
			related = append(related, s.summary(l))
		}
	}
	writeJSON(w, 200, map[string]any{"vuln": d, "labs": related})
}

func (s *Server) handleCWE(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(r.PathValue("id")), "CWE-"))
	c, ok := s.news.Card(n)
	if !ok {
		writeJSON(w, 404, apiErr{Error: "no card"})
		return
	}
	writeJSON(w, 200, c)
}

var _ = store.Now
