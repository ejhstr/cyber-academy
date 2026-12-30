// Package labs runs lab scenarios as Docker containers on isolated networks.
package labs

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"academy/internal/docker"
	"academy/internal/store"
)

const (
	AttackerImage = "academy/attacker:latest"
	HomeNet       = "academy-home"
	HomeSubnet    = "10.66.0.0/24"
	HomeIP        = "10.66.0.10"
	LabelLab      = "academy.lab"
	LabelSrc      = "academy.src" // on images: hash of the folder they were built from

	userPrefix   = "academy"
	testerPrefix = "academytest"

	// Most processes and threads a container may have, so that a fork bomb stays in its lab.
	hostPids     = 512
	attackerPids = 1024
)

var (
	ErrBusy       = errors.New("busy")
	ErrUnknownLab = errors.New("unknown lab")
)

type ErrOtherRunning struct{ ID string }

func (e ErrOtherRunning) Error() string { return "another lab is running: " + e.ID }

type ErrLowMemory struct{ NeedMB, FreeMB int }

func (e ErrLowMemory) Error() string {
	return fmt.Sprintf("not enough memory: need ~%d MB, available %d MB", e.NeedMB, e.FreeMB)
}

// Operation is a long-running start/reset/build job, polled by the UI.
type Operation struct {
	LabID   string    `json:"lab_id"`
	Kind    string    `json:"kind"`
	Stage   string    `json:"stage"`
	Log     []string  `json:"log"`
	Done    bool      `json:"done"`
	Error   string    `json:"error,omitempty"`
	Started time.Time `json:"started"`
}

type Manager struct {
	dk          *docker.Client
	st          *store.Store
	contentDir  string
	idleTimeout time.Duration

	mu       sync.Mutex
	paths    []Path
	labs     map[string]*Lab
	guides   []*Guide
	decks    []*Deck
	exams    []*Exam
	examMu   sync.Mutex // serialises read-modify-write of exam attempts
	stateMu  sync.Mutex // the same for the state of the labs, see update
	op       *Operation
	activity map[string]time.Time
	termOpen int

	attacker  chan struct{} // held while the attacker box is being built or started
	prefix    string        // of container names, see Isolate
	buildArgs []string      // extra arguments for docker build
}

func NewManager(dk *docker.Client, st *store.Store, contentDir string, idle time.Duration) (*Manager, error) {
	m := &Manager{dk: dk, st: st, contentDir: contentDir, idleTimeout: idle, activity: map[string]time.Time{},
		attacker: make(chan struct{}, 1), prefix: userPrefix}
	if err := m.Reload(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) Reload() error {
	paths, labs, err := LoadContent(m.contentDir)
	if err != nil {
		return err
	}
	guides, err := LoadGuides(m.contentDir)
	if err != nil {
		return err
	}
	decks, err := LoadDecks(m.contentDir)
	if err != nil {
		return err
	}
	exams, err := LoadExams(m.contentDir)
	if err != nil {
		return err
	}
	ids := map[string]bool{}
	for _, g := range guides {
		ids[g.ID] = true
	}
	for _, l := range labs {
		for _, g := range l.Guides {
			if !ids[g] {
				return fmt.Errorf("lab %s: unknown guide %q", l.ID, g)
			}
		}
	}
	if err := validateExamRefs(exams, labs, decks, guides); err != nil {
		return err
	}
	m.mu.Lock()
	m.paths, m.labs, m.guides, m.decks, m.exams = paths, labs, guides, decks, exams
	m.mu.Unlock()
	return nil
}

// Decks returns every Flash deck in display order.
func (m *Manager) Decks() []*Deck {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.decks
}

// Deck returns one Flash deck by id.
func (m *Manager) Deck(id string) (*Deck, bool) {
	for _, d := range m.Decks() {
		if d.ID == id {
			return d, true
		}
	}
	return nil, false
}

// deckLabID namespaces a deck in the shared points ledger so a deck id can never
// collide with a lab id (both live in the lab_id column).
func deckLabID(id string) string { return "deck:" + id }

// DeckSolved returns which quiz questions of a deck have already scored, and the
// total points earned from it. Used to show prior progress and to keep the test
// awarding each question only once.
func (m *Manager) DeckSolved(id string) (correct map[string]bool, earned int) {
	correct = map[string]bool{}
	rows, err := m.st.DB.Query(`SELECT ref, delta FROM points WHERE lab_id=? AND kind='quiz'`, deckLabID(id))
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var ref string
		var d int
		if rows.Scan(&ref, &d) == nil {
			correct[ref] = true
			earned += d
		}
	}
	return
}

// DeckAnswer is the result of answering one quiz question. CorrectIndex, Why and
// WhyOpt are the teaching feedback revealed only after the user has committed.
type DeckAnswer struct {
	Correct      bool   `json:"correct"`
	CorrectIndex int    `json:"correct_index"`
	Points       int    `json:"points"`
	Already      bool   `json:"already"`
	Why          I18n   `json:"why,omitempty"`
	WhyOpt       []I18n `json:"why_opt,omitempty"`
}

// AnswerDeck grades one multiple-choice answer. A first correct answer awards the
// deck's per-question points (once, via the ledger's unique index); replays and
// wrong answers award nothing. The explanation is always returned so a wrong pick
// still teaches.
func (m *Manager) AnswerDeck(id, qid string, choice int) (DeckAnswer, error) {
	d, ok := m.Deck(id)
	if !ok {
		return DeckAnswer{}, ErrUnknownLab
	}
	for i := range d.Quiz {
		q := &d.Quiz[i]
		if q.ID != qid {
			continue
		}
		res := DeckAnswer{CorrectIndex: q.Correct, Why: q.Why, WhyOpt: q.WhyOpt}
		if choice != q.Correct {
			return res, nil
		}
		res.Correct = true
		pts := d.PointsPer()
		r, err := m.st.DB.Exec(`INSERT OR IGNORE INTO points(at,lab_id,kind,ref,delta,area) VALUES(?,?,?,?,?,?)`,
			store.Now(), deckLabID(id), "quiz", qid, pts, d.Area)
		if err != nil {
			return res, nil
		}
		if n, _ := r.RowsAffected(); n == 0 {
			res.Already = true
			return res, nil
		}
		res.Points = pts
		// activity feed: no lab_id (it isn't a lab), deck id kept in detail
		m.st.Log("deck_quiz_ok", "", id)
		return res, nil
	}
	return DeckAnswer{}, fmt.Errorf("unknown question")
}

