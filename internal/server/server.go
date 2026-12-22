// Package server exposes the JSON API, the web terminal and the embedded UI.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"academy/internal/config"
	"academy/internal/docker"
	"academy/internal/labs"
	"academy/internal/news"
	"academy/internal/placement"
	"academy/internal/store"
)

type Server struct {
	cfg  config.Config
	st   *store.Store
	dk   *docker.Client
	labs *labs.Manager
	news *news.Service
	pl   *placement.Engine
	ui   fs.FS
	ts   *tailnet

	mu     sync.Mutex
	tailIP string // where we listen on Tailscale, "" when we do not
}

func New(cfg config.Config, st *store.Store, dk *docker.Client, lm *labs.Manager, ns *news.Service, pl *placement.Engine, ui fs.FS) *Server {
	return &Server{cfg: cfg, st: st, dk: dk, labs: lm, news: ns, pl: pl, ui: ui, ts: &tailnet{sock: tailscaledSock}}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// system
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/settings", s.handleSettings)
	mux.HandleFunc("PUT /api/settings", s.handleSettingsPut)
	mux.HandleFunc("GET /api/progress", s.handleProgress)
	mux.HandleFunc("POST /api/backup", s.handleBackup)
	mux.HandleFunc("POST /api/reload", s.handleReload)
	// academy
	mux.HandleFunc("GET /api/paths", s.handlePaths)
	mux.HandleFunc("GET /api/labs", s.handleLabs)
	mux.HandleFunc("GET /api/labs/{id}", s.handleLab)
	mux.HandleFunc("POST /api/labs/{id}/start", s.handleLabStart)
	mux.HandleFunc("POST /api/labs/{id}/stop", s.handleLabStop)
	mux.HandleFunc("POST /api/labs/{id}/reset", s.handleLabReset)
	mux.HandleFunc("POST /api/labs/{id}/flag", s.handleFlag)
	mux.HandleFunc("POST /api/labs/{id}/answer", s.handleAnswer)
	mux.HandleFunc("POST /api/labs/{id}/hint", s.handleHint)
	mux.HandleFunc("POST /api/labs/{id}/surrender", s.handleSurrender)
	mux.HandleFunc("POST /api/labs/{id}/report", s.handleReport)
	mux.HandleFunc("GET /api/op", s.handleOp)
	mux.HandleFunc("GET /api/guides", s.handleGuides)
	mux.HandleFunc("GET /api/guides/{id}", s.handleGuide)
	mux.HandleFunc("GET /api/decks", s.handleDecks)
	mux.HandleFunc("GET /api/decks/{id}", s.handleDeck)
	mux.HandleFunc("POST /api/decks/{id}/answer", s.handleDeckAnswer)
	mux.HandleFunc("GET /api/maps", s.handleMaps)
	mux.HandleFunc("GET /api/exams", s.handleExams)
	mux.HandleFunc("GET /api/exams/{id}", s.handleExam)
	mux.HandleFunc("POST /api/exams/{id}/start", s.handleExamStart)
	mux.HandleFunc("GET /api/attempts/{id}", s.handleAttempt)
	mux.HandleFunc("POST /api/attempts/{id}/answer", s.handleAttemptAnswer)
	mux.HandleFunc("POST /api/attempts/{id}/flag", s.handleAttemptFlag)
	mux.HandleFunc("POST /api/attempts/{id}/pause", s.handleAttemptPause)
	mux.HandleFunc("POST /api/attempts/{id}/finish", s.handleAttemptFinish)
	mux.HandleFunc("GET /api/placement", s.handlePlacement)
	mux.HandleFunc("POST /api/placement/start", s.handlePlacementStart)
	mux.HandleFunc("POST /api/placement/answer", s.handlePlacementAnswer)
	mux.HandleFunc("GET /api/terminal", s.handleTerminal)
	// news
	mux.HandleFunc("GET /api/news", s.handleNews)
	mux.HandleFunc("GET /api/news/stats", s.handleNewsStats)
	mux.HandleFunc("POST /api/news/refresh", s.handleNewsRefresh)
	mux.HandleFunc("GET /api/news/{id}", s.handleNewsItem)
	mux.HandleFunc("GET /api/cwe/{id}", s.handleCWE)
	// UI (SPA)
	mux.Handle("/", s.spa())
	return s.guard(mux)
}

