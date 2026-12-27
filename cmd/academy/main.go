// Command academy runs the Cyber Academy server and offers a tiny control CLI.
//
//	academy serve     run the server in the foreground
//	academy start     start the background service (systemd --user)
//	academy stop      stop the background service and pause the running lab
//	academy restart   restart the service
//	academy restore   put a backup in the place of the database
//	academy status    show service + platform status
//	academy logs      follow the service log
//	academy url       print the URLs to open
//	academy version   print the version
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"

	"academy/internal/config"
	"academy/internal/docker"
	"academy/internal/labs"
	"academy/internal/news"
	"academy/internal/placement"
	"academy/internal/server"
	"academy/internal/store"
	"academy/web"
)

const unit = "academy.service"

// version is set at build time (see the Makefile).
var version = "dev"

const usage = "academy [serve|start|stop|restart|restore FILE|status|logs|url|version]"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if home, err := os.UserHomeDir(); err == nil && cmd != "serve" { // the server gets them from systemd
		config.FromService(filepath.Join(home, ".config", "systemd", "user", unit))
	}
	cfg := config.Load()
	cfg.Version = version
	switch cmd {
	case "serve":
		if err := serve(cfg); err != nil {
			log.Fatal(err)
		}
	case "start", "stop", "restart":
		if cmd == "stop" {
			pauseRunning(cfg)
		}
		systemctl(cmd)
		if cmd != "stop" {
			time.Sleep(1500 * time.Millisecond)
			printURLs(cfg)
		}
	case "restore":
		if len(os.Args) != 3 {
			fmt.Fprintf(os.Stderr, "usage: academy restore FILE\nThe backups are in %s\n", filepath.Join(cfg.DataDir, "backups"))
			os.Exit(2)
		}
		if err := restore(cfg, os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "not restored:", err)
			os.Exit(1)
		}
	case "status":
		status(cfg)
	case "logs":
		c := exec.Command("journalctl", "--user", "-u", unit, "-f", "-n", "50")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		_ = c.Run()
	case "url":
		printURLs(cfg)
	case "version", "-v", "--version":
		fmt.Println("academy", version)
	case "help", "-h", "--help":
		fmt.Println("usage: " + usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\nusage: %s\n", cmd, usage)
		os.Exit(2)
	}
}

func serve(cfg config.Config) error {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("academy: ")
	syscall.Umask(0o077) // the files we create are for our user only
	// the port comes first: whoever has it is the only academy that touches the database and the labs
	local, err := server.Listen(cfg.Port)
	if err != nil {
		return err
	}
	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	dk := docker.New(cfg.DockerSock)
	lm, err := labs.NewManager(dk, st, cfg.ContentDir, cfg.IdleTimeout)
	if err != nil {
		return fmt.Errorf("content: %w", err)
	}
	ns, err := news.NewService(st, cfg.ContentDir, cfg.NewsEvery)
	if err != nil {
		return fmt.Errorf("cwe cards: %w", err)
	}
	pl, err := placement.Load(st, cfg.ContentDir)
	if err != nil {
		return fmt.Errorf("placement: %w", err)
	}
	log.Printf("content %s: %d labs, %d guides, %d decks, %d cert exams, %d CWE cards, %d placement questions", cfg.ContentDir, len(lm.Labs()), len(lm.Guides()), len(lm.Decks()), len(lm.Exams()), ns.CardCount(), pl.Count())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := dk.Ping(ctx); err != nil {
		log.Printf("WARNING: Docker not reachable (%v). Labs will not start: run deploy/install.sh again, it lists what is missing.", err)
	} else {
		lm.ReconcileOnBoot(ctx)
	}
	go lm.RunIdleWatcher(ctx)
	go ns.Run(ctx)
	go func() {
		st.BackupDaily()
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				st.BackupDaily()
			}
		}
	}()
	return server.New(cfg, st, dk, lm, ns, pl, web.FS()).Serve(ctx, local)
}

