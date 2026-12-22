// Package news aggregates vulnerability feeds (NVD, CISA KEV, GitHub advisories, Exploit-DB)
// into SQLite and builds plain-language explanations from CWE cards and CVSS vectors.
package news

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"academy/internal/store"
)

type vulnRow struct {
	ID, Source, Title, Description, Published, Modified, Status string
	Score                                                       float64
	HasScore                                                    bool
	Severity, Vector                                            string
	CWEs                                                        []int
	Products                                                    []string
	Refs                                                        []Ref
	Patch                                                       bool
}

type Card struct {
	ID      int               `yaml:"id" json:"id"`
	Name    map[string]string `yaml:"name" json:"name"`
	What    map[string]string `yaml:"what" json:"what"`
	Exploit map[string]string `yaml:"exploit" json:"exploit"`
	Prevent map[string]string `yaml:"prevent" json:"prevent"`
	Area    string            `yaml:"area" json:"area,omitempty"`
}

type Service struct {
	st    *store.Store
	http  *http.Client
	every time.Duration
	cards map[int]Card

	mu      sync.Mutex
	running bool
}

func NewService(st *store.Store, contentDir string, every time.Duration) (*Service, error) {
	// All feed URLs are hardcoded HTTPS to trusted hosts; pin redirects to the same host and to
	// HTTPS so a compromised or MitM'd upstream cannot redirect the fetch to an internal address.
	client := &http.Client{
		Timeout: 3 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			if req.URL.Scheme != "https" {
				return fmt.Errorf("refusing non-https redirect to %s", req.URL.Redacted())
			}
			if len(via) > 0 && !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
				return fmt.Errorf("refusing cross-host redirect to %s", req.URL.Host)
			}
			return nil
		},
	}
	s := &Service{st: st, every: every, http: client, cards: map[int]Card{}}
	files, _ := filepath.Glob(filepath.Join(contentDir, "cwe", "*.yaml"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var cards []Card
		if err := yaml.Unmarshal(b, &cards); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		for _, c := range cards {
			s.cards[c.ID] = c
		}
	}
	return s, nil
}

func (s *Service) Card(id int) (Card, bool) { c, ok := s.cards[id]; return c, ok }
func (s *Service) CardCount() int           { return len(s.cards) }

func (s *Service) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Run refreshes feeds on start (if stale) and then every `every`.
func (s *Service) Run(ctx context.Context) {
	if s.every <= 0 {
		return // only by hand, from the News page
	}
	ago := func(setting string) time.Duration {
		t, _ := time.Parse(time.RFC3339, s.st.Setting(setting, ""))
		return time.Since(t)
	}
	check := func() {
		// if a refresh brings the service down, the next one must not start again right after it
		if ago("news_last_refresh") >= s.every && ago("news_last_try") >= 30*time.Minute {
			_ = s.st.SetSetting("news_last_try", store.Now())
			s.Refresh(ctx)
		}
	}
	select {
	case <-ctx.Done():
		return
	case <-time.After(20 * time.Second): // let the server settle first
	}
	check()
	tk := time.NewTicker(10 * time.Minute)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			check()
		}
	}
}

// Refresh pulls every source once. Safe to call concurrently (second call is a no-op).
func (s *Service) Refresh(ctx context.Context) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.running = false; s.mu.Unlock() }()

	s.runSource(ctx, "kev", s.syncKEV)
	s.runSource(ctx, "nvd", s.syncNVD)
	s.runSource(ctx, "ghsa", s.syncGHSA)
	if s.due("exploitdb", 24*time.Hour) {
		s.runSource(ctx, "exploitdb", s.syncExploitDB)
	}
	s.prune()
	_ = s.st.SetSetting("news_last_refresh", store.Now())
}

func (s *Service) due(source string, every time.Duration) bool {
	var ok sql.NullString
	_ = s.st.DB.QueryRow(`SELECT last_ok FROM feed_state WHERE source=?`, source).Scan(&ok)
	t, err := time.Parse(time.RFC3339, ok.String)
	return err != nil || time.Since(t) >= every
}

func (s *Service) cursor(source string) string {
	var c sql.NullString
	_ = s.st.DB.QueryRow(`SELECT cursor FROM feed_state WHERE source=?`, source).Scan(&c)
	return c.String
}

