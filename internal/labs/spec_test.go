package labs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The shipped content must always load: this catches broken YAML, overlapping subnets,
// duplicate ids and IPs outside their network before a lab ever starts.
func TestShippedContentLoads(t *testing.T) {
	paths, labs, err := LoadContent("../../content")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 || len(labs) == 0 {
		t.Fatalf("no content: %d paths, %d labs", len(paths), len(labs))
	}
	for id, l := range labs {
		if len(l.Solution) == 0 {
			t.Errorf("lab %s has no solution walkthrough", id)
		}
		if l.Title["it"] == "" || l.Title["en"] == "" {
			t.Errorf("lab %s: title must exist in it and en", id)
		}
	}
}

func lab(mod func(*Lab)) *Lab {
	l := &Lab{ID: "t01-test", Level: "base", Path: "x",
		Networks: []Network{{Name: "lan", Subnet: "10.99.1.0/24", Attacker: true}},
		Hosts:    []Host{{Name: "box", Build: "box", IPs: map[string]string{"lan": "10.99.1.10"}}},
		Flags:    []Flag{{ID: "a", Host: "box", Path: "/f"}},
	}
	if mod != nil {
		mod(l)
	}
	return l
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*Lab)
		want string
	}{
		{"ok", nil, ""},
		{"ip outside subnet", func(l *Lab) { l.Hosts[0].IPs["lan"] = "10.99.2.10" }, "not inside"},
		{"ip clash with attacker", func(l *Lab) { l.Hosts[0].IPs["lan"] = "10.99.1.250" }, "already used"},
		{"duplicate flag", func(l *Lab) { l.Flags = append(l.Flags, Flag{ID: "a", Host: "box", Path: "/g"}) }, "duplicate flag"},
		{"duplicate host", func(l *Lab) { l.Hosts = append(l.Hosts, l.Hosts[0]) }, "duplicate host"},
		{"bad subnet", func(l *Lab) { l.Networks[0].Subnet = "10.99.1.0" }, "invalid IPv4 subnet"},
		{"unknown network", func(l *Lab) { l.Hosts[0].IPs = map[string]string{"dmz": "10.99.1.10"} }, "unknown network"},
		{"flag without host", func(l *Lab) { l.Flags[0].Host = "nope" }, "host and path"},
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "box"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		l := lab(c.mod)
		l.Dir = dir
		err := validate(l)
		if c.want == "" && err != nil {
			t.Errorf("%s: unexpected error %v", c.name, err)
		}
		if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: got %v, want error containing %q", c.name, err, c.want)
		}
	}
}

func TestMatchAnswer(t *testing.T) {
	cases := []struct {
		acc  []string
		in   string
		want bool
	}{
		{[]string{"robots.txt"}, "  Robots.TXT ", true},
		{[]string{"4", "quattro"}, "Quattro", true},
		{[]string{"re:vsftpd.*"}, "vsftpd 3.0.3", true},
		{[]string{"re:vsftpd.*"}, "the vsftpd", false},
		{[]string{"x"}, "", false},
		{[]string{"two words"}, "two   words", true},
	}
	for _, c := range cases {
		if got := matchAnswer(c.acc, c.in); got != c.want {
			t.Errorf("matchAnswer(%v, %q) = %v, want %v", c.acc, c.in, got, c.want)
		}
	}
}

func TestCoveredFindings(t *testing.T) {
	l := &Lab{Findings: []Finding{
		{ID: "listing", Keywords: []string{"listing|index of", "config.php.bak|backup"}},
		{ID: "cron", Keywords: []string{"cron", "writable|scrivibil"}},
		{ID: "traversal", Keywords: []string{`path.?traversal|\.\./`}},
		{ID: "empty"},
	}}
	got := CoveredFindings(l, "Il Directory LISTING espone un backup. Lo script cron è scrivibile. Path Traversal")
	if len(got) != 3 || !got["listing"] || !got["cron"] || !got["traversal"] {
		t.Fatalf("unexpected coverage %v", got)
	}
	if CoveredFindings(l, "solo cron")["cron"] {
		t.Fatal("cron needs both keyword groups")
	}

	// in an exam the findings still to be found say nothing about themselves
	l.Exam = true
	blank := Findings(l, map[string]bool{"cron": true}, false)
	if blank[0].ID != "1" || blank[0].Title != nil || blank[1].ID != "cron" || l.Findings[0].ID != "listing" {
		t.Fatalf("exam findings: %+v", blank)
	}
	if Findings(l, nil, true)[0].ID != "listing" {
		t.Fatal("the solution must show every finding")
	}
}

func TestShippedGuidesLoad(t *testing.T) {
	gs, err := LoadGuides("../../content")
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) == 0 {
		t.Fatal("no guides")
	}
	// the manager also checks that every guide a lab recommends exists
	if _, err := NewManager(nil, nil, "../../content", 0); err != nil {
		t.Fatal(err)
	}
}