// restore replaces the database with a backup. It stops the service for as long as it takes.
func restore(cfg config.Config, file string) error {
	if exec.Command("systemctl", "--user", "is-active", "--quiet", unit).Run() == nil {
		pauseRunning(cfg)
		systemctl("stop")
		defer systemctl("start")
	}
	port, err := server.Listen(cfg.Port)
	if err != nil {
		return fmt.Errorf("another academy is running, stop it first (%w)", err)
	}
	defer func() {
		for _, ln := range port {
			_ = ln.Close()
		}
	}()
	syscall.Umask(0o077)
	old, err := store.Restore(cfg.DataDir, file)
	if err != nil {
		return err
	}
	fmt.Printf("restored into %s\nto undo it: academy restore %s\n", cfg.DataDir, old)
	return nil
}

func systemctl(action string) {
	c := exec.Command("systemctl", "--user", action, unit)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "systemctl --user %s %s failed: %v\nIs the service installed? Run ./deploy/install.sh\n", action, unit, err)
		os.Exit(1)
	}
}

func apiGet(cfg config.Config, path string, out any) error {
	cl := &http.Client{Timeout: 3 * time.Second}
	resp, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d%s", cfg.Port, path))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(out)
}

// pauseRunning asks the server to pause the active lab before the service stops, freeing RAM.
func pauseRunning(cfg config.Config) {
	var st struct {
		RunningLab string `json:"running_lab"`
	}
	if apiGet(cfg, "/api/status", &st) != nil || st.RunningLab == "" {
		return
	}
	fmt.Printf("pausing lab %s…\n", printable(st.RunningLab))
	cl := &http.Client{Timeout: 5 * time.Second}
	resp, err := cl.Post(fmt.Sprintf("http://127.0.0.1:%d/api/labs/%s/stop", cfg.Port, st.RunningLab), "application/json", nil)
	if err == nil {
		resp.Body.Close()
		for i := 0; i < 30; i++ {
			var s2 struct {
				RunningLab string `json:"running_lab"`
			}
			if apiGet(cfg, "/api/status", &s2) != nil || s2.RunningLab == "" {
				break
			}
			time.Sleep(time.Second)
		}
	}
}

func status(cfg config.Config) {
	out, _ := exec.Command("systemctl", "--user", "is-active", unit).Output()
	fmt.Printf("service:     %s", out)
	var st struct {
		Docker     bool   `json:"docker"`
		MemFree    int    `json:"mem_free_mb"`
		MemTotal   int    `json:"mem_total_mb"`
		RunningLab string `json:"running_lab"`
		Points     int    `json:"points"`
		Rank       struct {
			Name map[string]string `json:"name"`
		} `json:"rank"`
		Tail string `json:"tailscale_ip"`
	}
	if err := apiGet(cfg, "/api/status", &st); err != nil {
		fmt.Printf("server:      not reachable on port %d (%v)\n", cfg.Port, err)
		return
	}
	lab := st.RunningLab
	if lab == "" {
		lab = "-"
	}
	fmt.Printf("docker:      %v\nmemory:      %d / %d MB free\nactive lab:  %s\nrank:        %s (%d pts)\n",
		st.Docker, st.MemFree, st.MemTotal, printable(lab), printable(st.Rank.Name[cliLang()]), st.Points)
	printURLs(cfg)
}

// printable drops control characters: when the service is off, somebody else may answer on its port.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// cliLang follows the terminal locale, like the UI follows the browser.
func cliLang() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			if strings.HasPrefix(v, "it") {
				return "it"
			}
			break
		}
	}
	return "en"
}

func printURLs(cfg config.Config) {
	fmt.Printf("local:       http://localhost:%d\n", cfg.Port)
	var st struct {
		Tail string `json:"tailscale_ip"`
	}
	if apiGet(cfg, "/api/status", &st) == nil && st.Tail != "" {
		fmt.Printf("tailscale:   http://%s:%d\n", printable(st.Tail), cfg.Port)
	}
}