// guard decides which requests get in. There is no login, so it lets in only the owner's programs
// and devices (clientAllowed), and makes sure that a web page open in the owner's browser cannot use
// the academy: only known Host headers (against DNS rebinding), nothing that another site asked
// for, and state-changing requests must come from our own origin.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")

		if !s.clientAllowed(r) {
			http.Error(w, "The academy answers only its owner: the same user on this computer and, over Tailscale, the same person's devices. See ACADEMY_TAILSCALE in the README.", http.StatusForbidden)
			return
		}
		host, port := r.Host, ""
		if h, p, err := net.SplitHostPort(host); err == nil {
			host, port = h, p
		}
		host = strings.Trim(strings.ToLower(host), "[]")
		if _, err := strconv.ParseUint(port, 10, 16); port != "" && err != nil || !s.hostAllowed(r, host) {
			http.Error(w, "host not allowed", http.StatusMisdirectedRequest)
			return
		}
		// Browsers say who is asking. Another site may link to a page of ours, not call the API.
		if site := r.Header.Get("Sec-Fetch-Site"); strings.HasPrefix(r.URL.Path, "/api/") && site != "" && site != "same-origin" && site != "none" {
			http.Error(w, "cross-site request blocked", http.StatusForbidden)
			return
		}
		if r.Method != "GET" || strings.HasPrefix(r.URL.Path, "/api/terminal") {
			if o := r.Header.Get("Origin"); o != "" {
				if !s.sameOrigin(o, r.Host) {
					http.Error(w, "cross-origin request blocked", http.StatusForbidden)
					return
				}
			} else if !isLocalHost(host) {
				// a state-changing (or terminal) request from a non-local client
				// must carry an Origin we can verify
				http.Error(w, "missing origin", http.StatusForbidden)
				return
			}
		}
		// Second line of defence: even if some text got into a page as HTML, it could not run
		// scripts, load anything from elsewhere or send data out. xterm.js needs inline styles.
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
			"img-src 'self' data:; font-src 'self' data:; connect-src 'self' ws://"+r.Host+" wss://"+r.Host+"; "+
			"base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		if isLocalHost(host) { // elsewhere we are plain http, and browsers ignore it with a warning
			h.Set("Cross-Origin-Opener-Policy", "same-origin")
		}
		next.ServeHTTP(w, r)
	})
}

// hostAllowed reports whether a (host-only, lowercased) Host header is a name of the address that the
// client connected to. The names are not mixed: away from the tailnet, anybody who answers the DNS
// queries could give our Tailscale name the address 127.0.0.1.
func (s *Server) hostAllowed(r *http.Request, h string) bool {
	ip := serverIP(r)
	if ip.IsLoopback() {
		return isLocalHost(h)
	}
	return ip.IsValid() && (h == ip.String() || s.ts.isName(r.Context(), h))
}

func (s *Server) sameOrigin(origin, host string) bool {
	o := strings.TrimPrefix(strings.TrimPrefix(origin, "http://"), "https://")
	return strings.EqualFold(o, host)
}

