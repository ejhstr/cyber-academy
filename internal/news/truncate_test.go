package news

import (
	"testing"
	"unicode/utf8"
)

func TestTruncateKeepsUTF8(t *testing.T) {
	s := "aaè" // 'è' is two bytes: cutting at 3 would split it
	got := truncate(s, 3)
	if !utf8.ValidString(got) || got != "aa…" {
		t.Fatalf("got %q", got)
	}
	if truncate("short", 10) != "short" {
		t.Fatal("short strings must be unchanged")
	}
}