func (s *Service) runSource(ctx context.Context, source string, fn func(context.Context) (int, string, error)) {
	started := store.Now()
	n, cursor, err := func() (n int, cursor string, err error) {
		defer func() { // data from outside: a surprise in one feed must not stop the academy
			if p := recover(); p != nil {
				err = fmt.Errorf("unexpected data: %v", p)
			}
		}()
		return fn(ctx)
	}()
	errText := ""
	if err != nil {
		errText = err.Error()
		log.Printf("news %s: %v", source, err)
	}
	if err == nil {
		_, _ = s.st.DB.Exec(`INSERT INTO feed_state(source,last_run,last_ok,cursor,error,items) VALUES(?,?,?,?,?,?)
			ON CONFLICT(source) DO UPDATE SET last_run=excluded.last_run,last_ok=excluded.last_ok,
			cursor=CASE WHEN excluded.cursor<>'' THEN excluded.cursor ELSE feed_state.cursor END,error='',items=excluded.items`,
			source, started, started, cursor, "", n)
	} else {
		_, _ = s.st.DB.Exec(`INSERT INTO feed_state(source,last_run,error,items) VALUES(?,?,?,0)
			ON CONFLICT(source) DO UPDATE SET last_run=excluded.last_run,error=excluded.error`, source, started, errText)
	}
}

// ---- sync jobs ----

func (s *Service) syncKEV(ctx context.Context) (int, string, error) {
	entries, err := s.fetchKEV(ctx)
	if err != nil {
		return 0, "", err
	}
	tx, err := s.st.DB.Begin()
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO kev(cve,vendor,product,name,date_added,due,ransomware,action,notes,description)
		VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(cve) DO UPDATE SET vendor=excluded.vendor,product=excluded.product,
		name=excluded.name,date_added=excluded.date_added,due=excluded.due,ransomware=excluded.ransomware,
		action=excluded.action,notes=excluded.notes,description=excluded.description`)
	if err != nil {
		return 0, "", err
	}
	// the catalogue always comes whole: what CISA took back goes away, unless the list looks cut
	var had int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM kev`).Scan(&had); err != nil {
		return 0, "", err
	}
	if len(entries) < had/2 {
		return 0, "", fmt.Errorf("only %d entries, there were %d", len(entries), had)
	}
	if _, err := tx.Exec(`DELETE FROM kev`); err != nil {
		return 0, "", err
	}
	for _, e := range entries {
		if _, err := stmt.Exec(e.CveID, e.VendorProject, e.Product, e.VulnerabilityName, e.DateAdded, e.DueDate,
			e.Ransomware, e.RequiredAction, e.Notes, e.ShortDescription); err != nil {
			return 0, "", err
		}
	}
	return len(entries), "", tx.Commit()
}

