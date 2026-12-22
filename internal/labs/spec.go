package labs

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// decode reads a content file and refuses the fields it does not know: a misspelled mem_mb must not
// pass unnoticed, and a lab cannot ask for a privilege that does not exist here.
func decode(b []byte, out any) error {
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(out); err != nil && err != io.EOF {
		return err
	}
	return nil
}

// I18n is a localized string: {"it": "...", "en": "..."}.
type I18n map[string]string

func (t I18n) Get(lang string) string {
	if v := t[lang]; v != "" {
		return v
	}
	if v := t["en"]; v != "" {
		return v
	}
	return t["it"]
}

var Levels = []string{"base", "facile", "medio", "difficile", "esperto"}

func LevelIndex(l string) int {
	for i, v := range Levels {
		if v == l {
			return i
		}
	}
	return -1
}

type Network struct {
	Name       string `yaml:"name" json:"name"`
	Subnet     string `yaml:"subnet" json:"subnet"`
	Attacker   bool   `yaml:"attacker" json:"attacker"`       // attacker container is attached here
	AttackerIP string `yaml:"attacker_ip" json:"attacker_ip"` // fixed attacker IP (default .250)
}

type Host struct {
	Name       string            `yaml:"name"`
	Image      string            `yaml:"image"` // prebuilt image, or
	Build      string            `yaml:"build"` // build context relative to lab dir
	Hostname   string            `yaml:"hostname"`
	IPs        map[string]string `yaml:"ips"` // network name -> IP
	MemMB      int               `yaml:"mem_mb"`
	CPUs       float64           `yaml:"cpus"`
	Env        map[string]string `yaml:"env"`
	Cmd        []string          `yaml:"cmd"`
	ExtraHosts []string          `yaml:"extra_hosts"`
	DNS        []string          `yaml:"dns"`
}

type Flag struct {
	ID     string `yaml:"id" json:"id"`
	Title  I18n   `yaml:"title" json:"title"`
	Points int    `yaml:"points" json:"points"`
	Host   string `yaml:"host" json:"-"`
	Path   string `yaml:"path" json:"-"`
	Owner  string `yaml:"owner" json:"-"`
	Mode   string `yaml:"mode" json:"-"`
	Static string `yaml:"static" json:"-"` // fixed value instead of a random one
	Encode string `yaml:"encode" json:"-"` // "" | "base64": how the value is written to disk
}

type Question struct {
	ID          string   `yaml:"id" json:"id"`
	Prompt      I18n     `yaml:"prompt" json:"prompt"`
	Answers     []string `yaml:"answers" json:"-"` // case-insensitive; "re:" prefix = regex
	Points      int      `yaml:"points" json:"points"`
	Placeholder string   `yaml:"placeholder" json:"placeholder,omitempty"`
}

type Hint struct {
	Text I18n `yaml:"text" json:"text"`
	Cost int  `yaml:"cost" json:"cost"`
}

// Finding is something an exam report must mention. It counts as covered when every entry of
// Keywords, a regular expression such as "path.?traversal|cwe-22", appears in the report.
type Finding struct {
	ID       string   `yaml:"id" json:"id"`
	Title    I18n     `yaml:"title" json:"title"`
	Keywords []string `yaml:"keywords" json:"-"`
	Points   int      `yaml:"points" json:"points"`
}

