package labs

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"academy/internal/docker"
	"academy/internal/store"
)

// fakeDocker answers the Docker API on a unix socket, so the engine can be tested without a daemon.
type fakeDocker struct {
	mu       sync.Mutex
	calls    []string
	boxes    map[string]*fakeBox
	attached map[string]bool   // "network container"
	execs    map[string]string // exec id -> container
	exit     map[string]int    // container -> exit code of the commands run in it
	stuck    map[string]bool   // containers that do not stop
	src      string            // fingerprint of every image, so that nothing is built
	built    string            // file with the fingerprint of the attacker image, see fakeBuild
	stdout   int               // bytes printed by every command
	disk     string            // folder of the daemon
}

type fakeBox struct {
	running bool
	src     string // fingerprint of its image
	labels  map[string]string
	capAdd  []string
	capDrop []string
}

func startFake(t *testing.T) (*fakeDocker, *docker.Client) {
	t.Helper()
	f := &fakeDocker{boxes: map[string]*fakeBox{"academy-attacker": {running: true}}, attached: map[string]bool{},
		execs: map[string]string{}, exit: map[string]int{}, stuck: map[string]bool{}}
	sock := filepath.Join(t.TempDir(), "d.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: f}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return f, docker.New(sock)
}

func (f *fakeDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	missing := map[string]string{"message": "no such object"}
	kind, name, action := parts[0], "", ""
	if len(parts) > 1 {
		name = parts[1]
	}
	if len(parts) > 2 {
		action = parts[2]
	}
	switch {
	case kind == "info":
		reply(200, map[string]string{"DockerRootDir": f.disk})
	case kind == "images" && r.Method == "GET":
		src := f.image(r.URL.Path)
		reply(200, map[string]any{"Id": "sha256:" + src, "Config": map[string]any{"Labels": map[string]string{LabelSrc: src}}})
	case kind == "networks" && name == "create":
		reply(201, map[string]string{"Id": "net"})
	case kind == "networks" && action != "":
		var in struct{ Container string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.attached[name+" "+in.Container] = action == "connect"
		reply(200, nil)
	case kind == "networks" && r.Method == "GET":
		reply(200, map[string]string{"Id": "0000000000000000"}) // this computer has no such bridge
	case kind == "containers" && name == "create":
		var in struct {
			Image      string
			Labels     map[string]string
			HostConfig struct{ CapAdd, CapDrop []string }
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.boxes[r.URL.Query().Get("name")] = &fakeBox{src: f.image(in.Image), labels: in.Labels, capAdd: in.HostConfig.CapAdd, capDrop: in.HostConfig.CapDrop}
		reply(201, map[string]string{"Id": "c"})
	case kind == "containers" && name == "json":
		list := []map[string]any{}
		for n, b := range f.boxes {
			if b.running && b.labels[LabelLab] != "" {
				list = append(list, map[string]any{"Id": n, "State": "running", "Labels": b.labels})
			}
		}
		reply(200, list)
	case kind == "containers" && f.boxes[name] == nil:
		reply(404, missing)
	case kind == "containers" && r.Method == "DELETE":
		delete(f.boxes, name)
		reply(204, nil)
	case kind == "containers" && action == "json":
		b := f.boxes[name]
		reply(200, map[string]any{"Id": name, "Image": "sha256:" + b.src, "State": map[string]any{"Running": b.running},
			"Config":     map[string]any{"Labels": map[string]string{LabelSrc: b.src}}, // it has the labels of its image
			"HostConfig": map[string]any{"CapAdd": b.capAdd, "CapDrop": b.capDrop}})
	case kind == "containers" && action == "exec":
		id := fmt.Sprintf("e%d", len(f.execs))
		f.execs[id] = name
		reply(201, map[string]string{"Id": id})
	case kind == "containers" && action == "stop" && f.stuck[name]:
		reply(500, map[string]string{"message": "cannot stop"})
	case kind == "containers" && (action == "start" || action == "stop"):
		f.boxes[name].running = action == "start"
		reply(204, nil)
	case kind == "exec" && action == "json":
		reply(200, map[string]any{"Running": false, "ExitCode": f.exit[f.execs[name]]})
	case kind == "exec" && action == "start":
		f.stream(w)
	default:
		reply(200, nil)
	}
}

// image returns the fingerprint of an image, which here is its ID too.
func (f *fakeDocker) image(name string) string {
	if b, err := os.ReadFile(f.built); err == nil && strings.Contains(name, "attacker") {
		return string(b)
	}
	return f.src
}

// fakeBuild puts a docker command in the PATH. It runs the script, and if that goes well the image of
// the attacker box has the fingerprint given to the build. Before, it has the one of an older version.
func (f *fakeDocker) fakeBuild(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	f.built = filepath.Join(bin, "fingerprint")
	write(t, f.built, "old")
	write(t, filepath.Join(bin, "docker"), `#!/bin/sh
case "$*" in *`+AttackerImage+`*) ;; *) exit 0;; esac
`+script+`
for a; do case "$a" in `+LabelSrc+`=*) printf %s "${a#*=}" > `+f.built+`;; esac; done
`)
	if err := os.Chmod(filepath.Join(bin, "docker"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

// stream answers a command like the daemon does and prints f.stdout bytes.
func (f *fakeDocker) stream(w http.ResponseWriter) {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	_, _ = fmt.Fprint(conn, "HTTP/1.1 101 UPGRADED\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
	const size = 32 << 10
	frame := make([]byte, 8+size)
	frame[0] = 1 // stdout
	binary.BigEndian.PutUint32(frame[4:8], size)
	for sent := 0; sent < f.stdout; sent += size {
		if _, err := conn.Write(frame); err != nil {
			return
		}
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func labYAML(id string, n int, more string) string {
	return fmt.Sprintf(`id: %s
level: base
networks:
  - {name: lan, subnet: 10.99.%d.0/24, attacker: true}
hosts:
  - {name: box, build: box, mem_mb: 32, ips: {lan: 10.99.%d.10}}
flags:
  - {id: f, host: box, path: /flag, points: 1}
%s`, id, n, n, more)
}

// testEngine is a manager with two small labs, t-a and t-b, whose images are up to date.
func testEngine(t *testing.T, more string) (*Manager, *fakeDocker) {
	t.Helper()
	f, dk := startFake(t)
	dir := t.TempDir()
	for i, id := range []string{"t-a", "t-b"} {
		write(t, filepath.Join(dir, "labs", id, "lab.yaml"), labYAML(id, i+1, more))
		write(t, filepath.Join(dir, "labs", id, "box", "Dockerfile"), "FROM scratch\n")
	}
	src, err := hashDir(filepath.Join(dir, "labs", "t-a", "box"))
	if err != nil {
		t.Fatal(err)
	}
	f.src = src
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DB.Close() })
	m, err := NewManager(dk, st, dir, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return m, f
}

// wait returns the error of the operation that is going on, once it is over.
func wait(m *Manager) string {
	for !m.CurrentOp().Done {
		time.Sleep(5 * time.Millisecond)
	}
	return m.CurrentOp().Error
}

func (f *fakeDocker) running(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.boxes[name] != nil && f.boxes[name].running
}

// A lab that fails to start must not go on running unseen, next to the one started after it.
func TestFailedStartIsCleanedUp(t *testing.T) {
	plantPause = time.Millisecond
	m, f := testEngine(t, "")
	f.exit["academy-t-a-box"] = 1 // the shell of a broken image
	if err := m.Start("t-a", false, true); err != nil {
		t.Fatal(err)
	}
	if wait(m) == "" {
		t.Fatal("the start should have failed")
	}
	if f.running("academy-t-a-box") {
		t.Error("the lab still runs after a failed start")
	}
	if f.attached["academy-t-a-lan academy-attacker"] {
		t.Error("the attacker box is still on the network of the lab")
	}
	f.exit["academy-t-a-box"] = 0 // repaired: the next start plants the flags
	if err := m.Start("t-a", false, true); err != nil {
		t.Fatal(err)
	}
	if msg := wait(m); msg != "" {
		t.Fatal(msg)
	}
	if st := m.State("t-a"); st.Status != "running" || st.Flags["f"] == "" {
		t.Errorf("state after the second start: %+v", st)
	}
}

// After a crash the containers of a lab may run while its state says otherwise.
func TestStrayContainersAreStopped(t *testing.T) {
	m, f := testEngine(t, "")
	f.boxes["academy-t-a-box"] = &fakeBox{running: true, labels: map[string]string{LabelLab: "t-a"}}
	f.boxes["academy-gone-box"] = &fakeBox{running: true, labels: map[string]string{LabelLab: "gone"}}
	m.ReconcileOnBoot(context.Background())
	if f.running("academy-t-a-box") || f.running("academy-gone-box") {
		t.Error("containers of labs that are not running were left on")
	}
	if !f.running("academy-attacker") {
		t.Error("the attacker box is not a stray")
	}
}

// If a container does not stop, the lab is not paused: the idle watcher must try again.
func TestStopThatFails(t *testing.T) {
	m, f := testEngine(t, "")
	if err := m.Start("t-a", false, true); err != nil {
		t.Fatal(err)
	}
	if msg := wait(m); msg != "" {
		t.Fatal(msg)
	}
	f.stuck["academy-t-a-box"] = true
	if err := m.Stop("t-a"); err != nil {
		t.Fatal(err)
	}
	if wait(m) == "" || m.State("t-a").Status != "running" {
		t.Errorf("state %q, want running with an error", m.State("t-a").Status)
	}
}

// Docker sets no limit on what a lab writes: the engine watches the free space instead.
func TestFullDisk(t *testing.T) {
	const full = "/proc" // a file system without free space
	m, f := testEngine(t, "")
	start := func() string {
		if err := m.Start("t-a", false, true); err != nil {
			t.Fatal(err)
		}
		return wait(m)
	}
	f.disk = full
	if msg := start(); msg != errDiskLow.Error() || f.running("academy-t-a-box") {
		t.Errorf("start on a full disk: %q", msg)
	}
	f.disk = t.TempDir()
	if msg := start(); msg != "" {
		t.Skip("this computer has less than 1 GB free: ", msg)
	}
	m.idleCheck(context.Background())
	if !f.running("academy-t-a-box") {
		t.Error("paused although there is space")
	}
	f.disk = full
	m.idleCheck(context.Background())
	if f.running("academy-t-a-box") || m.State("t-a").Status != "paused" || wait(m) != errDiskLow.Error() {
		t.Errorf("the lab goes on writing on a full disk (%s, %q)", m.State("t-a").Status, wait(m))
	}
}

func TestResetKeepsTheExamClock(t *testing.T) {
	m, _ := testEngine(t, "exam: true\ntime_limit_min: 60\n")
	if err := m.Start("t-a", false, true); err != nil {
		t.Fatal(err)
	}
	if msg := wait(m); msg != "" {
		t.Fatal(msg)
	}
	ago := time.Now().Add(-45 * time.Minute).UTC().Format(time.RFC3339)
	if err := m.update("t-a", func(s *State) { s.RunSince = ago }); err != nil {
		t.Fatal(err)
	}
	if err := m.Reset("t-a", false); err != nil {
		t.Fatal(err)
	}
	if msg := wait(m); msg != "" {
		t.Fatal(msg)
	}
	l, _ := m.Lab("t-a")
	if left := m.TimeLeft(l); left > 15*60 {
		t.Errorf("a reset after 45 of 60 minutes leaves %d minutes", left/60)
	}
}

// A pause that overlaps with a surrender or a hint must not undo it.
func TestStateHasOneWriterAtATime(t *testing.T) {
	m, _ := testEngine(t, "")
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); _ = m.update("t-a", func(s *State) { s.HintsUnlocked++ }) }()
		go func() { defer wg.Done(); m.setStatus("t-a", "paused") }()
	}
	if err := m.Surrender("t-a"); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if s := m.State("t-a"); s.HintsUnlocked != 40 || s.Surrendered == "" {
		t.Errorf("lost updates: %d hints of 40, surrendered %q", s.HintsUnlocked, s.Surrendered)
	}
}

// A box made by an older version has more rights than it needs, and they cannot be taken away.
func TestOldAttackerBoxIsReplaced(t *testing.T) {
	m, f := testEngine(t, "")
	write(t, filepath.Join(m.contentDir, "images", "attacker", "Dockerfile"), "FROM scratch\n")
	f.src, _ = hashDir(filepath.Join(m.contentDir, "images", "attacker"))
	f.boxes["academy-attacker"] = &fakeBox{src: f.src, capAdd: []string{"CAP_NET_ADMIN"}}
	if err := m.EnsureAttacker(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b := f.boxes["academy-attacker"]; b == nil || !b.running || len(b.capAdd) > 0 {
		t.Errorf("attacker box: %+v", b)
	}
}

// An update that changes the attacker box reaches one that is on too, when a lab starts. If the new
// image cannot be built, or there is nothing new, the box and its terminals stay.
func TestUpdateReachesABoxThatIsOn(t *testing.T) {
	defer func(d time.Duration) { attackerUpdate = d }(attackerUpdate)
	for _, c := range []struct {
		name, build string
		limit       time.Duration
		old, want   bool // is the box from before the update, must it be replaced
	}{
		{"updated", "", time.Minute, true, true},
		{"no network", "exit 1", time.Minute, true, false},
		{"too slow", "exec sleep 30", 300 * time.Millisecond, true, false},
		{"nothing new", "exit 1", time.Minute, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			attackerUpdate = c.limit
			m, f := testEngine(t, "")
			f.fakeBuild(t, c.build)
			dir := filepath.Join(m.contentDir, "images", "attacker")
			write(t, filepath.Join(dir, "Dockerfile"), "FROM scratch\n")
			if !c.old {
				src, _ := hashDir(dir)
				write(t, f.built, src)
			}
			box := &fakeBox{running: true, src: f.image(AttackerImage)}
			f.boxes["academy-attacker"] = box
			begin := time.Now()
			if err := m.Start("t-a", false, true); err != nil {
				t.Fatal(err)
			}
			if msg := wait(m); msg != "" {
				t.Fatal(msg)
			}
			if d := time.Since(begin); d > 20*time.Second {
				t.Errorf("the lab started after %v", d)
			}
			if got := f.boxes["academy-attacker"] != box; got != c.want {
				t.Errorf("replaced: %v, want %v", got, c.want)
			}
			if stopped := slices.Contains(f.calls, "POST /containers/academy-attacker/stop"); stopped != c.want {
				t.Errorf("its terminals were closed: %v, want %v", stopped, c.want)
			}
			if !f.running("academy-attacker") || !f.attached["academy-t-a-lan academy-attacker"] {
				t.Error("the attacker box does not work in the lab")
			}
			box1, img := slices.Index(f.calls, "DELETE /containers/academy-attacker"), slices.Index(f.calls, "DELETE /images/sha256:old")
			if c.want && (box1 < 0 || img < box1) || !c.want && img >= 0 {
				t.Errorf("the old box goes at call %d, its image at %d", box1, img)
			}
		})
	}
}

// Building the new image can take 20 minutes. Meanwhile the old box works, and whoever comes back to a
// terminal finds their programs: opening one never replaces the box.
func TestTerminalsWorkDuringAnUpdate(t *testing.T) {
	m, f := testEngine(t, "")
	dir := t.TempDir()
	f.fakeBuild(t, "touch "+dir+"/begun; for i in $(seq 500); do [ -e "+dir+"/go ] && break; sleep 0.02; done")
	write(t, filepath.Join(m.contentDir, "images", "attacker", "Dockerfile"), "FROM scratch\n")
	box := &fakeBox{running: true, src: "old"}
	f.boxes["academy-attacker"] = box
	terminal := func(when string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := m.EnsureAttacker(ctx); err != nil {
			t.Errorf("%s: %v", when, err)
		}
		if f.mu.Lock(); f.boxes["academy-attacker"] != box || !box.running {
			t.Errorf("%s: the box was replaced", when)
		}
		f.mu.Unlock()
	}
	terminal("before a lab")
	if err := m.Start("t-a", false, true); err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, "begun")); err == nil {
			break
		} else if i == 500 {
			t.Fatal("the new image is not being built")
		}
		time.Sleep(10 * time.Millisecond)
	}
	terminal("during the build")
	write(t, filepath.Join(dir, "go"), "")
	if msg := wait(m); msg != "" {
		t.Fatal(msg)
	}
	if f.boxes["academy-attacker"] == box {
		t.Error("the old box is still there")
	}
}

// The tester builds every image from scratch, but the attacker box only once: it takes 20 minutes.
func TestTesterBuildsTheAttackerBoxOnce(t *testing.T) {
	m, f := testEngine(t, "")
	log := filepath.Join(t.TempDir(), "builds")
	f.fakeBuild(t, "echo build >> "+log)
	write(t, filepath.Join(m.contentDir, "images", "attacker", "Dockerfile"), "FROM scratch\n")
	m.Isolate("--no-cache")
	for _, id := range []string{"t-a", "t-b"} {
		if err := m.Start(id, true, true); err != nil {
			t.Fatal(err)
		}
		if msg := wait(m); msg != "" {
			t.Fatal(msg)
		}
	}
	if b, _ := os.ReadFile(log); string(b) != "build\n" {
		t.Errorf("builds of the attacker box for two labs: %q", b)
	}
}

// A lab container made by a version that did not drop MKNOD is rebuilt on start.
func TestOldLabContainerIsRebuilt(t *testing.T) {
	m, f := testEngine(t, "")
	f.boxes["academy-t-a-box"] = &fakeBox{labels: map[string]string{LabelLab: "t-a"}} // no CapDrop: an old box
	if err := m.Start("t-a", false, true); err != nil {
		t.Fatal(err)
	}
	if msg := wait(m); msg != "" {
		t.Fatal(msg)
	}
	if b := f.boxes["academy-t-a-box"]; b == nil || !slices.Contains(b.capDrop, "MKNOD") {
		t.Errorf("the old lab container was not rebuilt with MKNOD dropped: %+v", b)
	}
}

// What a lab image prints is under the control of whoever wrote it.
func TestCommandOutputIsLimited(t *testing.T) {
	f, dk := startFake(t)
	f.stdout = 16 << 20
	out, _, err := dk.Run(context.Background(), "academy-attacker", []string{"true"}, nil)
	if err == nil || len(out) > 64<<10 {
		t.Errorf("kept %d bytes, error %v", len(out), err)
	}
}

// The build steps of a lab give away accounts, passwords and weak spots.
func TestBuildLogKeepsTheSecretsOfALab(t *testing.T) {
	m, _ := testEngine(t, "")
	bin := t.TempDir()
	write(t, filepath.Join(bin, "docker"), `#!/bin/sh
echo '#6 [2/3] RUN useradd bob && echo "bob:hunter2" | chpasswd'
echo '#6 0.12 adding user bob with password hunter2'
echo 'ERROR: failed to solve: process "/bin/sh -c echo \"bob:hunter2\" | chpasswd" did not complete successfully: exit code: 1'
exit 1
`)
	if err := os.Chmod(filepath.Join(bin, "docker"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if _, err := m.begin("t-a", "start"); err != nil {
		t.Fatal(err)
	}
	m.finish(m.docker(context.Background(), true, "build", "."))
	op := m.CurrentOp()
	all := strings.Join(op.Log, "\n") + op.Error
	if strings.Contains(all, "hunter2") || strings.Contains(all, "bob") {
		t.Errorf("the page shows the secrets of the lab:\n%s", all)
	}
	if !strings.Contains(all, "[2/3] RUN") || !strings.Contains(op.Error, "did not complete successfully: exit code: 1") {
		t.Errorf("the page does not say what happened:\n%s", all)
	}
}

// Lab definitions are content: they cannot reach outside their folder or ask for privileges.
func TestLabStaysInItsFolder(t *testing.T) {
	load := func(prepare func(labDir string)) error {
		root := t.TempDir()
		dir := filepath.Join(root, "content", "labs", "t-a")
		write(t, filepath.Join(root, "Dockerfile"), "FROM scratch\nCOPY secret /\n")
		write(t, filepath.Join(dir, "lab.yaml"), labYAML("t-a", 1, ""))
		prepare(dir)
		_, _, err := LoadContent(filepath.Join(root, "content"))
		return err
	}
	box := func(dir string) { write(t, filepath.Join(dir, "box", "Dockerfile"), "FROM scratch\n") }
	cases := []struct {
		name    string
		prepare func(string)
		want    string
	}{
		{"ok", box, ""},
		{"no folder", func(string) {}, "build folder"},
		{"link to outside", func(dir string) { _ = os.Symlink("../../..", filepath.Join(dir, "box")) }, "must stay inside"},
		{"path to outside", func(dir string) {
			write(t, filepath.Join(dir, "lab.yaml"), strings.Replace(labYAML("t-a", 1, ""), "build: box", "build: ../../..", 1))
		}, "must stay inside"},
		{"privileged", func(dir string) {
			box(dir)
			write(t, filepath.Join(dir, "lab.yaml"), strings.Replace(labYAML("t-a", 1, ""), "mem_mb: 32", "privileged: true", 1))
		}, "privileged not found"},
		{"container of another lab", func(dir string) { // t-a + b-box = t-a-b + box
			box(dir)
			write(t, filepath.Join(dir, "lab.yaml"), strings.NewReplacer("name: box", "name: b-box", "host: box", "host: b-box").Replace(labYAML("t-a", 1, "")))
			other := filepath.Join(filepath.Dir(dir), "t-a-b")
			box(other)
			write(t, filepath.Join(other, "lab.yaml"), labYAML("t-a-b", 2, ""))
		}, "already the name"},
	}
	for _, c := range cases {
		err := load(c.prepare)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
}