// Guides returns all study guides in display order.
func (m *Manager) Guides() []*Guide {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.guides
}

// Guide returns one guide by id.
func (m *Manager) Guide(id string) (*Guide, bool) {
	for _, g := range m.Guides() {
		if g.ID == id {
			return g, true
		}
	}
	return nil, false
}

func (m *Manager) Paths() []Path {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.paths
}

func (m *Manager) Lab(id string) (*Lab, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.labs[id]
	return l, ok
}

func (m *Manager) Labs() []*Lab {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Lab, 0, len(m.labs))
	for _, l := range m.labs {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if LevelIndex(a.Level) != LevelIndex(b.Level) {
			return LevelIndex(a.Level) < LevelIndex(b.Level)
		}
		if a.Order != b.Order {
			return a.Order < b.Order
		}
		return a.ID < b.ID
	})
	return out
}

func (m *Manager) CurrentOp() *Operation {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.op == nil {
		return nil
	}
	cp := *m.op
	cp.Log = append([]string(nil), m.op.Log...)
	return &cp
}

func (m *Manager) logf(format string, a ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.op == nil {
		return
	}
	line := fmt.Sprintf(format, a...)
	m.op.Log = append(m.op.Log, line)
	if len(m.op.Log) > 300 {
		m.op.Log = m.op.Log[len(m.op.Log)-300:]
	}
}

func (m *Manager) stage(s string) {
	m.mu.Lock()
	if m.op != nil {
		m.op.Stage = s
	}
	m.mu.Unlock()
	m.logf("» %s", s)
}

// Touch records user activity on a lab (resets the idle timer).
func (m *Manager) Touch(labID string) {
	m.mu.Lock()
	m.activity[labID] = time.Now()
	m.mu.Unlock()
}

func (m *Manager) TerminalOpened() { m.mu.Lock(); m.termOpen++; m.mu.Unlock() }
func (m *Manager) TerminalClosed() { m.mu.Lock(); m.termOpen--; m.mu.Unlock() }

// ---- state ----

type State struct {
	Status        string            `json:"status"` // stopped | running | paused
	Flags         map[string]string `json:"-"`
	StartedAt     string            `json:"started_at,omitempty"`
	LastActivity  string            `json:"last_activity,omitempty"`
	Resets        int               `json:"resets"`
	HintsUnlocked int               `json:"hints_unlocked"`
	RunSince      string            `json:"-"`
	Elapsed       int               `json:"-"` // seconds run before RunSince
	Surrendered   string            `json:"surrendered,omitempty"`
}

// ElapsedNow returns the total running seconds (exam clock: stops while paused).
func (s State) ElapsedNow() int {
	e := s.Elapsed
	if s.Status == "running" && s.RunSince != "" {
		if t, err := time.Parse(time.RFC3339, s.RunSince); err == nil {
			e += int(time.Since(t).Seconds())
		}
	}
	return e
}

func (m *Manager) State(labID string) State {
	s := State{Status: "stopped", Flags: map[string]string{}}
	var flags string
	var started, last, runSince, surr sql.NullString
	err := m.st.DB.QueryRow(`SELECT status, flags, started_at, last_activity, resets, hints_unlocked, run_since, elapsed, surrendered FROM lab_state WHERE lab_id=?`, labID).
		Scan(&s.Status, &flags, &started, &last, &s.Resets, &s.HintsUnlocked, &runSince, &s.Elapsed, &surr)
	if err == nil {
		_ = json.Unmarshal([]byte(flags), &s.Flags)
		s.StartedAt, s.LastActivity, s.RunSince, s.Surrendered = started.String, last.String, runSince.String, surr.String
	}
	return s
}

func (m *Manager) saveState(labID string, s State) error {
	fj, _ := json.Marshal(s.Flags)
	_, err := m.st.DB.Exec(`INSERT INTO lab_state(lab_id,status,flags,started_at,last_activity,resets,hints_unlocked,run_since,elapsed,surrendered) VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(lab_id) DO UPDATE SET status=excluded.status, flags=excluded.flags, started_at=excluded.started_at,
		last_activity=excluded.last_activity, resets=excluded.resets, hints_unlocked=excluded.hints_unlocked,
		run_since=excluded.run_since, elapsed=excluded.elapsed, surrendered=excluded.surrendered`,
		labID, s.Status, string(fj), s.StartedAt, s.LastActivity, s.Resets, s.HintsUnlocked, s.RunSince, s.Elapsed, nullStr(s.Surrendered))
	return err
}

// update changes the saved state of a lab. A pause, a hint and a surrender can overlap: without the
// lock, the last one to write would bring back what it had read before the others.
func (m *Manager) update(labID string, change func(*State)) error {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	s := m.State(labID)
	change(&s)
	return m.saveState(labID, s)
}

func (m *Manager) setStatus(labID, status string) {
	_ = m.update(labID, func(s *State) {
		if s.Status == "running" && status != "running" {
			s.Elapsed, s.RunSince = s.ElapsedNow(), ""
		}
		s.Status = status
		s.LastActivity = store.Now()
	})
}

// RunningLab returns the ID of the lab currently marked running, if any.
func (m *Manager) RunningLab() string {
	var id string
	_ = m.st.DB.QueryRow(`SELECT lab_id FROM lab_state WHERE status='running' LIMIT 1`).Scan(&id)
	return id
}

// ---- resources ----

func MemAvailableMB() int {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return -1
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "MemAvailable:") {
			fields := strings.Fields(sc.Text())
			if len(fields) >= 2 {
				kb, _ := strconv.Atoi(fields[1])
				return kb / 1024
			}
		}
	}
	return -1
}

// minDiskMB is the free disk space below which no lab runs. Docker has no size limit for what a
// container writes, so a lab could fill the disk that also holds the home folder and the database.
const minDiskMB = 1024