type Lab struct {
	ID           string     `yaml:"id" json:"id"`
	Title        I18n       `yaml:"title" json:"title"`
	Summary      I18n       `yaml:"summary" json:"summary"`
	Briefing     I18n       `yaml:"briefing" json:"briefing"` // markdown
	Lesson       I18n       `yaml:"lesson" json:"lesson"`     // markdown theory shown before the lab
	Solution     I18n       `yaml:"solution" json:"-"`        // markdown walkthrough, shown only after surrendering or finishing
	Guides       []string   `yaml:"guides" json:"guides"`     // ids of guides useful for this lab
	Path         string     `yaml:"path" json:"path"`
	Area         string     `yaml:"area" json:"area"`
	Level        string     `yaml:"level" json:"level"`
	Score        int        `yaml:"score" json:"score"` // difficulty 1-10
	Exam         bool       `yaml:"exam" json:"exam"`
	TimeLimitMin int        `yaml:"time_limit_min" json:"time_limit_min"`
	ResetPenalty int        `yaml:"reset_penalty" json:"reset_penalty"`
	Order        int        `yaml:"order" json:"order"`
	Tags         []string   `yaml:"tags" json:"tags"`
	CWEs         []int      `yaml:"cwes" json:"cwes"`
	CVEs         []string   `yaml:"cves" json:"cves"`
	Networks     []Network  `yaml:"networks" json:"networks"`
	Hosts        []Host     `yaml:"hosts" json:"-"`
	Flags        []Flag     `yaml:"flags" json:"flags"`
	Questions    []Question `yaml:"questions" json:"questions"`
	Hints        []Hint     `yaml:"hints" json:"-"`
	Findings     []Finding  `yaml:"findings" json:"findings"`
	Dir          string     `yaml:"-" json:"-"`
}

func (l *Lab) MemoryMB() int {
	total := 0
	for _, h := range l.Hosts {
		total += h.MemMB
	}
	return total
}

func (l *Lab) PointsMax() int {
	n := 0
	for _, f := range l.Flags {
		n += f.Points
	}
	for _, q := range l.Questions {
		n += q.Points
	}
	for _, f := range l.Findings {
		n += f.Points
	}
	return n
}

// Guide is a standalone study page (content/guides/*.yaml): methodology, tools, checklists.
type Guide struct {
	ID      string `yaml:"id" json:"id"`
	Order   int    `yaml:"order" json:"order"`
	Area    string `yaml:"area" json:"area"`
	Level   string `yaml:"level" json:"level"`
	Minutes int    `yaml:"minutes" json:"minutes"` // reading time
	Title   I18n   `yaml:"title" json:"title"`
	Summary I18n   `yaml:"summary" json:"summary"`
	Body    I18n   `yaml:"body" json:"body,omitempty"` // markdown
}