func (s *Service) upsertVulns(rows []vulnRow) error {
	tx, err := s.st.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO vulns(id,source,title,description,published,modified,score,severity,vector,cwes,products,refs,patch,status)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET source=excluded.source,
		description=excluded.description,published=excluded.published,modified=excluded.modified,score=excluded.score,
		severity=excluded.severity,vector=excluded.vector,cwes=excluded.cwes,products=excluded.products,refs=excluded.refs,
		patch=MAX(vulns.patch, excluded.patch),status=excluded.status`)
	if err != nil {
		return err
	}
	for _, v := range rows {
		var score any
		if v.HasScore {
			score = v.Score
		}
		cw, _ := json.Marshal(nonNil(v.CWEs))
		pr, _ := json.Marshal(nonNilS(v.Products))
		rf, _ := json.Marshal(v.Refs)
		if _, err := stmt.Exec(v.ID, v.Source, v.Title, v.Description, v.Published, v.Modified, score, v.Severity,
			v.Vector, string(cw), string(pr), string(rf), b2i(v.Patch), v.Status); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) syncNVD(ctx context.Context) (int, string, error) {
	now := time.Now().UTC()
	from := now.AddDate(0, 0, -60)
	initial := true
	if c := s.cursor("nvd"); c != "" {
		if t, err := time.Parse(time.RFC3339, c); err == nil {
			from = t.Add(-time.Hour)
			initial = false
		}
	}
	if now.Sub(from) > 119*24*time.Hour {
		from = now.Add(-119 * 24 * time.Hour)
	}
	total := 0
	if initial {
		// every CVE known to be exploited in the wild, whatever its age
		n, err := s.fetchNVD(ctx, url.Values{"hasKev": {""}}, s.upsertVulns)
		total += n
		if err != nil {
			return total, "", fmt.Errorf("kev catalogue: %w", err)
		}
		select {
		case <-ctx.Done():
			return total, "", ctx.Err()
		case <-time.After(nvdPause):
		}
	}
	// first run: CVEs *published* in the window (lastMod would also pull thousands of
	// re-processed old CVEs); afterwards: anything modified since the last sync
	q := url.Values{
		"lastModStartDate": {from.Format(nvdTime)},
		"lastModEndDate":   {now.Format(nvdTime)},
	}
	if initial {
		q = url.Values{
			"pubStartDate": {from.Format(nvdTime)},
			"pubEndDate":   {now.Format(nvdTime)},
		}
	}
	n, err := s.fetchNVD(ctx, q, s.upsertVulns)
	total += n
	if err != nil {
		return total, "", err
	}
	return total, now.Format(time.RFC3339), nil
}

func (s *Service) syncGHSA(ctx context.Context) (int, string, error) {
	now := time.Now().UTC()
	since, pages := now.AddDate(0, 0, -60), 10
	if c := s.cursor("ghsa"); c != "" {
		if t, err := time.Parse(time.RFC3339, c); err == nil {
			since, pages = t.Add(-24*time.Hour), 5
		}
	}
	advs, err := s.fetchGHSA(ctx, since, pages)
	if len(advs) == 0 && err != nil {
		return 0, "", err
	}
	tx, txErr := s.st.DB.Begin()
	if txErr != nil {
		return 0, "", txErr
	}
	defer tx.Rollback()
	for _, a := range advs {
		raw, _ := json.Marshal(a)
		if _, e := tx.Exec(`INSERT INTO ghsa(id,cve,json,updated) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET
			cve=excluded.cve,json=excluded.json,updated=excluded.updated`, a.ID, a.CVE, string(raw), a.Updated); e != nil {
			return 0, "", e
		}
		id := a.CVE
		if id == "" {
			id = a.ID
		}
		var cwes []int
		for _, c := range a.CWEs {
			if m := cweRe.FindStringSubmatch(c.ID); m != nil {
				n, _ := strconv.Atoi(m[1])
				cwes = append(cwes, n)
			}
		}
		var prods []string
		patched := false
		for _, v := range a.Vulnerabilities {
			if len(prods) < 8 {
				prods = append(prods, v.Package.Ecosystem+" "+v.Package.Name)
			}
			patched = patched || v.FirstPatched != ""
		}
		var score any
		if a.CVSS.Score > 0 {
			score = a.CVSS.Score
		}
		cw, _ := json.Marshal(nonNil(cwes))
		pr, _ := json.Marshal(nonNilS(prods))
		refs, _ := json.Marshal([]Ref{{URL: a.URL, Tags: []string{"GitHub Advisory"}}})
		// NVD data wins if present: only insert when missing; always set title + patch flag
		if _, e := tx.Exec(`INSERT INTO vulns(id,source,title,description,published,modified,score,severity,vector,cwes,products,refs,patch)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET title=excluded.title, patch=MAX(vulns.patch,excluded.patch)`,
			id, "ghsa", a.Summary, a.Description, a.Published, a.Updated, score, severity(a.Severity),
			a.CVSS.Vector, string(cw), string(pr), string(refs), b2i(patched)); e != nil {
			return 0, "", e
		}
	}
	if e := tx.Commit(); e != nil {
		return 0, "", e
	}
	if err != nil { // partial success: keep what we got but do not advance the cursor
		return len(advs), "", nil
	}
	return len(advs), now.Format(time.RFC3339), nil
}

func (s *Service) syncExploitDB(ctx context.Context) (int, string, error) {
	rows, err := s.fetchExploitDB(ctx)
	if err != nil {
		return 0, "", err
	}
	tx, err := s.st.DB.Begin()
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO exploits(edb_id,cve,title,published,type,platform,verified) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(edb_id,cve) DO UPDATE SET title=excluded.title,verified=excluded.verified`)
	if err != nil {
		return 0, "", err
	}
	n := 0
	for _, r := range rows {
		for _, c := range r.CVEs {
			if _, err := stmt.Exec(r.ID, c, r.Title, r.Published, r.Type, r.Platform, b2i(r.Verified)); err != nil {
				return 0, "", err
			}
			n++
		}
	}
	return n, "", tx.Commit()
}

