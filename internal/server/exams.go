package server

import (
	"errors"
	"net/http"

	"academy/internal/labs"
)

// ---- certification prep ----

type examSummary struct {
	ID        string           `json:"id"`
	Code      string           `json:"code"`
	Name      string           `json:"name"`
	Vendor    string           `json:"vendor"`
	Kind      string           `json:"kind"`
	Summary   labs.I18n        `json:"summary"`
	Bank      int              `json:"bank"`
	Domains   int              `json:"domains"`
	Labs      int              `json:"labs,omitempty"`
	SimQ      int              `json:"sim_questions"`
	SimMin    int              `json:"sim_minutes"`
	Sims      int              `json:"sims"`
	LastPct   int              `json:"last_pct"` // -1 when no simulation yet
	BestPct   int              `json:"best_pct"`
	Ready     bool             `json:"ready"` // the latest simulation met the readiness bar
	Accuracy  int              `json:"accuracy"`
	ActiveSim *labs.ExamActive `json:"active_sim,omitempty"`
}

func (s *Server) handleExams(w http.ResponseWriter, r *http.Request) {
	out := []examSummary{}
	for _, e := range s.labs.Exams() {
		o, err := s.labs.ExamOverview(e.ID)
		if err != nil {
			writeErr(w, err)
			return
		}
		sum := examSummary{ID: e.ID, Code: e.Code, Name: e.Name, Vendor: e.Vendor, Kind: e.Kind, Summary: e.Summary,
			Bank: o.Bank, Domains: len(e.Domains), Labs: o.Labs, SimQ: e.Sim.Questions, SimMin: e.Sim.Minutes,
			Sims: len(o.Sims), LastPct: -1, BestPct: -1, Accuracy: -1, ActiveSim: o.ActiveSim}
		for i, sim := range o.Sims {
			if i == 0 {
				sum.LastPct, sum.Ready = sim.Pct, sim.Ready
			}
			sum.BestPct = max(sum.BestPct, sim.Pct)
		}
		answers, correct := 0, 0
		for _, d := range o.Domains {
			answers += d.Answers
			correct += d.Correct
		}
		if answers > 0 {
			sum.Accuracy = (correct*100 + answers/2) / answers
		}
		out = append(out, sum)
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleExam(w http.ResponseWriter, r *http.Request) {
	o, err := s.labs.ExamOverview(r.PathValue("id"))
	if err != nil {
		writeExamErr(w, err)
		return
	}
	writeJSON(w, 200, o)
}

func (s *Server) handleExamStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode   string `json:"mode"`
		Domain string `json:"domain"`
	}
	if err := readJSON(r, &in); err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	v, err := s.labs.StartExam(r.PathValue("id"), in.Mode, in.Domain)
	if err != nil {
		writeExamErr(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) handleAttempt(w http.ResponseWriter, r *http.Request) {
	v, err := s.labs.ExamAttempt(r.PathValue("id"))
	if err != nil {
		writeExamErr(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) handleAttemptAnswer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Q      string  `json:"q"`
		Choice []int   `json:"choice"`
		Text   *string `json:"text"` // practical questions take a typed answer instead
	}
	if err := readJSON(r, &in); err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	var v *labs.ExamItemView
	var err error
	if in.Text != nil {
		v, err = s.labs.AnswerExamText(r.PathValue("id"), in.Q, *in.Text)
	} else {
		v, err = s.labs.AnswerExam(r.PathValue("id"), in.Q, in.Choice)
	}
	if err != nil {
		writeExamErr(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) handleAttemptFlag(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Q  string `json:"q"`
		On bool   `json:"on"`
	}
	if err := readJSON(r, &in); err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	if err := s.labs.FlagExam(r.PathValue("id"), in.Q, in.On); err != nil {
		writeExamErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleAttemptPause(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On bool `json:"on"`
	}
	if err := readJSON(r, &in); err != nil {
		writeJSON(w, 400, apiErr{Error: err.Error()})
		return
	}
	v, err := s.labs.PauseExam(r.PathValue("id"), in.On)
	if err != nil {
		writeExamErr(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) handleAttemptFinish(w http.ResponseWriter, r *http.Request) {
	v, err := s.labs.FinishExam(r.PathValue("id"))
	if err != nil {
		writeExamErr(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func writeExamErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, labs.ErrUnknownExam):
		writeJSON(w, 404, apiErr{Error: err.Error(), Code: "unknown_exam"})
	case errors.Is(err, labs.ErrUnknownAttempt):
		writeJSON(w, 404, apiErr{Error: err.Error(), Code: "unknown_attempt"})
	case errors.Is(err, labs.ErrAttemptClosed):
		writeJSON(w, 409, apiErr{Error: err.Error(), Code: "attempt_closed"})
	case errors.Is(err, labs.ErrTimeOver):
		writeJSON(w, 409, apiErr{Error: err.Error(), Code: "time_over"})
	case errors.Is(err, labs.ErrBadChoice):
		writeJSON(w, 400, apiErr{Error: err.Error(), Code: "bad_choice"})
	case errors.Is(err, labs.ErrNoQuestions):
		writeJSON(w, 409, apiErr{Error: err.Error(), Code: "no_questions"})
	case errors.Is(err, labs.ErrPaused):
		writeJSON(w, 409, apiErr{Error: err.Error(), Code: "paused"})
	default:
		writeErr(w, err)
	}
}
