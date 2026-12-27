package labs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHashDirNoticesChanges(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string, mode os.FileMode) {
		t.Helper()
		p := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
	}
	hash := func() string {
		t.Helper()
		h, err := hashDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	if _, err := hashDir(dir); err == nil {
		t.Fatal("a folder without a Dockerfile was accepted")
	}
	write("Dockerfile", "FROM scratch\n", 0o644)
	write("app/run.sh", "echo a\n", 0o644)
	first := hash()
	if hash() != first {
		t.Fatal("the hash is not stable")
	}
	write("app/run.sh", "echo b\n", 0o644)
	second := hash()
	if second == first {
		t.Error("changed content not noticed")
	}
	write("app/run.sh", "echo b\n", 0o755)
	third := hash()
	if third == second {
		t.Error("changed executable bit not noticed")
	}
	if err := os.Rename(filepath.Join(dir, "app/run.sh"), filepath.Join(dir, "app/go.sh")); err != nil {
		t.Fatal(err)
	}
	if hash() == third {
		t.Error("renamed file not noticed")
	}
}

// What a Dockerfile copies must be in the repository. A folder left out by .gitignore works on the
// computer where the lab was written, and nowhere else.
func TestLabFilesAreShipped(t *testing.T) {
	files, _ := filepath.Glob("../../content/labs/*/*/Dockerfile")
	boxes, _ := filepath.Glob("../../content/images/*/Dockerfile")
	files = append(files, boxes...)
	if len(files) < 50 {
		t.Fatalf("only %d Dockerfiles found", len(files))
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(b), "\n") {
			w := strings.Fields(line)
			if len(w) < 3 || w[0] != "COPY" && w[0] != "ADD" || strings.Contains(line, "--from=") {
				continue
			}
			for _, src := range w[1 : len(w)-1] {
				if strings.HasPrefix(src, "--") {
					continue
				}
				if m, _ := filepath.Glob(filepath.Join(filepath.Dir(f), src)); len(m) == 0 {
					t.Errorf("%s copies %s, which is not there", f, src)
				}
			}
		}
	}
	out, err := exec.Command("git", "ls-files", "--others", "--ignored", "--exclude-standard", "--", "../../content").Output()
	if err != nil {
		return // not a git checkout
	}
	for _, p := range strings.Fields(string(out)) {
		if !strings.Contains(p, "__pycache__") {
			t.Errorf("git ignores %s: nobody else will have it", p)
		}
	}
}