// prune keeps the DB small: drop non-KEV CVEs published more than ~13 months ago.
func (s *Service) prune() {
	cut := time.Now().AddDate(0, -13, 0).Format("2006-01-02")
	_, _ = s.st.DB.Exec(`DELETE FROM vulns WHERE published < ? AND id NOT IN (SELECT cve FROM kev)`, cut)
	_, _ = s.st.DB.Exec(`DELETE FROM ghsa WHERE updated < ? AND (cve IS NULL OR cve NOT IN (SELECT cve FROM kev))`, cut)
}

// ---- queries ----

var severities = []string{"CRITICAL", "HIGH", "MEDIUM", "LOW"}

// severity returns one of the names above, or nothing.
func severity(s string) string {
	if s = strings.ToUpper(s); slices.Contains(severities, s) {
		return s
	}
	return ""
}

type Filter struct {
	Q        string
	Severity []string
	KEV      bool
	Exploit  bool
	Patch    string // "" | "yes" | "no"
	Days     int
	CWE      int
	Sort     string // published | score | kev
	Page     int
	Limit    int
}

type Item struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Published   string   `json:"published"`
	Score       *float64 `json:"score"`
	Severity    string   `json:"severity"`
	CWEs        []int    `json:"cwes"`
	Products    []string `json:"products"`
	Patch       bool     `json:"patch"`
	KEV         bool     `json:"kev"`
	KEVAdded    string   `json:"kev_added,omitempty"`
	Ransomware  bool     `json:"ransomware"`
	Exploits    int      `json:"exploits"`
}

const itemCols = `v.id, v.title, v.description, v.published, v.score, v.severity, v.cwes, v.products, v.patch,
	k.cve IS NOT NULL, COALESCE(k.date_added,''), COALESCE(k.ransomware,''),
	(SELECT COUNT(*) FROM exploits e WHERE e.cve = v.id)`

func scanItem(sc interface{ Scan(...any) error }) (Item, error) {
	var it Item
	var score sql.NullFloat64
	var cwes, prods, ransom string
	var patch int
	err := sc.Scan(&it.ID, &it.Title, &it.Description, &it.Published, &score, &it.Severity, &cwes, &prods, &patch,
		&it.KEV, &it.KEVAdded, &ransom, &it.Exploits)
	if err != nil {
		return it, err
	}
	if score.Valid {
		it.Score = &score.Float64
	}
	_ = json.Unmarshal([]byte(cwes), &it.CWEs)
	_ = json.Unmarshal([]byte(prods), &it.Products)
	it.Patch = patch == 1
	it.Ransomware = strings.EqualFold(ransom, "Known")
	it.Description = truncate(it.Description, 400)
	return it, nil
}

func (s *Service) List(f Filter) ([]Item, int, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 30
	}
	f.Page = max(f.Page, 0)
	var where []string
	var args []any
	if f.Q != "" {
		like := "%" + strings.NewReplacer("%", `\%`, "_", `\_`).Replace(f.Q) + "%"
		where = append(where, `(v.id LIKE ? ESCAPE '\' OR v.title LIKE ? ESCAPE '\' OR v.description LIKE ? ESCAPE '\' OR v.products LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like)
	}
	if len(f.Severity) > 0 {
		var in []string
		for _, sv := range severities {
			if slices.ContainsFunc(f.Severity, func(s string) bool { return severity(s) == sv }) {
				in = append(in, "'"+sv+"'")
			}
		}
		if len(in) == 0 {
			// A filter was asked for but every requested value is unknown: match
			// nothing rather than emit an empty IN () (a SQLite syntax error).
			where = append(where, "0=1")
		} else {
			where = append(where, "v.severity IN ("+strings.Join(in, ",")+")")
		}
	}
	if f.KEV {
		where = append(where, "k.cve IS NOT NULL")
	}
	if f.Exploit {
		where = append(where, "EXISTS (SELECT 1 FROM exploits e WHERE e.cve=v.id)")
	}
	switch f.Patch {
	case "yes":
		where = append(where, "v.patch=1")
	case "no":
		where = append(where, "v.patch=0")
	}
	if f.CWE > 0 {
		where = append(where, "EXISTS (SELECT 1 FROM json_each(v.cwes) WHERE value=?)")
		args = append(args, f.CWE)
	}
	if f.Days > 0 {
		cut := time.Now().AddDate(0, 0, -f.Days).Format("2006-01-02")
		if f.Sort == "kev" {
			where = append(where, "k.date_added >= ?")
		} else {
			where = append(where, "v.published >= ?")
		}
		args = append(args, cut)
	}
	w := ""
	if len(where) > 0 {
		w = "WHERE " + strings.Join(where, " AND ")
	}
	order := "v.published DESC"
	switch f.Sort {
	case "score":
		order = "v.score IS NULL, v.score DESC, v.published DESC"
	case "kev":
		order = "k.date_added IS NULL, k.date_added DESC, v.published DESC"
	}
	var total int
	if err := s.st.DB.QueryRow(`SELECT COUNT(*) FROM vulns v LEFT JOIN kev k ON k.cve=v.id `+w, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT ` + itemCols + ` FROM vulns v LEFT JOIN kev k ON k.cve=v.id ` + w + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	rows, err := s.st.DB.Query(q, append(args, f.Limit, f.Page*f.Limit)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, it)
	}
	return out, total, rows.Err()
}

