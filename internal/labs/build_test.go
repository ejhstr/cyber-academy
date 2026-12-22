package labs

import (
	"os"
	"path/filepath"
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
