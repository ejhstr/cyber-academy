package server

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestUnescapeOutput(t *testing.T) {
	in := []byte(`ciao\015\012\033[31mrosso\134x\07`)
	want := []byte("ciao\r\n\x1b[31mrosso\\x\\07")
	if got := unescapeOutput(in); !bytes.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
	utf := []byte("àè ✓")
	if got := unescapeOutput(utf); !bytes.Equal(got, utf) {
		t.Fatalf("utf-8 changed: %q", got)
	}
}

func TestSendKeys(t *testing.T) {
	got := sendKeys([]byte("ls\r"))
	if len(got) != 1 || got[0] != "send-keys -H 6c 73 0d" {
		t.Fatalf("got %q", got)
	}
	big := sendKeys(bytes.Repeat([]byte("a"), 600))
	if len(big) != 3 || strings.Count(strings.Join(big, " "), " 61") != 600 {
		t.Fatalf("chunking broken: %d commands", len(big))
	}
	if sendKeys(nil) != nil {
		t.Fatal("empty input must send nothing")
	}
}

// What a program printed on the screen must not be taken for tmux's own messages.
func TestReadControl(t *testing.T) {
	stream := strings.Join([]string{
		"%begin 100 1 0", "%end 100 1 0", // attach
		"%output %0 before", // already in the capture
		"%begin 100 2 1", "@@academy 3 1 0", "%end 100 2 1",
		"%begin 100 3 1", "%end 1 2 3", "%exit", "%error 100 3", "$ ", "%end 100 3 1",
		`%output %0 hi\015\012`,
		"%exit",
	}, "\n") + "\n"
	var got strings.Builder
	show := func(b []byte) error { got.Write(b); return nil }
	ready := 0
	if ended := readControl(strings.NewReader(stream), show, func(bool) { ready++ }); !ended {
		t.Error("the end of the session was missed")
	}
	want := "\x1b[0m%end 1 2 3\r\n%exit\r\n%error 100 3\r\n$ \x1b[0m\x1b[2;4H" + "hi\r\n"
	if got.String() != want || ready != 1 {
		t.Errorf("got %q (ready %d), want %q", got.String(), ready, want)
	}
}

// A program in a lab can print for ever: what we hold of it must stay small.
func TestReadControlLimits(t *testing.T) {
	long := strings.Repeat("a", 3*maxLine)
	stream := func(history io.Reader) io.Reader {
		return io.MultiReader(
			strings.NewReader("%begin 1 1 1\n@@academy 0 0 0\n%end 1 1 1\n%begin 1 2 1\n"), history,
			strings.NewReader("last\n%end 1 2 1\n%output %0 "+long+"\n%output %0 next\n%exit\n"))
	}
	for name, line := range map[string]string{"text": strings.Repeat("b", 1000) + "\n", "empty": "\n"} {
		var sizes []int
		var screen, after []byte
		show := func(b []byte) error {
			if sizes = append(sizes, len(b)); len(sizes) == 1 {
				screen = bytes.Clone(b)
			}
			after = bytes.Clone(b)
			return nil
		}
		history := strings.NewReader(strings.Repeat(line, 5*maxHistory/(len(line)+lineCost)))
		if !readControl(stream(history), show, func(bool) {}) {
			t.Errorf("%s: the end of the session was missed", name)
		}
		if len(sizes) != 3 || sizes[0] > maxHistory+100 || sizes[1] > maxLine {
			t.Errorf("%s: sent pieces of %v bytes", name, sizes)
		}
		if !bytes.Contains(screen, []byte("last\x1b")) || string(after) != "next" {
			t.Errorf("%s: the newest lines were lost (%q)", name, after)
		}
	}
}

func TestRankFor(t *testing.T) {
	cur, next := rankFor(0)
	if cur.ID != "recluta" || next == nil || next.ID != "cadetto" {
		t.Fatalf("0 pts: %v %v", cur.ID, next)
	}
	cur, _ = rankFor(-30) // hints and resets can push the total below zero
	if cur.ID != "recluta" {
		t.Fatalf("negative points: %v", cur.ID)
	}
	cur, next = rankFor(99999)
	if cur.ID != "elite" || next != nil {
		t.Fatalf("max: %v %v", cur.ID, next)
	}
}
