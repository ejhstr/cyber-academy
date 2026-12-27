// Package config loads runtime settings from environment variables with sane defaults.
package config

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DataDir       string        // SQLite DB, backups, cache
	ContentDir    string        // labs, paths, CWE cards
	Port          int           // HTTP port (bound to localhost; also the Tailscale IP when TailscaleBind)
	DockerSock    string        // Docker Engine API unix socket
	IdleTimeout   time.Duration // auto-pause a running lab after this much inactivity
	NewsEvery     time.Duration // news refresh interval
	Version       string        // set by main, shown in the UI and in bug reports
	TailscaleBind bool          // also bind to the Tailscale IP, for the owner's devices (ACADEMY_TAILSCALE=1; off by default)
	TailscaleAll  bool          // let in every device of the tailnet (ACADEMY_TAILSCALE=all)
}

func Load() Config {
	home, _ := os.UserHomeDir()
	all := strings.EqualFold(os.Getenv("ACADEMY_TAILSCALE"), "all")
	return Config{
		DataDir:       env("ACADEMY_DATA", filepath.Join(home, ".local", "share", "academy")),
		ContentDir:    env("ACADEMY_CONTENT", defaultContent()),
		Port:          envInt("ACADEMY_PORT", 8787),
		DockerSock:    env("ACADEMY_DOCKER_SOCK", "/var/run/docker.sock"),
		IdleTimeout:   time.Duration(envInt("ACADEMY_IDLE_MINUTES", 60)) * time.Minute,
		NewsEvery:     time.Duration(envInt("ACADEMY_NEWS_HOURS", 6)) * time.Hour,
		TailscaleBind: all || envBool("ACADEMY_TAILSCALE", false),
		TailscaleAll:  all,
	}
}

var serviceEnv = regexp.MustCompile(`(?m)^Environment="(ACADEMY_[A-Z_]+)=(.*)"$`)

// FromService takes the settings of the installed service from its unit file, where deploy/install.sh
// writes them: a terminal does not have them, and a command would look for the academy on the default
// port or in the default folder. What the environment says wins. Call it before Load.
func FromService(unitFile string) {
	b, err := os.ReadFile(unitFile)
	if err != nil {
		return // not installed
	}
	for _, m := range serviceEnv.FindAllStringSubmatch(string(b), -1) {
		if _, set := os.LookupEnv(m[1]); !set {
			os.Setenv(m[1], m[2])
		}
	}
}

// defaultContent looks for ./content, then <exe dir>/content, then <exe dir>/../content.
func defaultContent() string {
	candidates := []string{"content"}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(dir, "content"), filepath.Join(dir, "..", "content"))
	}
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "paths.yaml")); err == nil && !st.IsDir() {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}
	abs, _ := filepath.Abs("content")
	return abs
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envBool(k string, def bool) bool {
	switch strings.ToLower(os.Getenv(k)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}