// diskLow tells whether the disk that holds the containers is nearly full.
func (m *Manager) diskLow(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	dir, err := m.dk.DataDir(ctx)
	var fs syscall.Statfs_t
	return err == nil && syscall.Statfs(dir, &fs) == nil && fs.Bavail*uint64(fs.Bsize)>>20 < minDiskMB
}

func MemTotalMB() int {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return -1
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			f := strings.Fields(line)
			kb, _ := strconv.Atoi(f[1])
			return kb / 1024
		}
	}
	return -1
}

// hostTZ passes the host timezone to the attacker box (tmux clock, file times).
func hostTZ() []string {
	if b, err := os.ReadFile("/etc/timezone"); err == nil {
		if tz := strings.TrimSpace(string(b)); tz != "" {
			return []string{"TZ=" + tz}
		}
	}
	if l, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(l, "zoneinfo/"); i >= 0 {
			return []string{"TZ=" + l[i+9:]}
		}
	}
	return nil
}

// ---- naming ----

func networkName(lab, net string) string { return "academy-" + lab + "-" + net }
func imageTag(lab, host string) string   { return "academy-lab/" + lab + "-" + host + ":latest" }

func (m *Manager) containerName(lab, host string) string { return m.prefix + "-" + lab + "-" + host }

// AttackerBox is the name of the attacker container.
func (m *Manager) AttackerBox() string { return m.prefix + "-attacker" }
func (m *Manager) labLabel() string    { return m.prefix + ".lab" }

func (m *Manager) hostImage(l *Lab, h Host) string {
	if h.Image != "" {
		return h.Image
	}
	return imageTag(l.ID, h.Name)
}

// ---- lifecycle ----

func (m *Manager) begin(labID, kind string) (*Operation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.op != nil && !m.op.Done {
		return nil, ErrBusy
	}
	m.op = &Operation{LabID: labID, Kind: kind, Started: time.Now()}
	return m.op, nil
}

func (m *Manager) finish(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.op == nil {
		return
	}
	m.op.Done = true
	if err != nil {
		m.op.Error = err.Error()
		m.op.Log = append(m.op.Log, "✖ "+err.Error())
	} else {
		m.op.Stage = "done"
		m.op.Log = append(m.op.Log, "✔ ok")
	}
}

// Start launches (or resumes) a lab. If another lab runs and switchLab is set, it is paused first.
func (m *Manager) Start(labID string, switchLab, force bool) error {
	l, ok := m.Lab(labID)
	if !ok {
		return ErrUnknownLab
	}
	freed := 0 // RAM released by the lab that gets paused to make room
	if other := m.RunningLab(); other != "" && other != labID {
		if !switchLab {
			return ErrOtherRunning{ID: other}
		}
		if ol, ok := m.Lab(other); ok {
			freed = ol.MemoryMB()
		}
	}
	if !force {
		need := l.MemoryMB()
		if !m.attackerRunning() {
			need += 150
		}
		if free := MemAvailableMB(); free >= 0 && free+freed < need+200 {
			return ErrLowMemory{NeedMB: need + 200, FreeMB: free + freed}
		}
	}
	if _, err := m.begin(labID, "start"); err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
		defer cancel()
		var err error
		if other := m.RunningLab(); other != "" && other != labID {
			m.stage("pausing " + other)
			err = m.stop(ctx, other)
		}
		if err == nil {
			err = m.launch(ctx, l)
		}
		if err == nil {
			m.st.Log("lab_start", labID, "")
		}
		m.finish(err)
	}()
	return nil
}

func (m *Manager) attackerRunning() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	info, err := m.dk.ContainerInspect(ctx, m.AttackerBox())
	return err == nil && info.State.Running
}

func (m *Manager) attackerDir() string { return filepath.Join(m.contentDir, "images", "attacker") }

// buildAttacker brings the image of the attacker box up to date, see ensureBuilt.
func (m *Manager) buildAttacker(ctx context.Context) (string, error) {
	return m.ensureBuilt(ctx, AttackerImage, m.attackerDir(),
		"building attacker image (first time and after some updates, may take 10-20 min)", false)
}

// attackerUpdate is the time to build a new image while the old attacker box is on. It is less than a
// start has, so that a slow network does not stop a lab that could work with the old box.
var attackerUpdate = 30 * time.Minute

// retireAttacker turns off an attacker box made before an update changed its image, and EnsureAttacker
// replaces it. Only the start of a lab does this: whoever comes back to a terminal must find their
// programs. The old box works while the new image is built, and stays if that fails.
func (m *Manager) retireAttacker(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, attackerUpdate)
	defer cancel()
	src, err := hashDir(m.attackerDir())
	if err != nil {
		return err
	}
	box, err := m.dk.ContainerInspect(ctx, m.AttackerBox())
	if err != nil || !box.State.Running || box.Config.Labels[LabelSrc] == src {
		return nil // nothing to replace, or EnsureAttacker sees to it
	}
	if _, err := m.buildAttacker(ctx); err != nil {
		return err
	}
	img, err := m.dk.ImageInspect(ctx, AttackerImage)
	if err != nil || img.Config.Labels[LabelSrc] != src {
		return err
	}
	m.stage("replacing the attacker box: open terminals close")
	return m.dk.ContainerStop(ctx, box.Id, 3)
}

