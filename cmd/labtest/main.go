// Command labtest proves the labs still build and run after a change to a base image, a Dockerfile
// or the engine. For each lab it starts the real engine, waits for every container to come up and
// checks that the flags were planted, then tears the lab down. Once per run it also checks that the
// tools of the attacker box start. It does NOT attack the labs: the exploit paths of the trickiest
// ones are checked separately by scripts/smoke.sh.
//
//	go run ./cmd/labtest                  every lab
//	go run ./cmd/labtest w0 rt pe         only labs whose id starts with one of these
//	go run ./cmd/labtest -rebuild w01     build the images from scratch first (catch a broken base)
//	go run ./cmd/labtest -keep w01        leave the last lab running, to look around
//
// It uses its own containers and a throwaway database, so your progress and your running lab are
// never touched. A lab you are using right now is skipped.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"academy/internal/config"
	"academy/internal/docker"
	"academy/internal/labs"
	"academy/internal/store"
)

func main() {
	rebuild := flag.Bool("rebuild", false, "build the images without cache (and pull fresh bases)")
	keep := flag.Bool("keep", false, "leave the last lab's containers running")
	flag.Parse()
	if err := run(flag.Args(), *rebuild, *keep); err != nil {
		fmt.Fprintln(os.Stderr, "labtest:", err)
		os.Exit(1)
	}
}

func run(want []string, rebuild, keep bool) error {
	cfg := config.Load()
	dk := docker.New(cfg.DockerSock)
	ctx := context.Background()
	if err := dk.Ping(ctx); err != nil {
		return fmt.Errorf("docker not reachable: %w", err)
	}
	dir, err := os.MkdirTemp("", "labtest-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	st, err := store.Open(dir)
	if err != nil {
		return err
	}
	m, err := labs.NewManager(dk, st, cfg.ContentDir, time.Hour)
	if err != nil {
		return err
	}
	if rebuild {
		m.Isolate("--no-cache", "--pull")
	} else {
		m.Isolate()
	}
	defer func() {
		if !keep {
			_ = dk.ContainerRemove(ctx, m.AttackerBox())
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		fmt.Fprintln(os.Stderr, "\nremoving the test containers…")
		for _, l := range m.Labs() {
			_ = m.Destroy(ctx, l.ID)
		}
		_ = dk.ContainerRemove(ctx, m.AttackerBox())
		_ = os.RemoveAll(dir)
		os.Exit(1)
	}()

	var failed, skipped []string
	tested, toolsChecked := 0, false
	for _, l := range m.Labs() {
		if !wanted(l.ID, want) {
			continue
		}
		if used, err := dk.ContainersByLabel(ctx, labs.LabelLab+"="+l.ID); err == nil && anyRunning(used) {
			skipped = append(skipped, l.ID)
			continue
		}
		tested++
		start := time.Now()
		if err := check(ctx, m, l); err != nil {
			failed = append(failed, l.ID)
			fmt.Printf("FAIL %-20s %v\n", l.ID, err)
		} else {
			fmt.Printf("ok   %-20s %3.0fs  %d host(s), %d flag(s)\n", l.ID, time.Since(start).Seconds(), len(l.Hosts), len(l.Flags))
		}
		if !toolsChecked { // the attacker box is the same for every lab
			toolsChecked = true
			if err := checkTools(ctx, dk, m.AttackerBox()); err != nil {
				failed = append(failed, "attacker box")
				fmt.Printf("FAIL %-20s %v\n", "attacker box", err)
			}
		}
		last := keep && l.ID == lastWanted(m.Labs(), want)
		if !last {
			if err := m.Destroy(ctx, l.ID); err != nil {
				return fmt.Errorf("cleaning up %s: %w", l.ID, err)
			}
		}
	}
	fmt.Printf("\n%d labs tested, %d failed", tested, len(failed))
	if len(skipped) > 0 {
		fmt.Printf(", %d in use skipped (%v)", len(skipped), skipped)
	}
	fmt.Println()
	if len(failed) > 0 {
		return fmt.Errorf("failed: %v", failed)
	}
	if tested == 0 {
		return fmt.Errorf("no lab matches %v", want)
	}
	return nil
}

// check starts a lab and confirms every container is running and every flag was planted.
func check(ctx context.Context, m *labs.Manager, l *labs.Lab) error {
	if err := m.Start(l.ID, true, true); err != nil {
		return err
	}
	for {
		op := m.CurrentOp()
		if op.Done && op.Error != "" {
			return fmt.Errorf("start: %s", op.Error)
		} else if op.Done {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	// every flag has a value, so plantFlag ran on a live container for each one
	_, _, _ = m.Solved(l.ID)
	st := m.State(l.ID)
	for _, f := range l.Flags {
		if st.Flags[f.ID] == "" {
			return fmt.Errorf("flag %q was not planted", f.ID)
		}
	}
	return nil
}

// tools are the programs the lessons use. One can be installed and still not start, for example when
// its file asks for a right the attacker box does not have.
var tools = []string{"curl", "dig", "enum4linux-ng", "ffuf", "ftp", "gdb", "gobuster", "hydra", "impacket-secretsdump",
	"john", "kinit", "ldapsearch", "masscan", "nc", "netexec", "nikto", "nmap", "proxychains4", "python3", "rpcclient",
	"smbclient", "socat", "sqlmap", "ssh", "sshpass", "tcpdump", "tshark", "wfuzz", "whatweb"}

func checkTools(ctx context.Context, dk *docker.Client, box string) error {
	script := `for t in "$@"; do timeout 30 sh -c '"$0" --version' "$t" >/dev/null 2>&1 </dev/null; case $? in 126|127) echo "$t";; esac; done`
	out, _, err := dk.Run(ctx, box, append([]string{"sh", "-c", script, "sh"}, tools...), nil)
	if err != nil {
		return err
	}
	if broken := strings.Fields(out); len(broken) > 0 {
		return fmt.Errorf("these tools do not start: %v", broken)
	}
	return nil
}

func wanted(id string, want []string) bool {
	if len(want) == 0 {
		return true
	}
	for _, w := range want {
		if len(id) >= len(w) && id[:len(w)] == w {
			return true
		}
	}
	return false
}

func lastWanted(all []*labs.Lab, want []string) string {
	last := ""
	for _, l := range all {
		if wanted(l.ID, want) {
			last = l.ID
		}
	}
	return last
}

func anyRunning(cs []docker.ContainerSummary) bool {
	for _, c := range cs {
		if c.State == "running" {
			return true
		}
	}
	return false
}
