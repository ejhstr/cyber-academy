package news

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const userAgent = "academy-news/1.0 (self-hosted learning platform)"

func (s *Service) get(ctx context.Context, u string, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		return nil, fmt.Errorf("%s: HTTP %d %s", u, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	resp.Body = http.MaxBytesReader(nil, resp.Body, maxFeed)
	return resp, nil
}

// maxFeed is the most we read of one response, after decompression: about three times the largest
// feed of today. The whole service has 256 MB.
const maxFeed = 32 << 20

// ---------------- NVD ----------------

type nvdResponse struct {
	ResultsPerPage  int `json:"resultsPerPage"`
	StartIndex      int `json:"startIndex"`
	TotalResults    int `json:"totalResults"`
	Vulnerabilities []struct {
		CVE nvdCVE `json:"cve"`
	} `json:"vulnerabilities"`
}

type nvdCVE struct {
	ID           string `json:"id"`
	Published    string `json:"published"`
	LastModified string `json:"lastModified"`
	VulnStatus   string `json:"vulnStatus"`
	Descriptions []struct {
		Lang  string `json:"lang"`
		Value string `json:"value"`
	} `json:"descriptions"`
	Metrics map[string][]struct {
		Type     string `json:"type"` // Primary | Secondary
		CvssData struct {
			Version      string  `json:"version"`
			VectorString string  `json:"vectorString"`
			BaseScore    float64 `json:"baseScore"`
			BaseSeverity string  `json:"baseSeverity"`
		} `json:"cvssData"`
		BaseSeverity string `json:"baseSeverity"` // v2 puts it here
	} `json:"metrics"`
	Weaknesses []struct {
		Description []struct {
			Value string `json:"value"`
		} `json:"description"`
	} `json:"weaknesses"`
	Configurations []struct {
		Nodes []struct {
			CpeMatch []struct {
				Criteria   string `json:"criteria"`
				Vulnerable bool   `json:"vulnerable"`
			} `json:"cpeMatch"`
		} `json:"nodes"`
	} `json:"configurations"`
	References []struct {
		URL  string   `json:"url"`
		Tags []string `json:"tags"`
	} `json:"references"`
}

var (
	cweRe = regexp.MustCompile(`^CWE-(\d+)$`)
	idRe  = regexp.MustCompile(`^(CVE-\d{4}-\d{4,}|GHSA(-[0-9a-z]{4}){3})$`) // ids end up in addresses of ours
)

type Ref struct {
	URL  string   `json:"url"`
	Tags []string `json:"tags,omitempty"`
}

func (c *nvdCVE) toVuln() vulnRow {
	v := vulnRow{ID: c.ID, Source: "nvd", Published: c.Published, Modified: c.LastModified, Status: c.VulnStatus}
	for _, d := range c.Descriptions {
		if d.Lang == "en" {
			v.Description = d.Value
			break
		}
	}
	// prefer the newest CVSS version, Primary (NVD) score over Secondary (CNA)
	for _, key := range []string{"cvssMetricV40", "cvssMetricV31", "cvssMetricV30", "cvssMetricV2"} {
		ms := c.Metrics[key]
		if len(ms) == 0 {
			continue
		}
		best := ms[0]
		for _, m := range ms {
			if m.Type == "Primary" {
				best = m
				break
			}
		}
		v.Score = best.CvssData.BaseScore
		v.Vector = best.CvssData.VectorString
		v.Severity = best.CvssData.BaseSeverity
		if v.Severity == "" {
			v.Severity = best.BaseSeverity
		}
		if v.Severity == "" {
			v.Severity = SeverityFromScore(v.Score)
		}
		v.Severity = severity(v.Severity)
		v.HasScore = true
		break
	}
	seen := map[int]bool{}
	for _, w := range c.Weaknesses {
		for _, d := range w.Description {
			if m := cweRe.FindStringSubmatch(d.Value); m != nil {
				n, _ := strconv.Atoi(m[1])
				if !seen[n] {
					seen[n] = true
					v.CWEs = append(v.CWEs, n)
				}
			}
		}
	}
	prod := map[string]bool{}
	for _, cfg := range c.Configurations {
		for _, n := range cfg.Nodes {
			for _, m := range n.CpeMatch {
				if !m.Vulnerable {
					continue
				}
				p := strings.Split(m.Criteria, ":")
				if len(p) > 4 {
					name := strings.ReplaceAll(p[3]+" "+p[4], "_", " ")
					if !prod[name] && len(prod) < 8 {
						prod[name] = true
						v.Products = append(v.Products, name)
					}
				}
			}
		}
	}
	for _, r := range c.References {
		if len(v.Refs) >= 25 {
			break
		}
		v.Refs = append(v.Refs, Ref{URL: r.URL, Tags: r.Tags})
		for _, t := range r.Tags {
			if t == "Patch" || t == "Vendor Advisory" && strings.Contains(strings.ToLower(r.URL), "patch") {
				v.Patch = true
			}
		}
	}
	return v
}

const (
	nvdTime  = "2006-01-02T15:04:05.000Z"
	nvdPages = 50 // of 2000 CVEs: many more than 120 days bring
)

var nvdPause = 7 * time.Second // between two requests: the public limit is 5 in 30 seconds

// fetchNVD pulls CVEs modified in [from, to] (max 120-day window per NVD rules).
func (s *Service) fetchNVD(ctx context.Context, extra url.Values, onPage func([]vulnRow) error) (int, error) {
	total := 0
	start := 0
	for page := 1; ; page++ {
		q := url.Values{}
		for k, v := range extra {
			q[k] = v
		}
		q.Set("resultsPerPage", "2000")
		q.Set("startIndex", strconv.Itoa(start))
		var r nvdResponse
		var err error
		// NVD is often slow/overloaded: retry transient failures with backoff
		for attempt := 0; attempt < 4; attempt++ {
			if attempt > 0 {
				select {
				case <-ctx.Done():
					return total, ctx.Err()
				case <-time.After(time.Duration(attempt*20) * time.Second):
				}
			}
			var resp *http.Response
			resp, err = s.get(ctx, "https://services.nvd.nist.gov/rest/json/cves/2.0?"+q.Encode(), "application/json")
			if err != nil {
				continue
			}
			r = nvdResponse{}
			err = json.NewDecoder(resp.Body).Decode(&r)
			resp.Body.Close()
			if err == nil {
				break
			}
			err = fmt.Errorf("nvd decode: %w", err)
		}
		if err != nil {
			return total, err
		}
		rows := make([]vulnRow, 0, len(r.Vulnerabilities))
		for i := range r.Vulnerabilities {
			if strings.HasPrefix(r.Vulnerabilities[i].CVE.VulnStatus, "Rejected") || !idRe.MatchString(r.Vulnerabilities[i].CVE.ID) {
				continue
			}
			rows = append(rows, r.Vulnerabilities[i].CVE.toVuln())
		}
		if err := onPage(rows); err != nil {
			return total, err
		}
		total += len(r.Vulnerabilities)
		start += r.ResultsPerPage
		if r.ResultsPerPage <= 0 || len(r.Vulnerabilities) == 0 || start >= r.TotalResults {
			return total, nil
		}
		if page == nvdPages {
			return total, fmt.Errorf("nvd: more than %d pages", nvdPages)
		}
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		case <-time.After(nvdPause):
		}
	}
}

