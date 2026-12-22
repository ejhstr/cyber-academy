package news

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"academy/internal/store"
)

// answer makes a Service whose every request gets this response body.
func answer(body func() io.Reader) *Service {
	return &Service{http: &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(body())}, nil
	})}}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// failing gives some text and then the same error for ever, like a connection that broke.
type failing struct {
	io.Reader
	err error
}

func (f failing) Read(p []byte) (int, error) {
	if n, _ := f.Reader.Read(p); n > 0 {
		return n, nil
	}
	return 0, f.err
}

// within fails the test, instead of hanging, when f does not come back.
func within(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("still running")
	}
}

const edbHeader = "id,file,description,date_published,author,type,platform,port,date_added,date_updated,verified,codes\n"

func TestExploitDB(t *testing.T) {
	rows := edbHeader +
		"1,a,First,2024-01-01,x,remote,linux,,,,1,CVE-2024-0001\n" +
		"2,b,\"broken\"quote\",2024-01-01,x,remote,linux,,,,0,CVE-2024-0002\n" +
		"3,c,No CVE,2024-01-01,x,remote,linux,,,,0,OSVDB-1\n" +
		"4,d,Last,2024-01-01,x,remote,linux,,,,0,CVE-2024-0004;CVE-2024-0005\n"
	got, err := answer(func() io.Reader { return strings.NewReader(rows) }).fetchExploitDB(context.Background())
	if err != nil || len(got) != 3 || got[0].ID != 1 || !got[0].Verified || len(got[2].CVEs) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}

	broken := errors.New("connection reset")
	within(t, func() {
		_, err := answer(func() io.Reader { return failing{strings.NewReader(rows), broken} }).fetchExploitDB(context.Background())
		if !errors.Is(err, broken) {
			t.Errorf("a broken connection gave %v", err)
		}
	})
}

func TestFeedTooLarge(t *testing.T) {
	endless := func() io.Reader { return io.MultiReader(strings.NewReader(edbHeader), zeros{}) }
	within(t, func() {
		var big *http.MaxBytesError
		if _, err := answer(endless).fetchExploitDB(context.Background()); !errors.As(err, &big) {
			t.Errorf("csv: got %v", err)
		}
		if _, err := answer(func() io.Reader { return io.MultiReader(strings.NewReader(`{"vulnerabilities":[{"notes":"`), zeros{}) }).fetchKEV(context.Background()); !errors.As(err, &big) {
			t.Errorf("json: got %v", err)
		}
	})
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = '0'
	}
	return len(p), nil
}

// A nonsensical page size must not make us ask for the same page for ever.
func TestNVDPagingStops(t *testing.T) {
	for _, size := range []string{"0", "-1", "2000"} {
		pages := 0
		s := answer(func() io.Reader {
			return strings.NewReader(`{"resultsPerPage":` + size + `,"totalResults":100000,"vulnerabilities":[]}`)
		})
		within(t, func() {
			if _, err := s.fetchNVD(context.Background(), nil, func([]vulnRow) error { pages++; return nil }); err != nil {
				t.Error(err)
			}
		})
		if pages != 1 {
			t.Errorf("page size %s: %d pages", size, pages)
		}
	}

	// nor must a total that is never reached
	defer func(d time.Duration) { nvdPause = d }(nvdPause)
	nvdPause = 0
	pages := 0
	s := answer(func() io.Reader {
		return strings.NewReader(`{"resultsPerPage":1,"totalResults":2000000000,"vulnerabilities":[{"cve":{"id":"CVE-2026-1234"}}]}`)
	})
	within(t, func() {
		if _, err := s.fetchNVD(context.Background(), nil, func([]vulnRow) error { pages++; return nil }); err == nil || pages != nvdPages {
			t.Errorf("endless list: %d pages, %v", pages, err)
		}
	})
}

// Ids and severities end up in pages and addresses: from a feed only the known forms get in.
func TestFeedIdentifiers(t *testing.T) {
	body := `{"totalResults":3,"vulnerabilities":[
		{"cve":{"id":"CVE-2026-1234","metrics":{"cvssMetricV31":[{"cvssData":{"baseScore":9.8,"baseSeverity":"<b>"}}]}}},
		{"cve":{"id":"../settings"}},
		{"cve":{"id":"CVE-2026-1234/../x"}}]}`
	var got []vulnRow
	s := answer(func() io.Reader { return strings.NewReader(body) })
	if _, err := s.fetchNVD(context.Background(), nil, func(rows []vulnRow) error { got = append(got, rows...); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "CVE-2026-1234" || got[0].Severity != "" {
		t.Errorf("got %+v", got)
	}
}

// The KEV catalogue comes whole: entries that CISA took back go away, but a list cut short is refused.
func TestKEVReplaced(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sync := func(ids ...string) error {
		body := `{"vulnerabilities":[{"cveID":"` + strings.Join(ids, `"},{"cveID":"`) + `"}]}`
		s := answer(func() io.Reader { return strings.NewReader(body) })
		s.st = st
		_, _, err := s.syncKEV(context.Background())
		return err
	}
	stored := func() (ids []string) {
		rows, err := st.DB.Query(`SELECT cve FROM kev ORDER BY cve`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			_ = rows.Scan(&id)
			ids = append(ids, id)
		}
		return ids
	}
	if err := sync("CVE-2026-0001", "CVE-2026-0002", "CVE-2026-0003", "CVE-2026-0004"); err != nil {
		t.Fatal(err)
	}
	if err := sync("CVE-2026-0001", "CVE-2026-0003", "CVE-2026-0004"); err != nil {
		t.Fatal(err)
	}
	want := []string{"CVE-2026-0001", "CVE-2026-0003", "CVE-2026-0004"}
	if got := stored(); !slices.Equal(got, want) {
		t.Errorf("after an entry was taken back: %v", got)
	}
	if err := sync("not an id"); err == nil || !slices.Equal(stored(), want) {
		t.Errorf("a list cut short: %v, %v", err, stored())
	}
}

// An unknown severity filter must return nothing, not a SQL error (regression:
// an all-unknown filter once built "v.severity IN ()" and failed the query).
func TestListSeverityFilter(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.DB.Exec(`INSERT INTO vulns(id,source,title,severity,published) VALUES('CVE-2026-1111','nvd','x','HIGH','2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	s := &Service{st: st}
	for _, tc := range []struct {
		name string
		sev  []string
		want int
	}{
		{"valid matches", []string{"HIGH"}, 1},
		{"valid no match", []string{"LOW"}, 0},
		{"all unknown", []string{"bogus", "../x"}, 0},
		{"mixed keeps valid", []string{"bogus", "high"}, 1},
	} {
		items, _, err := s.List(Filter{Severity: tc.sev})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(items) != tc.want {
			t.Errorf("%s: got %d items, want %d", tc.name, len(items), tc.want)
		}
	}
}

// One feed with a surprise in it must not stop the academy.
func TestFeedPanic(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Service{st: st}
	s.runSource(context.Background(), "nvd", func(context.Context) (int, string, error) { panic("surprise") })
	var text string
	if err := st.DB.QueryRow(`SELECT COALESCE(MAX(error),'') FROM feed_state WHERE source='nvd'`).Scan(&text); err != nil || !strings.Contains(text, "surprise") {
		t.Errorf("recorded %q, %v", text, err)
	}
}