// EnsureAttacker creates/starts the persistent attacker container. One that is on stays as it is.
func (m *Manager) EnsureAttacker(ctx context.Context) error {
	select { // one at a time: two terminals opened together must not build the image twice
	case m.attacker <- struct{}{}:
		defer func() { <-m.attacker }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := m.dk.NetworkCreate(ctx, docker.NetworkSpec{Name: HomeNet, Subnet: HomeSubnet, Internal: true,
		Labels: map[string]string{"academy": "1"}}); err != nil {
		return fmt.Errorf("home network: %w", err)
	}
	box, err := m.dk.ContainerInspect(ctx, m.AttackerBox())
	if err != nil && !docker.IsNotFound(err) {
		return err
	}
	exists := err == nil
	ip := HomeIP
	if m.prefix != userPrefix {
		ip = "" // the user's box may be running: take any free address
	}
	if exists {
		if err := m.dk.ContainerSetPids(ctx, m.AttackerBox(), attackerPids); err != nil {
			return err
		}
	}
	if exists && box.State.Running {
		return m.dk.NetworkConnect(ctx, HomeNet, m.AttackerBox(), ip) // in case the network was replaced
	}
	old, err := m.buildAttacker(ctx)
	if err != nil {
		return err
	}
	unused := []string{old}
	if exists {
		// made from an older image, or by a version that gave it more rights: replace it.
		// /root is a volume, so notes and loot survive.
		img, err := m.dk.ImageInspect(ctx, AttackerImage)
		if err == nil && (img.Id != box.Image || len(box.HostConfig.CapAdd) > 0) {
			m.stage("updating attacker container")
			if err := m.dk.ContainerRemove(ctx, m.AttackerBox()); err != nil {
				return err
			}
			exists = false
			if img.Id != box.Image {
				unused = append(unused, box.Image)
			}
		}
	}
	if exists {
		// A reboot leaves the box on the network of the lab that was running, and it would not start
		// again once that lab is gone. start() connects it where it is needed.
		for n := range box.NetworkSettings.Networks {
			if n != HomeNet {
				if err := m.dk.NetworkDisconnect(ctx, n, m.AttackerBox()); err != nil {
					return err
				}
			}
		}
		if err := m.dk.NetworkConnect(ctx, HomeNet, m.AttackerBox(), ip); err != nil {
			return fmt.Errorf("home network: %w", err)
		}
	} else {
		m.stage("creating attacker container")
		if _, err := m.dk.ContainerCreate(ctx, docker.ContainerSpec{
			Name: m.AttackerBox(), Image: AttackerImage, Hostname: "attacker",
			Labels:  map[string]string{"academy": "1", "academy.role": "attacker"},
			Network: HomeNet, IP: ip, MemoryMB: 768, CPUs: 2, Pids: attackerPids, Init: true,
			Binds: []string{m.AttackerBox() + "-home:/root"},
			Cmd:   []string{"sleep", "infinity"},
			Env:   hostTZ(),
		}); err != nil {
			return fmt.Errorf("create attacker: %w", err)
		}
	}
	for _, id := range unused {
		if id != "" {
			_ = m.dk.ImageRemove(ctx, id)
		}
	}
	return m.dk.ContainerStart(ctx, m.AttackerBox())
}

// launch starts a lab. When a step fails it stops the machines that are up already: a lab that runs
// while its state says "stopped" has no idle timeout and no Pause button.
func (m *Manager) launch(ctx context.Context, l *Lab) error {
	err := m.start(ctx, l)
	if err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // the first one may be over
		defer cancel()
		if e := m.stop(ctx, l.ID); e != nil {
			log.Printf("%s: stopping it after a failed start: %v", l.ID, e)
		}
	}
	return err
}

// stopStrays stops the machines that run for a lab not marked as running: the service was killed in
// the middle of a start, or one host of a lab died and the others went on.
func (m *Manager) stopStrays(ctx context.Context) {
	cs, err := m.dk.ContainersByLabel(ctx, m.labLabel())
	if err != nil {
		return
	}
	running, strays := m.RunningLab(), map[string]bool{}
	for _, c := range cs {
		if id := c.Labels[m.labLabel()]; c.State == "running" && id != running {
			strays[id] = true
			if err := m.dk.ContainerStop(ctx, c.Id, 3); err != nil {
				log.Printf("%s: stopping a stray container: %v", id, err)
			}
		}
	}
	for id := range strays {
		if l, ok := m.Lab(id); ok {
			m.disconnectAttacker(ctx, l)
		}
	}
}

func (m *Manager) disconnectAttacker(ctx context.Context, l *Lab) {
	for _, n := range l.Networks {
		_ = m.dk.NetworkDisconnect(ctx, networkName(l.ID, n.Name), m.AttackerBox())
	}
}

func (m *Manager) start(ctx context.Context, l *Lab) error {
	if err := m.dk.Ping(ctx); err != nil {
		return fmt.Errorf("docker not reachable (is your user in the 'docker' group?): %w", err)
	}
	if m.diskLow(ctx) {
		return errDiskLow
	}
	m.stopStrays(ctx)
	if err := m.retireAttacker(ctx); err != nil {
		m.logf("! the attacker box stays as it is: %v", err)
	}
	if err := m.EnsureAttacker(ctx); err != nil {
		return err
	}
	var replaced []string
	for _, h := range l.Hosts {
		// a paused lab goes on with the containers it has: a newer image is used from the next reset
		if _, err := m.dk.ContainerInspect(ctx, m.containerName(l.ID, h.Name)); err == nil {
			continue
		}
		img := m.hostImage(l, h)
		if h.Build != "" {
			old, err := m.ensureBuilt(ctx, img, filepath.Join(l.Dir, h.Build), "building "+h.Name, true)
			if err != nil {
				return err
			}
			if old != "" {
				replaced = append(replaced, old)
			}
		} else if ok, _ := m.dk.ImageExists(ctx, img); !ok {
			m.stage("pulling " + img)
			if err := m.pull(ctx, img); err != nil {
				return err
			}
		}
	}
	m.stage("creating networks")
	for _, n := range l.Networks {
		if err := m.dk.NetworkCreate(ctx, docker.NetworkSpec{Name: networkName(l.ID, n.Name), Subnet: n.Subnet,
			Internal: true, Labels: map[string]string{"academy": "1", LabelLab: l.ID}}); err != nil {
			return fmt.Errorf("network %s: %w", n.Name, err)
		}
	}
	flags := m.State(l.ID).Flags
	fresh := false
	for _, h := range l.Hosts {
		name := m.containerName(l.ID, h.Name)
		info, err := m.dk.ContainerInspect(ctx, name)
		missing := docker.IsNotFound(err)
		if err != nil && !missing {
			return err
		}
		if !missing && !slices.Contains(info.HostConfig.CapDrop, "MKNOD") {
			// made by a version that did not drop MKNOD: rebuild it so the hardening
			// applies. Lab containers hold no kept state (unlike the attacker box's
			// /root volume), so recreating them loses nothing.
			m.stage("rebuilding " + h.Name)
			if err := m.dk.ContainerRemove(ctx, name); err != nil {
				return err
			}
			missing = true
		}
		if missing {
			fresh = true
			m.stage("creating " + h.Name)
			if err := m.createHost(ctx, l, h); err != nil {
				return err
			}
		} else {
			// made earlier, maybe by an older version: a network replaced above has lost it
			if err := m.connectHost(ctx, l, h); err != nil {
				return err
			}
			if err := m.dk.ContainerSetPids(ctx, name, hostPids); err != nil {
				return err
			}
		}
	}
	for _, id := range replaced {
		_ = m.dk.ImageRemove(ctx, id)
	}
	m.stage("starting hosts")
	for _, h := range l.Hosts {
		if err := m.dk.ContainerStart(ctx, m.containerName(l.ID, h.Name)); err != nil {
			return fmt.Errorf("start %s: %w", h.Name, err)
		}
	}
	m.stage("connecting attacker")
	for _, n := range l.Networks {
		if n.Attacker {
			if err := m.dk.NetworkConnect(ctx, networkName(l.ID, n.Name), m.AttackerBox(), n.AttackerIP); err != nil {
				return fmt.Errorf("attach attacker to %s: %w", n.Name, err)
			}
		}
	}
	if fresh || len(flags) == 0 {
		m.stage("planting flags")
		// forget the old values first: if this stops halfway, the next start plants them all again
		flags = map[string]string{}
		if err := m.update(l.ID, func(s *State) { s.Flags = flags }); err != nil {
			return err
		}
		for _, f := range l.Flags {
			v := f.Static
			if v == "" {
				v = newFlag()
				if err := m.plantFlag(ctx, l, f, v); err != nil {
					return fmt.Errorf("flag %s: %w", f.ID, err)
				}
			}
			flags[f.ID] = v
		}
	}
	if err := m.checkIsolation(ctx, l); err != nil {
		return err
	}
	m.Touch(l.ID)
	return m.update(l.ID, func(s *State) {
		s.Flags = flags
		if s.Status != "running" || s.RunSince == "" {
			s.RunSince = store.Now()
		}
		s.Status = "running"
		if s.StartedAt == "" || fresh {
			s.StartedAt = store.Now()
		}
		s.LastActivity = store.Now()
	})
}