type KEVInfo struct {
	Vendor, Product, Name, DateAdded, Due, Ransomware, Action, Notes, Description string
}

type Exploit struct {
	EDB       int    `json:"edb_id"`
	Title     string `json:"title"`
	Published string `json:"published"`
	Type      string `json:"type"`
	Platform  string `json:"platform"`
	Verified  bool   `json:"verified"`
	URL       string `json:"url"`
}

type CWERef struct {
	ID   int    `json:"id"`
	Card *Card  `json:"card,omitempty"`
	URL  string `json:"url"`
}

type Detail struct {
	Item
	FullDescription string    `json:"full_description"`
	Vector          string    `json:"vector"`
	Explain         []Phrase  `json:"explain"`
	Refs            []Ref     `json:"refs"`
	KEVInfo         *KEVInfo  `json:"kev_info,omitempty"`
	Advisories      []GHSA    `json:"advisories"`
	ExploitList     []Exploit `json:"exploit_list"`
	CWEInfo         []CWERef  `json:"cwe_info"`
	Status          string    `json:"status"`
	Modified        string    `json:"modified"`
	Source          string    `json:"source"`
}

func (s *Service) Get(id string) (*Detail, error) {
	row := s.st.DB.QueryRow(`SELECT `+itemCols+`, v.description, v.vector, v.refs, v.status, v.modified, v.source
		FROM vulns v LEFT JOIN kev k ON k.cve=v.id WHERE v.id=?`, id)
	var d Detail
	var score sql.NullFloat64
	var cwes, prods, ransom, refs string
	var patch int
	err := row.Scan(&d.ID, &d.Title, &d.Description, &d.Published, &score, &d.Severity, &cwes, &prods, &patch,
		&d.KEV, &d.KEVAdded, &ransom, &d.Exploits, &d.FullDescription, &d.Vector, &refs, &d.Status, &d.Modified, &d.Source)
	if err != nil {
		return nil, err
	}
	if score.Valid {
		d.Score = &score.Float64
	}
	_ = json.Unmarshal([]byte(cwes), &d.CWEs)
	_ = json.Unmarshal([]byte(prods), &d.Products)
	_ = json.Unmarshal([]byte(refs), &d.Refs)
	d.Patch = patch == 1
	d.Ransomware = strings.EqualFold(ransom, "Known")
	d.Explain = ExplainVector(d.Vector)

	if d.KEV {
		var k KEVInfo
		if err := s.st.DB.QueryRow(`SELECT COALESCE(vendor,''),COALESCE(product,''),COALESCE(name,''),COALESCE(date_added,''),
			COALESCE(due,''),COALESCE(ransomware,''),COALESCE(action,''),COALESCE(notes,''),COALESCE(description,'') FROM kev WHERE cve=?`, id).
			Scan(&k.Vendor, &k.Product, &k.Name, &k.DateAdded, &k.Due, &k.Ransomware, &k.Action, &k.Notes, &k.Description); err == nil {
			d.KEVInfo = &k
		}
	}
	d.Advisories = []GHSA{}
	if rows, err := s.st.DB.Query(`SELECT json FROM ghsa WHERE cve=? OR id=?`, id, id); err == nil {
		for rows.Next() {
			var raw string
			var g GHSA
			if rows.Scan(&raw) == nil && json.Unmarshal([]byte(raw), &g) == nil {
				d.Advisories = append(d.Advisories, g)
				for _, v := range g.Vulnerabilities {
					if v.FirstPatched != "" {
						d.Patch = true
					}
				}
				// GHSA CWEs complement NVD's
				for _, c := range g.CWEs {
					if m := cweRe.FindStringSubmatch(c.ID); m != nil {
						n, _ := strconv.Atoi(m[1])
						if !containsInt(d.CWEs, n) {
							d.CWEs = append(d.CWEs, n)
						}
					}
				}
			}
		}
		rows.Close()
	}
	d.ExploitList = []Exploit{}
	if rows, err := s.st.DB.Query(`SELECT edb_id,title,published,type,platform,verified FROM exploits WHERE cve=? ORDER BY edb_id DESC LIMIT 20`, id); err == nil {
		for rows.Next() {
			var e Exploit
			var ver int
			if rows.Scan(&e.EDB, &e.Title, &e.Published, &e.Type, &e.Platform, &ver) == nil {
				e.Verified = ver == 1
				e.URL = fmt.Sprintf("https://www.exploit-db.com/exploits/%d", e.EDB)
				d.ExploitList = append(d.ExploitList, e)
			}
		}
		rows.Close()
	}
	sort.Ints(d.CWEs)
	for _, c := range d.CWEs {
		ref := CWERef{ID: c, URL: fmt.Sprintf("https://cwe.mitre.org/data/definitions/%d.html", c)}
		if card, ok := s.cards[c]; ok {
			cc := card
			ref.Card = &cc
		}
		d.CWEInfo = append(d.CWEInfo, ref)
	}
	if d.CWEInfo == nil {
		d.CWEInfo = []CWERef{}
	}
	return &d, nil
}