// LoadGuides reads content/guides/*.yaml, sorted by order then id.
func LoadGuides(dir string) ([]*Guide, error) {
	files, _ := filepath.Glob(filepath.Join(dir, "guides", "*.yaml"))
	var out []*Guide
	seen := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var g Guide
		if err := decode(b, &g); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if !idRe.MatchString(g.ID) {
			return nil, fmt.Errorf("%s: invalid id %q", f, g.ID)
		}
		if seen[g.ID] {
			return nil, fmt.Errorf("%s: duplicate guide id %q", f, g.ID)
		}
		if g.Body["it"] == "" || g.Body["en"] == "" {
			return nil, fmt.Errorf("%s: body needs both it and en", f)
		}
		if g.Level != "" && LevelIndex(g.Level) < 0 {
			return nil, fmt.Errorf("%s: invalid level %q", f, g.Level)
		}
		seen[g.ID] = true
		out = append(out, &g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

type Path struct {
	ID      string `yaml:"id" json:"id"`
	Order   int    `yaml:"order" json:"order"`
	Title   I18n   `yaml:"title" json:"title"`
	Summary I18n   `yaml:"summary" json:"summary"`
	Levels  string `yaml:"levels" json:"levels"`
	Area    string `yaml:"area" json:"area"`
	Status  string `yaml:"status" json:"status"` // available | coming
	Icon    string `yaml:"icon" json:"icon"`
}

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,40}$`)

// LoadContent reads content/paths.yaml and every content/labs/*/lab.yaml.
func LoadContent(dir string) ([]Path, map[string]*Lab, error) {
	var paths []Path
	if b, err := os.ReadFile(filepath.Join(dir, "paths.yaml")); err == nil {
		if err := decode(b, &paths); err != nil {
			return nil, nil, fmt.Errorf("paths.yaml: %w", err)
		}
	}
	sort.Slice(paths, func(i, j int) bool { return paths[i].Order < paths[j].Order })

	labs := map[string]*Lab{}
	files, _ := filepath.Glob(filepath.Join(dir, "labs", "*", "lab.yaml"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, err
		}
		var l Lab
		if err := decode(b, &l); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", f, err)
		}
		l.Dir = filepath.Dir(f)
		if err := validate(&l); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", f, err)
		}
		if _, dup := labs[l.ID]; dup {
			return nil, nil, fmt.Errorf("%s: duplicate lab id %q", f, l.ID)
		}
		labs[l.ID] = &l
	}
	// networks of paused labs persist, so subnets must not overlap across labs
	_, home, _ := net.ParseCIDR(HomeSubnet)
	type owned struct {
		n   *net.IPNet
		lab string
	}
	used := []owned{{home, "attacker home"}}
	ids := make([]string, 0, len(labs))
	for id := range labs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	// "a" with a host "b-c" and "a-b" with a host "c" would share a container
	names := map[string]string{}
	unique := func(lab, name string) error {
		if other, taken := names[name]; taken {
			return fmt.Errorf("lab %s: %s is already the name of something in lab %s", lab, name, other)
		}
		names[name] = lab
		return nil
	}
	known := map[string]bool{}
	for _, p := range paths {
		known[p.ID] = true
	}
	for _, id := range ids {
		l := labs[id]
		if len(paths) > 0 && !known[l.Path] {
			return nil, nil, fmt.Errorf("lab %s: unknown path %q (see paths.yaml)", l.ID, l.Path)
		}
		for _, h := range l.Hosts {
			if err := unique(l.ID, "host "+l.ID+"-"+h.Name); err != nil {
				return nil, nil, err
			}
		}
		for _, n := range l.Networks {
			if err := unique(l.ID, "network "+l.ID+"-"+n.Name); err != nil {
				return nil, nil, err
			}
			_, cidr, _ := net.ParseCIDR(n.Subnet)
			for _, u := range used {
				if u.n.Contains(cidr.IP) || cidr.Contains(u.n.IP) {
					return nil, nil, fmt.Errorf("lab %s: subnet %s overlaps %s (%s)", l.ID, n.Subnet, u.n, u.lab)
				}
			}
			used = append(used, owned{cidr, l.ID})
		}
	}
	return paths, labs, nil
}

// uniqueIDs rejects repeated flag/question/finding ids: scoring is keyed by them.
func uniqueIDs(l *Lab) error {
	seen := map[string]bool{}
	check := func(kind, id string) error {
		if id == "" {
			return fmt.Errorf("%s without id", kind)
		}
		if seen[kind+":"+id] {
			return fmt.Errorf("duplicate %s id %q", kind, id)
		}
		seen[kind+":"+id] = true
		return nil
	}
	for _, f := range l.Flags {
		if err := check("flag", f.ID); err != nil {
			return err
		}
	}
	for _, q := range l.Questions {
		if err := check("question", q.ID); err != nil {
			return err
		}
	}
	for _, f := range l.Findings {
		if err := check("finding", f.ID); err != nil {
			return err
		}
		for _, k := range f.Keywords {
			if _, err := regexp.Compile(k); err != nil || k == "" {
				return fmt.Errorf("finding %s: bad keyword %q", f.ID, k)
			}
		}
	}
	return nil
}

func validate(l *Lab) error {
	if !idRe.MatchString(l.ID) {
		return fmt.Errorf("invalid id %q", l.ID)
	}
	if LevelIndex(l.Level) < 0 {
		return fmt.Errorf("invalid level %q", l.Level)
	}
	if len(l.Networks) == 0 {
		return fmt.Errorf("at least one network required")
	}
	// JSON: empty lists, never null
	if l.Flags == nil {
		l.Flags = []Flag{}
	}
	if l.Questions == nil {
		l.Questions = []Question{}
	}
	if l.Findings == nil {
		l.Findings = []Finding{}
	}
	if l.Tags == nil {
		l.Tags = []string{}
	}
	if l.CWEs == nil {
		l.CWEs = []int{}
	}
	if l.CVEs == nil {
		l.CVEs = []string{}
	}
	if l.Guides == nil {
		l.Guides = []string{}
	}
	if err := uniqueIDs(l); err != nil {
		return err
	}
	nets := map[string]*net.IPNet{}
	anyAttacker := false
	for _, n := range l.Networks {
		if !idRe.MatchString(n.Name) {
			return fmt.Errorf("invalid network name %q", n.Name)
		}
		_, cidr, err := net.ParseCIDR(n.Subnet)
		if err != nil || cidr.IP.To4() == nil {
			return fmt.Errorf("network %s: invalid IPv4 subnet %q", n.Name, n.Subnet)
		}
		if _, dup := nets[n.Name]; dup {
			return fmt.Errorf("duplicate network %q", n.Name)
		}
		nets[n.Name] = cidr
		anyAttacker = anyAttacker || n.Attacker
	}
	if !anyAttacker {
		l.Networks[0].Attacker = true
	}
	for i := range l.Networks {
		n := &l.Networks[i]
		if n.Attacker && n.AttackerIP == "" {
			p := strings.Split(strings.Split(n.Subnet, "/")[0], ".")
			if len(p) == 4 {
				n.AttackerIP = strings.Join(p[:3], ".") + ".250"
			}
		}
	}
	// every fixed address must be inside its subnet and used once
	taken := map[string]string{}
	claim := func(netName, ip, who string) error {
		addr := net.ParseIP(ip)
		if addr == nil || addr.To4() == nil || !nets[netName].Contains(addr) {
			return fmt.Errorf("%s: IP %q is not inside network %s (%s)", who, ip, netName, nets[netName])
		}
		key := netName + "/" + addr.String()
		if o, dup := taken[key]; dup {
			return fmt.Errorf("%s: IP %s already used by %s", who, ip, o)
		}
		taken[key] = who
		return nil
	}
	for _, n := range l.Networks {
		if n.Attacker {
			if err := claim(n.Name, n.AttackerIP, "attacker"); err != nil {
				return err
			}
		}
	}
	hosts := map[string]bool{}
	for i := range l.Hosts {
		h := &l.Hosts[i]
		if !idRe.MatchString(h.Name) {
			return fmt.Errorf("invalid host name %q", h.Name)
		}
		// no container without limits: it would share out the memory and the CPU of the host
		if h.MemMB <= 0 {
			h.MemMB = 128
		}
		if h.CPUs <= 0 {
			h.CPUs = 1
		}
		if hosts[h.Name] {
			return fmt.Errorf("duplicate host %q", h.Name)
		}
		if h.Image == "" && h.Build == "" {
			return fmt.Errorf("host %s: image or build required", h.Name)
		}
		if h.Build != "" {
			// no link either: docker would follow it and read files that are not part of the lab
			base, err := filepath.EvalSymlinks(l.Dir)
			if err != nil {
				return err
			}
			dir, err := filepath.EvalSymlinks(filepath.Join(l.Dir, h.Build))
			if err != nil {
				return fmt.Errorf("host %s: build folder: %w", h.Name, err)
			}
			if !filepath.IsLocal(h.Build) || dir != filepath.Join(base, h.Build) {
				return fmt.Errorf("host %s: build path must stay inside the lab folder", h.Name)
			}
		}
		if h.Image != "" && !strings.Contains(h.Image, "@sha256:") {
			return fmt.Errorf("host %s: image must be pinned by digest (name@sha256:...)", h.Name)
		}
		for n, ip := range h.IPs {
			if nets[n] == nil {
				return fmt.Errorf("host %s: unknown network %q", h.Name, n)
			}
			if err := claim(n, ip, "host "+h.Name); err != nil {
				return err
			}
		}
		if len(h.IPs) == 0 {
			return fmt.Errorf("host %s: needs at least one network in ips", h.Name)
		}
		hosts[h.Name] = true
	}
	for _, f := range l.Flags {
		if f.Static == "" && (!hosts[f.Host] || f.Path == "") {
			return fmt.Errorf("flag %s: host and path required", f.ID)
		}
	}
	return nil
}