func (m *Manager) createHost(ctx context.Context, l *Lab, h Host) error {
	// primary network = first network (in lab order) the host belongs to
	var primary, primaryIP string
	for _, n := range l.Networks {
		if ip, ok := h.IPs[n.Name]; ok {
			primary, primaryIP = n.Name, ip
			break
		}
	}
	env := []string{}
	for k, v := range h.Env {
		env = append(env, k+"="+v)
	}
	sort.Strings(env)
	hostname := h.Hostname
	if hostname == "" {
		hostname = h.Name
	}
	_, err := m.dk.ContainerCreate(ctx, docker.ContainerSpec{
		Name: m.containerName(l.ID, h.Name), Image: m.hostImage(l, h), Hostname: hostname,
		Env: env, Cmd: h.Cmd, MemoryMB: h.MemMB, CPUs: h.CPUs, Pids: hostPids,
		Labels:  map[string]string{"academy": "1", m.labLabel(): l.ID, "academy.host": h.Name},
		Network: networkName(l.ID, primary), IP: primaryIP,
		ExtraHosts: h.ExtraHosts, DNS: h.DNS,
	})
	if err != nil {
		return fmt.Errorf("create %s: %w", h.Name, err)
	}
	return m.connectHost(ctx, l, h)
}

// connectHost puts a host on the networks of its lab, with its fixed addresses. It may be there already.
func (m *Manager) connectHost(ctx context.Context, l *Lab, h Host) error {
	for _, n := range l.Networks {
		if ip, ok := h.IPs[n.Name]; ok {
			if err := m.dk.NetworkConnect(ctx, networkName(l.ID, n.Name), m.containerName(l.ID, h.Name), ip); err != nil {
				return fmt.Errorf("connect %s to %s: %w", h.Name, n.Name, err)
			}
		}
	}
	return nil
}

// checkIsolation makes sure the host has no address on the networks of a lab: its containers are
// vulnerable on purpose, and through that address they could reach any service of the host.
func (m *Manager) checkIsolation(ctx context.Context, l *Lab) error {
	names := []string{HomeNet}
	for _, n := range l.Networks {
		names = append(names, networkName(l.ID, n.Name))
	}
	for _, name := range names {
		addrs, err := m.dk.HostAddrs(ctx, name)
		if err != nil {
			return err
		}
		if len(addrs) > 0 {
			return fmt.Errorf("lab stopped: network %s is not isolated, this computer has the address %s on it", name, addrs[0])
		}
	}
	return nil
}

func newFlag() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "ACADEMY{" + hex.EncodeToString(b) + "}"
}

const plantScript = `set -e; mkdir -p "$(dirname "$P")"; if [ "$E" = base64 ]; then printf '%s\n' "$F" | base64 > "$P"; else printf '%s\n' "$F" > "$P"; fi; if [ -n "$O" ]; then chown "$O" "$P"; fi; chmod "${M:-0644}" "$P"`

var plantPause = time.Second // a container may need a moment to boot before commands work in it

func (m *Manager) plantFlag(ctx context.Context, l *Lab, f Flag, value string) error {
	cn := m.containerName(l.ID, f.Host)
	var out string
	var code int
	var err error
	for i := 0; i < 10; i++ {
		out, code, err = m.dk.Run(ctx, cn, []string{"sh", "-c", plantScript},
			[]string{"P=" + path.Clean(f.Path), "F=" + value, "O=" + f.Owner, "M=" + f.Mode, "E=" + f.Encode})
		if err == nil && code == 0 {
			return nil
		}
		time.Sleep(plantPause)
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("exit %d: %.300s", code, strings.TrimSpace(out))
}

// ensureBuilt builds an image unless it already matches its folder, so an update of the academy
// reaches the labs too. It returns the ID of the image it replaced, if any. When the build fails
// (no network, for example) an older image is good enough.
func (m *Manager) ensureBuilt(ctx context.Context, tag, dir, stage string, secret bool) (string, error) {
	src, err := hashDir(dir)
	if err != nil {
		return "", err
	}
	old, err := m.dk.ImageInspect(ctx, tag)
	if err == nil && old.Config.Labels[LabelSrc] == src && len(m.buildArgs) == 0 {
		return "", nil
	}
	m.stage(stage)
	args := append([]string{"build", "--progress=plain", "--label", LabelSrc + "=" + src, "-t", tag}, m.buildArgs...)
	if berr := m.docker(ctx, secret, append(args, dir)...); berr != nil {
		if err == nil && m.prefix == userPrefix {
			m.logf("! update failed, using the previous version: %v", berr)
			return "", nil
		}
		return "", berr
	}
	if err != nil {
		return "", nil
	}
	if now, e := m.dk.ImageInspect(ctx, tag); e == nil && now.Id == old.Id {
		return "", nil
	}
	return old.Id, nil
}

// hashDir fingerprints a build folder: names, executable bits and contents.
func hashDir(dir string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, "Dockerfile")); err != nil {
		return "", fmt.Errorf("no Dockerfile in %s", dir)
	}
	h := sha256.New()
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		fmt.Fprintf(h, "%s\x00%t\x00%d\x00", rel, info.Mode()&0o111 != 0, info.Size())
		if !info.Mode().IsRegular() {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(h, f)
		return err
	})
	return hex.EncodeToString(h.Sum(nil))[:16], err
}