// ---------------- CISA KEV ----------------

type kevEntry struct {
	CveID             string `json:"cveID"`
	VendorProject     string `json:"vendorProject"`
	Product           string `json:"product"`
	VulnerabilityName string `json:"vulnerabilityName"`
	DateAdded         string `json:"dateAdded"`
	ShortDescription  string `json:"shortDescription"`
	RequiredAction    string `json:"requiredAction"`
	DueDate           string `json:"dueDate"`
	Ransomware        string `json:"knownRansomwareCampaignUse"`
	Notes             string `json:"notes"`
}

func (s *Service) fetchKEV(ctx context.Context) ([]kevEntry, error) {
	resp, err := s.get(ctx, "https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json", "application/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var r struct {
		Vulnerabilities []kevEntry `json:"vulnerabilities"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(r.Vulnerabilities, func(e kevEntry) bool { return !idRe.MatchString(e.CveID) }), nil
}

// ---------------- GitHub Security Advisories ----------------

type GHSA struct {
	ID          string `json:"ghsa_id"`
	CVE         string `json:"cve_id"`
	URL         string `json:"html_url"`
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Severity    string `json:"severity"`
	Published   string `json:"published_at"`
	Updated     string `json:"updated_at"`
	CVSS        struct {
		Vector string  `json:"vector_string"`
		Score  float64 `json:"score"`
	} `json:"cvss"`
	CWEs []struct {
		ID   string `json:"cwe_id"`
		Name string `json:"name"`
	} `json:"cwes"`
	Vulnerabilities []struct {
		Package struct {
			Ecosystem string `json:"ecosystem"`
			Name      string `json:"name"`
		} `json:"package"`
		VulnerableRange string `json:"vulnerable_version_range"`
		FirstPatched    string `json:"first_patched_version"`
	} `json:"vulnerabilities"`
}

var linkNext = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// fetchGHSA pages through reviewed advisories updated since `since` (max `maxPages`).
func (s *Service) fetchGHSA(ctx context.Context, since time.Time, maxPages int) ([]GHSA, error) {
	u := "https://api.github.com/advisories?type=reviewed&per_page=100&sort=updated&direction=desc&updated=" +
		url.QueryEscape(">="+since.UTC().Format("2006-01-02"))
	var all []GHSA
	for page := 0; page < maxPages && u != ""; page++ {
		resp, err := s.get(ctx, u, "application/vnd.github+json")
		if err != nil {
			return all, err
		}
		var batch []GHSA
		err = json.NewDecoder(resp.Body).Decode(&batch)
		link := resp.Header.Get("Link")
		resp.Body.Close()
		if err != nil {
			return all, err
		}
		for _, a := range batch {
			if idRe.MatchString(a.ID) && (a.CVE == "" || idRe.MatchString(a.CVE)) {
				all = append(all, a)
			}
		}
		u = ""
		// Follow GitHub's pagination link only if it stays on the API host over HTTPS.
		if m := linkNext.FindStringSubmatch(link); m != nil {
			if nu, err := url.Parse(m[1]); err == nil && nu.Scheme == "https" && nu.Host == "api.github.com" {
				u = nu.String()
			}
		}
	}
	return all, nil
}

// ---------------- Exploit-DB ----------------

type edbRow struct {
	ID        int
	CVEs      []string
	Title     string
	Published string
	Type      string
	Platform  string
	Verified  bool
}

var cveIDRe = regexp.MustCompile(`CVE-\d{4}-\d{4,}`)

func (s *Service) fetchExploitDB(ctx context.Context) ([]edbRow, error) {
	resp, err := s.get(ctx, "https://gitlab.com/exploit-database/exploitdb/-/raw/main/files_exploits.csv", "text/csv")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	r := csv.NewReader(resp.Body)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	col := map[string]int{}
	for i, h := range header {
		col[h] = i
	}
	last := 0 // of the columns we read
	for _, n := range []string{"id", "description", "date_published", "type", "platform", "verified", "codes"} {
		i, ok := col[n]
		if !ok {
			return nil, fmt.Errorf("exploitdb csv: missing column %q", n)
		}
		last = max(last, i)
	}
	var out []edbRow
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if _, bad := err.(*csv.ParseError); bad {
			continue // a malformed line: skip it
		}
		if err != nil {
			return nil, err // the connection broke, and every further read would say so again
		}
		if len(rec) <= last {
			continue
		}
		cves := cveIDRe.FindAllString(rec[col["codes"]], -1)
		if len(cves) == 0 {
			continue
		}
		id, _ := strconv.Atoi(rec[col["id"]])
		out = append(out, edbRow{
			ID: id, CVEs: cves, Title: rec[col["description"]], Published: rec[col["date_published"]],
			Type: rec[col["type"]], Platform: rec[col["platform"]], Verified: rec[col["verified"]] == "1",
		})
	}
	return out, nil
}