// isLocalHost reports whether the (already host-only, lowercased) name is the loopback host,
// where a local client (the CLI, curl) may make state-changing requests without an Origin header.
func isLocalHost(h string) bool {
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// httpServer has no ReadTimeout on purpose: it would also cut requests that take long to answer.
func (s *Server) httpServer() *http.Server {
	return &http.Server{Handler: s.Handler(), ConnContext: withConn,
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
}

// Listen binds to localhost, which has two addresses. Both must be ours: a browser tries either, and
// behind the other one another program could show its own page as if it were the academy.
func Listen(port int) ([]net.Listener, error) {
	v4, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	v6, err := net.Listen("tcp", fmt.Sprintf("[::1]:%d", port))
	if errors.Is(err, syscall.EADDRINUSE) {
		_ = v4.Close()
		return nil, err
	}
	if err != nil { // no IPv6 on this computer
		return []net.Listener{v4}, nil
	}
	return []net.Listener{v4, v6}, nil
}

// Serve answers on the local listeners and, as soon as it appears, on the Tailscale address.
// It never listens on 0.0.0.0, so the platform is not reachable from the home LAN.
func (s *Server) Serve(ctx context.Context, local []net.Listener) error {
	srv := s.httpServer()
	for _, ln := range local {
		log.Printf("listening on http://%s", ln.Addr())
		go func() { _ = srv.Serve(ln) }()
	}
	if s.cfg.TailscaleBind {
		go s.tailscaleLoop(ctx, srv)
	} else {
		log.Printf("Tailscale bind off (set ACADEMY_TAILSCALE=1 to also reach it over Tailscale)")
	}
	<-ctx.Done()
	shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shut)
}

// tailscaleLoop follows the Tailscale address: it can appear after us, change or go away, and a
// socket that is already open would not notice.
func (s *Server) tailscaleLoop(ctx context.Context, srv *http.Server) {
	var ln net.Listener
	for {
		if ip := tailscaleIP(); ip != s.tailscale() {
			if ln != nil {
				_ = ln.Close()
				ln = nil
			}
			s.setTailscale("")
			if ip != "" {
				var err error
				if ln, err = net.Listen("tcp", net.JoinHostPort(ip, strconv.Itoa(s.cfg.Port))); err == nil {
					s.setTailscale(ip)
					who := "your own devices"
					if s.cfg.TailscaleAll {
						who = "every device of the tailnet"
					}
					log.Printf("listening on Tailscale http://%s:%d for %s", ip, s.cfg.Port, who)
					go func(ln net.Listener) { _ = srv.Serve(ln) }(ln)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
	}
}

// tailscale is the Tailscale address we listen on, "" when we do not.
func (s *Server) tailscale() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tailIP
}

func (s *Server) setTailscale(ip string) {
	s.mu.Lock()
	s.tailIP = ip
	s.mu.Unlock()
}

func (s *Server) spa() http.Handler {
	files := http.FileServer(http.FS(s.ui))
	if _, err := fs.Stat(s.ui, "index.html"); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "The interface was not built into this binary. Run: make build", http.StatusServiceUnavailable)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if st, err := fs.Stat(s.ui, p); err != nil || st.IsDir() {
			r.URL.Path = "/" // SPA fallback (and no directory listings)
			p = "index.html"
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type apiErr struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
	Data  any    `json:"data,omitempty"`
}

func writeErr(w http.ResponseWriter, err error) {
	var other labs.ErrOtherRunning
	var mem labs.ErrLowMemory
	switch {
	case errors.Is(err, labs.ErrUnknownLab):
		writeJSON(w, 404, apiErr{Error: err.Error(), Code: "unknown_lab"})
	case errors.Is(err, labs.ErrBusy):
		writeJSON(w, 409, apiErr{Error: err.Error(), Code: "busy"})
	case errors.Is(err, labs.ErrTimeOver):
		writeJSON(w, 403, apiErr{Error: err.Error(), Code: "time_over"})
	case errors.Is(err, labs.ErrHintsDisabled):
		writeJSON(w, 403, apiErr{Error: err.Error(), Code: "hints_disabled"})
	case errors.As(err, &other):
		writeJSON(w, 409, apiErr{Error: err.Error(), Code: "other_running", Data: map[string]string{"lab": other.ID}})
	case errors.As(err, &mem):
		writeJSON(w, 507, apiErr{Error: err.Error(), Code: "low_memory", Data: map[string]int{"need_mb": mem.NeedMB, "free_mb": mem.FreeMB}})
	default:
		writeJSON(w, 500, apiErr{Error: err.Error()})
	}
}

func readJSON(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	return json.NewDecoder(r.Body).Decode(v)
}