func (m *Manager) pull(ctx context.Context, img string) error {
	return m.docker(ctx, false, "pull", img)
}

// The build steps of a lab spell out what there is to find: accounts, passwords, weak permissions.
var (
	stepRe    = regexp.MustCompile(`^#\d+ (\[[^\]]+\] \w+)`)    // "#6 [2/5] RUN useradd…": the part to show
	processRe = regexp.MustCompile(`process "(?:[^"\\]|\\.)*"`) // the failed step, inside the last error
)

// docker runs the docker command and copies what it prints to the operation log. With secret, the
// page gets only the names of the steps, and the full text goes to the log of the service if it fails.
func (m *Manager) docker(ctx context.Context, secret bool, args ...string) error {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Env = append(os.Environ(), "DOCKER_BUILDKIT=1", "DOCKER_HOST="+m.dk.Host())
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	defer pr.Close()
	cmd.Stdout, cmd.Stderr = pw, pw
	err = cmd.Start()
	pw.Close()
	if err != nil {
		return err
	}
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	var tail []string
	for sc.Scan() {
		line := sc.Text()
		if tail = append(tail, line); len(tail) > 40 {
			tail = tail[1:]
		}
		if !secret {
			m.logf("%s", line)
		} else if step := stepRe.FindStringSubmatch(line); step != nil {
			m.logf("%s", step[1])
		}
	}
	_, _ = io.Copy(io.Discard, pr) // a line too long for the scanner must not block the command
	if err = cmd.Wait(); err == nil {
		return nil
	}
	if !secret {
		return fmt.Errorf("docker %s failed: %v (%s)", args[0], err, strings.Join(tail[max(0, len(tail)-5):], " | "))
	}
	log.Printf("docker %s: %v\n%s", strings.Join(args, " "), err, strings.Join(tail, "\n"))
	why := "see the log of the service"
	for _, line := range tail {
		if strings.HasPrefix(line, "ERROR: ") {
			why = processRe.ReplaceAllString(line, "a step")
		}
	}
	return fmt.Errorf("docker %s failed: %v (%s)", args[0], err, why)
}

// Stop pauses a lab: containers stop (freeing RAM) but keep their filesystem.
func (m *Manager) Stop(labID string) error {
	if _, ok := m.Lab(labID); !ok {
		return ErrUnknownLab
	}
	if _, err := m.begin(labID, "stop"); err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := m.stop(ctx, labID)
		if err == nil {
			m.st.Log("lab_pause", labID, "")
		}
		m.finish(err)
	}()
	return nil
}

func (m *Manager) stop(ctx context.Context, labID string) error {
	l, ok := m.Lab(labID)
	if !ok {
		return ErrUnknownLab
	}
	m.stage("stopping " + labID)
	m.disconnectAttacker(ctx, l)
	var firstErr error
	for _, h := range l.Hosts {
		if err := m.dk.ContainerStop(ctx, m.containerName(l.ID, h.Name), 3); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return firstErr // it still runs, and its state must say so
	}
	if m.State(labID).Status != "stopped" {
		m.setStatus(labID, "paused")
	}
	return nil
}

// Reset destroys and recreates a lab with fresh flags. Points already earned stay.
// If another lab is running it is paused first when switchLab is set.
func (m *Manager) Reset(labID string, switchLab bool) error {
	l, ok := m.Lab(labID)
	if !ok {
		return ErrUnknownLab
	}
	if other := m.RunningLab(); other != "" && other != labID && !switchLab {
		return ErrOtherRunning{ID: other}
	}
	if _, err := m.begin(labID, "reset"); err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
		defer cancel()
		var err error
		if other := m.RunningLab(); other != "" && other != labID {
			m.stage("pausing " + other)
			err = m.stop(ctx, other)
		}
		if err == nil {
			err = m.destroy(ctx, l)
		}
		resets := 0
		if err == nil {
			err = m.update(labID, func(s *State) {
				s.Resets++
				resets = s.Resets
				s.Elapsed = s.ElapsedNow() // exams keep their clock: a reset must not buy extra time
				if !l.Exam {
					s.Elapsed = 0
				}
				s.Flags, s.StartedAt, s.RunSince, s.Status = map[string]string{}, "", "", "stopped"
			})
		}
		if err == nil {
			if l.ResetPenalty > 0 {
				_, _ = m.st.DB.Exec(`INSERT INTO points(at,lab_id,kind,ref,delta,area) VALUES(?,?,?,?,?,?)`,
					store.Now(), labID, "reset", strconv.Itoa(resets), -l.ResetPenalty, l.Area)
			}
			m.st.Log("lab_reset", labID, "")
			err = m.launch(ctx, l)
		}
		m.finish(err)
	}()
	return nil
}

