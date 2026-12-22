package placement

import (
	"os"
	"path/filepath"
	"testing"

	"academy/internal/store"
)

func engine(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	yaml := "areas: [linux]\nquestions:\n"
	for tier := 1; tier <= 3; tier++ {
		for i := 0; i < 3; i++ {
			yaml += "  - {id: l" + string(rune('0'+tier)) + string(rune('a'+i)) + ", area: linux, tier: " + string(rune('0'+tier)) +
				", q: {it: q}, options: [{it: a}, {it: b}], answer: 0}\n"
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "placement.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := Load(st, dir)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Two right answers out of three pass a tier; "I don't know" (-1) counts as wrong.
func TestAdaptiveLevels(t *testing.T) {
	e := engine(t)
	e.Start()
	answer := func(choice int) {
		p := e.Progress()
		if p.Next == nil {
			t.Fatal("test ended too early")
		}
		if _, err := e.Answer(p.Next.ID, choice); err != nil {
			t.Fatal(err)
		}
	}
	answer(0) // tier 1: right, right, don't know -> pass
	answer(0)
	answer(-1)
	answer(0) // tier 2: right, don't know, wrong -> stop at level 1
	answer(-1)
	answer(1)
	p := e.Progress()
	if p.Status != "done" {
		t.Fatalf("status %s, want done", p.Status)
	}
	if lv := e.Levels()["linux"]; lv != 1 {
		t.Fatalf("level %d, want 1", lv)
	}
}
