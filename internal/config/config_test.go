package config

import (
	"os"
	"path/filepath"
	"testing"
)

// The commands (academy url, stop, restore…) must use the port and the folder of the installed service.
func TestFromService(t *testing.T) {
	for _, k := range []string{"ACADEMY_PORT", "ACADEMY_DATA", "ACADEMY_CONTENT", "ACADEMY_IDLE_MINUTES"} {
		t.Setenv(k, "") // so that the test puts back what was there
		os.Unsetenv(k)
	}
	t.Setenv("ACADEMY_IDLE_MINUTES", "5") // chosen in this terminal

	unit := filepath.Join(t.TempDir(), "academy.service")
	// as deploy/install.sh writes it
	if err := os.WriteFile(unit, []byte(`[Service]
Environment="ACADEMY_CONTENT=/home/bob/cyber-academy/content"
# To change a setting run the installer again, for example: ACADEMY_TAILSCALE=1 ./deploy/install.sh
Environment="ACADEMY_PORT=9000"
Environment="ACADEMY_DATA=/srv/my academy"
Environment="ACADEMY_IDLE_MINUTES=90"
ExecStart=/home/bob/.local/bin/academy serve
Environment=GOMEMLIMIT=200MiB
`), 0o600); err != nil {
		t.Fatal(err)
	}
	FromService(unit)
	c := Load()
	if c.Port != 9000 || c.DataDir != "/srv/my academy" || c.ContentDir != "/home/bob/cyber-academy/content" {
		t.Errorf("settings of the service not used: port %d, data %q, content %q", c.Port, c.DataDir, c.ContentDir)
	}
	if c.IdleTimeout.Minutes() != 5 {
		t.Errorf("idle timeout %v: the environment must win", c.IdleTimeout)
	}
	FromService(filepath.Join(t.TempDir(), "none")) // not installed: no error
}