func (m *Manager) destroy(ctx context.Context, l *Lab) error {
	m.stage("removing containers")
	m.disconnectAttacker(ctx, l)
	cs, err := m.dk.ContainersByLabel(ctx, m.labLabel()+"="+l.ID)
	if err != nil {
		return err
	}
	for _, c := range cs {
		if err := m.dk.ContainerRemove(ctx, c.Id); err != nil {
			return err
		}
	}
	if m.prefix != userPrefix {
		// the user's paused containers would not start again without their network
		if cs, err := m.dk.ContainersByLabel(ctx, LabelLab+"="+l.ID); err != nil || len(cs) > 0 {
			return err
		}
	}
	m.stage("removing networks")
	for _, n := range l.Networks {
		if err := m.dk.NetworkRemove(ctx, networkName(l.ID, n.Name)); err != nil {
			return err
		}
	}
	return nil
}

// RunIdleWatcher pauses the running lab (and the attacker) after IdleTimeout without activity, or
// when the disk is nearly full.
func (m *Manager) RunIdleWatcher(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.idleCheck(ctx)
		}
	}
}

func (m *Manager) idleCheck(ctx context.Context) {
	id := m.RunningLab()
	m.mu.Lock()
	last, seen := m.activity[id]
	if id != "" && !seen {
		m.activity[id] = time.Now() // server restarted: start counting now
		last = time.Now()
	}
	busy := m.op != nil && !m.op.Done
	m.mu.Unlock()
	if id != "" {
		_, _ = m.st.DB.Exec(`UPDATE lab_state SET last_activity=? WHERE lab_id=?`, last.UTC().Format(time.RFC3339), id)
	}
	switch {
	case busy:
	case id != "" && m.diskLow(ctx):
		if _, err := m.begin(id, "stop"); err == nil {
			if err = m.stop(ctx, id); err == nil {
				err = errDiskLow
			}
			m.finish(err)
		}
	case id != "" && time.Since(last) > m.idleTimeout:
		if err := m.Stop(id); err == nil {
			m.st.Log("lab_autopause", id, "idle")
		}
	case id == "" && m.attackerRunning():
		m.mu.Lock()
		lastAny := m.activity[""]
		open := m.termOpen
		m.mu.Unlock()
		if open == 0 && time.Since(lastAny) > m.idleTimeout {
			_ = m.dk.ContainerStop(context.Background(), m.AttackerBox(), 3)
		}
	}
}

// ReconcileOnBoot makes state and containers agree again after a reboot or a crash.
func (m *Manager) ReconcileOnBoot(ctx context.Context) {
	defer m.stopStrays(ctx)
	id := m.RunningLab()
	if id == "" {
		return
	}
	l, ok := m.Lab(id)
	if !ok {
		m.setStatus(id, "paused")
		return
	}
	for _, h := range l.Hosts {
		info, err := m.dk.ContainerInspect(ctx, m.containerName(l.ID, h.Name))
		if err != nil || !info.State.Running {
			_ = m.update(id, func(s *State) {
				// the machine was off: stop the exam clock at the last known activity
				if t1, e1 := time.Parse(time.RFC3339, s.RunSince); e1 == nil {
					if t2, e2 := time.Parse(time.RFC3339, s.LastActivity); e2 == nil && t2.After(t1) {
						s.Elapsed += int(t2.Sub(t1).Seconds())
					}
				}
				s.RunSince, s.Status = "", "paused"
			})
			return
		}
	}
	// started by a version with weaker networks: pause it, the next start replaces them
	if err := m.checkIsolation(ctx, l); err != nil {
		log.Printf("%s: %v", id, err)
		_ = m.stop(ctx, id)
	}
}

// ---- scoring ----

type SubmitResult struct {
	Correct bool   `json:"correct"`
	Already bool   `json:"already"`
	FlagID  string `json:"flag_id,omitempty"`
	Points  int    `json:"points"`
}

func (m *Manager) SubmitFlag(labID, value string) (SubmitResult, error) {
	l, ok := m.Lab(labID)
	if !ok {
		return SubmitResult{}, ErrUnknownLab
	}
	if m.TimeLeft(l) == 0 {
		return SubmitResult{}, ErrTimeOver
	}
	m.Touch(labID)
	value = strings.TrimSpace(value)
	st := m.State(labID)
	for _, f := range l.Flags {
		if v, ok := st.Flags[f.ID]; ok && v != "" && v == value {
			return m.award(l, "flag", f.ID, f.Points), nil
		}
	}
	m.st.Log("flag_wrong", labID, "")
	return SubmitResult{}, nil
}

func (m *Manager) Answer(labID, qid, answer string) (SubmitResult, error) {
	l, ok := m.Lab(labID)
	if !ok {
		return SubmitResult{}, ErrUnknownLab
	}
	if m.TimeLeft(l) == 0 {
		return SubmitResult{}, ErrTimeOver
	}
	m.Touch(labID)
	for _, q := range l.Questions {
		if q.ID != qid {
			continue
		}
		if matchAnswer(q.Answers, answer) {
			return m.award(l, "question", q.ID, q.Points), nil
		}
		return SubmitResult{}, nil
	}
	return SubmitResult{}, fmt.Errorf("unknown question")
}