type SourceState struct {
	Source  string `json:"source"`
	LastRun string `json:"last_run"`
	LastOK  string `json:"last_ok"`
	Error   string `json:"error"`
	Items   int    `json:"items"`
}

type Stats struct {
	Total      int           `json:"total"`
	Last24h    int           `json:"last_24h"`
	Last7d     int           `json:"last_7d"`
	Critical7d int           `json:"critical_7d"`
	KEV30d     int           `json:"kev_30d"`
	KEVTotal   int           `json:"kev_total"`
	Sources    []SourceState `json:"sources"`
	Refreshing bool          `json:"refreshing"`
	LastFull   string        `json:"last_refresh"`
	Cards      int           `json:"cwe_cards"`
}

func (s *Service) Stats() Stats {
	st := Stats{Refreshing: s.Running(), LastFull: s.st.Setting("news_last_refresh", ""), Cards: len(s.cards)}
	d1 := time.Now().AddDate(0, 0, -1).UTC().Format("2006-01-02T15:04")
	d7 := time.Now().AddDate(0, 0, -7).Format("2006-01-02")
	d30 := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	db := s.st.DB
	_ = db.QueryRow(`SELECT COUNT(*) FROM vulns`).Scan(&st.Total)
	_ = db.QueryRow(`SELECT COUNT(*) FROM vulns WHERE published >= ?`, d1).Scan(&st.Last24h)
	_ = db.QueryRow(`SELECT COUNT(*) FROM vulns WHERE published >= ?`, d7).Scan(&st.Last7d)
	_ = db.QueryRow(`SELECT COUNT(*) FROM vulns WHERE published >= ? AND severity='CRITICAL'`, d7).Scan(&st.Critical7d)
	_ = db.QueryRow(`SELECT COUNT(*) FROM kev WHERE date_added >= ?`, d30).Scan(&st.KEV30d)
	_ = db.QueryRow(`SELECT COUNT(*) FROM kev`).Scan(&st.KEVTotal)
	rows, err := db.Query(`SELECT source, COALESCE(last_run,''), COALESCE(last_ok,''), COALESCE(error,''), COALESCE(items,0) FROM feed_state ORDER BY source`)
	if err == nil {
		for rows.Next() {
			var x SourceState
			if rows.Scan(&x.Source, &x.LastRun, &x.LastOK, &x.Error, &x.Items) == nil {
				st.Sources = append(st.Sources, x)
			}
		}
		rows.Close()
	}
	return st
}

func nonNil(a []int) []int {
	if a == nil {
		return []int{}
	}
	return a
}

func nonNilS(a []string) []string {
	if a == nil {
		return []string{}
	}
	return a
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func containsInt(a []int, n int) bool {
	for _, x := range a {
		if x == n {
			return true
		}
	}
	return false
}

// truncate cuts s to at most n bytes without splitting a UTF-8 character.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