func matchAnswer(accepted []string, answer string) bool {
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	a := norm(answer)
	if a == "" {
		return false
	}
	for _, acc := range accepted {
		if strings.HasPrefix(acc, "re:") {
			if re, err := regexp.Compile("(?i)^(?:" + acc[3:] + ")$"); err == nil && re.MatchString(strings.TrimSpace(answer)) {
				return true
			}
			continue
		}
		if norm(acc) == a {
			return true
		}
	}
	return false
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Surrender gives up on a lab: the solution is revealed and whatever is found afterwards
// is recorded as "with solution" for 0 points (it never confirms placement areas).
// The lab keeps running so the walkthrough can be followed. It is permanent for the lab.
func (m *Manager) Surrender(labID string) error {
	if _, ok := m.Lab(labID); !ok {
		return ErrUnknownLab
	}
	first := false
	err := m.update(labID, func(s *State) {
		if first = s.Surrendered == ""; first {
			s.Surrendered = store.Now()
		}
	})
	if err == nil && first {
		m.st.Log("lab_surrender", labID, "")
	}
	return err
}

func (m *Manager) award(l *Lab, kind, ref string, pts int) SubmitResult {
	if m.State(l.ID).Surrendered != "" {
		if _, done := m.scored(l.ID, kind, ref); done {
			return SubmitResult{Correct: true, Already: true, FlagID: ref}
		}
		kind, pts = kind+"_sol", 0
	}
	res, err := m.st.DB.Exec(`INSERT OR IGNORE INTO points(at,lab_id,kind,ref,delta,area) VALUES(?,?,?,?,?,?)`,
		store.Now(), l.ID, kind, ref, pts, l.Area)
	if err != nil {
		return SubmitResult{Correct: true, FlagID: ref}
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return SubmitResult{Correct: true, Already: true, FlagID: ref}
	}
	m.st.Log(kind+"_ok", l.ID, ref)
	return SubmitResult{Correct: true, FlagID: ref, Points: pts}
}

// scored reports whether an item already has a ledger row.
func (m *Manager) scored(labID, kind, ref string) (int, bool) {
	var d int
	err := m.st.DB.QueryRow(`SELECT delta FROM points WHERE lab_id=? AND kind=? AND ref=?`, labID, kind, ref).Scan(&d)
	return d, err == nil
}

// SolvedWithSolution returns items found only after surrendering, keyed "kind:ref"
// (e.g. "flag:web", "question:q1", "finding:cron").
func (m *Manager) SolvedWithSolution(labID string) map[string]bool {
	out := map[string]bool{}
	rows, err := m.st.DB.Query(`SELECT kind, ref FROM points WHERE lab_id=? AND kind LIKE '%\_sol' ESCAPE '\'`, labID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var kind, ref string
		_ = rows.Scan(&kind, &ref)
		out[strings.TrimSuffix(kind, "_sol")+":"+ref] = true
	}
	return out
}

// Solved returns which flags/questions of a lab have been scored (without the solution).
func (m *Manager) Solved(labID string) (flags, questions map[string]bool, earned int) {
	flags, questions = map[string]bool{}, map[string]bool{}
	rows, err := m.st.DB.Query(`SELECT kind, ref, delta FROM points WHERE lab_id=?`, labID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var kind, ref string
		var d int
		_ = rows.Scan(&kind, &ref, &d)
		earned += d
		switch kind {
		case "flag":
			flags[ref] = true
		case "question", "finding":
			questions[ref] = true
		}
	}
	return
}

var (
	ErrHintsDisabled = errors.New("hints disabled")
	ErrTimeOver      = errors.New("exam time is over")
	errDiskLow       = errors.New("less than 1 GB free on the disk: make room first (a reset deletes what a lab has written)")
)

// TimeLeft returns remaining exam seconds, or -1 when the lab has no time limit.
func (m *Manager) TimeLeft(l *Lab) int {
	if !l.Exam || l.TimeLimitMin <= 0 {
		return -1
	}
	left := l.TimeLimitMin*60 - m.State(l.ID).ElapsedNow()
	if left < 0 {
		return 0
	}
	return left
}

// Report stores the exam report and awards points for every expected finding it covers.
func (m *Manager) Report(labID, text string) (map[string]bool, int, error) {
	l, ok := m.Lab(labID)
	if !ok {
		return nil, 0, ErrUnknownLab
	}
	if m.TimeLeft(l) == 0 {
		return nil, 0, ErrTimeOver
	}
	m.Touch(labID)
	_, err := m.st.DB.Exec(`INSERT INTO reports(lab_id,text,updated) VALUES(?,?,?)
		ON CONFLICT(lab_id) DO UPDATE SET text=excluded.text, updated=excluded.updated`, labID, text, store.Now())
	if err != nil {
		return nil, 0, err
	}
	covered := CoveredFindings(l, text)
	gained := 0
	for _, f := range l.Findings {
		if covered[f.ID] {
			gained += m.award(l, "finding", f.ID, f.Points).Points
		}
	}
	return covered, gained, nil
}

func (m *Manager) ReportText(labID string) string {
	var t string
	_ = m.st.DB.QueryRow(`SELECT text FROM reports WHERE lab_id=?`, labID).Scan(&t)
	return t
}

func CoveredFindings(l *Lab, text string) map[string]bool {
	out := map[string]bool{}
	for _, f := range l.Findings {
		missing := func(k string) bool { return !regexp.MustCompile("(?i)" + k).MatchString(text) }
		if len(f.Keywords) > 0 && !slices.ContainsFunc(f.Keywords, missing) {
			out[f.ID] = true
		}
	}
	return out
}

// Findings returns what the report of a lab should mention. In an exam the ones still to be found are
// blank: they describe the way in, and an exam gives no hints.
func Findings(l *Lab, covered map[string]bool, reveal bool) []Finding {
	out := slices.Clone(l.Findings)
	for i, f := range out {
		if l.Exam && !reveal && !covered[f.ID] {
			out[i].ID, out[i].Title = strconv.Itoa(i+1), nil
		}
	}
	return out
}

// UnlockHint reveals the next hint and charges its cost.
func (m *Manager) UnlockHint(labID string, hardcore bool) (int, error) {
	l, ok := m.Lab(labID)
	if !ok {
		return 0, ErrUnknownLab
	}
	if hardcore || l.Exam {
		return 0, ErrHintsDisabled
	}
	unlocked := 0
	err := m.update(labID, func(s *State) {
		if n := s.HintsUnlocked; n < len(l.Hints) {
			_, _ = m.st.DB.Exec(`INSERT OR IGNORE INTO points(at,lab_id,kind,ref,delta,area) VALUES(?,?,?,?,?,?)`,
				store.Now(), labID, "hint", strconv.Itoa(n), -l.Hints[n].Cost, l.Area)
			m.st.Log("hint", labID, strconv.Itoa(n+1))
			s.HintsUnlocked++
		}
		unlocked = s.HintsUnlocked
	})
	return unlocked, err
}

// Logs returns recent container logs for every host of a lab (blue-team / debugging).
func (m *Manager) Logs(ctx context.Context, labID string, tail int) (map[string]string, error) {
	l, ok := m.Lab(labID)
	if !ok {
		return nil, ErrUnknownLab
	}
	out := map[string]string{}
	for _, h := range l.Hosts {
		s, err := m.dk.ContainerLogs(ctx, m.containerName(l.ID, h.Name), tail)
		if err != nil {
			s = "(" + err.Error() + ")"
		}
		out[h.Name] = s
	}
	return out, nil
}
