package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"academy/internal/config"
)

// serve starts the real guard on a loopback port, in front of a handler that always answers "in".
func serve(t *testing.T, s *Server) string {
	return serveOn(t, s, func(ln net.Listener) net.Listener { return ln })
}

func serveOn(t *testing.T, s *Server, wrap func(net.Listener) net.Listener) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{ConnContext: withConn, Handler: s.guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "in")
	}))}
	go srv.Serve(wrap(ln))
	t.Cleanup(func() { srv.Close() })
	return ln.Addr().String()
}

// tailListener makes every connection look like one from the owner's phone over Tailscale.
type tailListener struct{ net.Listener }
type tailConn struct{ net.Conn }

func (l tailListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	return tailConn{c}, err
}
func (tailConn) LocalAddr() net.Addr  { return &net.TCPAddr{IP: net.IPv4(100, 64, 0, 1), Port: 8787} }
func (tailConn) RemoteAddr() net.Addr { return &net.TCPAddr{IP: net.IPv4(100, 64, 0, 2), Port: 50000} }

// raw sends a request exactly as written: net/http would tidy up the headers we want to test.
func raw(t *testing.T, addr, req string) *http.Response {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprint(c, strings.ReplaceAll(req, "\n", "\r\n")+"\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatalf("%q: %v", req, err)
	}
	return resp
}

func TestGuard(t *testing.T) {
	s := New(config.Config{TailscaleBind: true}, nil, nil, nil, nil, nil, nil)
	s.ts.sock = fakeTailscaled(t, status(nil, nil))
	addr := serve(t, s)
	_, port, _ := net.SplitHostPort(addr)
	ours := "Host: localhost:" + port
	cases := []struct {
		name, req string
		want      int
	}{
		{"our page", "GET /api/x HTTP/1.1\n" + ours, 200},
		{"by address", "GET /api/x HTTP/1.1\nHost: " + addr, 200},
		{"command line", "POST /api/x HTTP/1.1\n" + ours, 200},
		{"our page writes", "POST /api/x HTTP/1.1\n" + ours + "\nOrigin: http://localhost:" + port + "\nSec-Fetch-Site: same-origin", 200},

		{"DNS rebinding", "GET /api/x HTTP/1.1\nHost: evil.example:" + port, 421},
		{"rebinding, look-alike", "GET /api/x HTTP/1.1\nHost: localhost.evil.example:" + port, 421},
		{"rebinding, trailing dot", "GET /api/x HTTP/1.1\nHost: evil.example.:" + port, 421},
		{"rebinding, full URL", "GET http://evil.example/api/x HTTP/1.1\n" + ours, 421},
		{"no host", "GET /api/x HTTP/1.0", 421},
		{"address of the network", "GET /api/x HTTP/1.1\nHost: 192.168.1.10:" + port, 421},
		{"rebinding, our Tailscale address", "GET /api/x HTTP/1.1\nHost: 100.64.0.1:" + port, 421},
		{"rebinding, our Tailscale name", "GET /api/x HTTP/1.1\nHost: desk.tail0000.ts.net:" + port, 421},
		{"text after the port", "GET /api/x HTTP/1.1\nHost: localhost:80;x", 421},

		{"another site writes", "POST /api/x HTTP/1.1\n" + ours + "\nOrigin: http://evil.example", 403},
		{"another port writes", "POST /api/x HTTP/1.1\n" + ours + "\nOrigin: http://localhost:3000", 403},
		{"sandboxed page writes", "POST /api/x HTTP/1.1\n" + ours + "\nOrigin: null", 403},
		{"another site opens a terminal", "GET /api/terminal HTTP/1.1\n" + ours + "\nOrigin: http://evil.example", 403},
		{"another site reads", "GET /api/x HTTP/1.1\n" + ours + "\nSec-Fetch-Site: cross-site", 403},
		{"another port reads", "GET /api/x HTTP/1.1\n" + ours + "\nSec-Fetch-Site: same-site", 403},
		{"another site links to a page", "GET / HTTP/1.1\n" + ours + "\nSec-Fetch-Site: cross-site", 200},
	}
	for _, c := range cases {
		resp := raw(t, addr, c.req)
		if resp.StatusCode != c.want {
			t.Errorf("%s: got %d, want %d", c.name, resp.StatusCode, c.want)
		}
		// refused or not, a response can neither be framed nor loaded by another site
		if resp.Header.Get("X-Frame-Options") != "DENY" || resp.Header.Get("Cross-Origin-Resource-Policy") != "same-origin" {
			t.Errorf("%s: missing security headers", c.name)
		}
		if resp.StatusCode == 200 && !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'; script-src 'self';") {
			t.Errorf("%s: policy %q", c.name, resp.Header.Get("Content-Security-Policy"))
		}
	}
}

// Over Tailscale a request without Origin could come from a page of another site: only a program
// on this computer may leave it out.
func TestGuardOverTailscale(t *testing.T) {
	s := New(config.Config{TailscaleBind: true}, nil, nil, nil, nil, nil, nil)
	s.ts.sock = fakeTailscaled(t, status(nil, nil))
	addr := serveOn(t, s, func(ln net.Listener) net.Listener { return tailListener{ln} })
	for _, c := range []struct {
		name, req string
		want      int
	}{
		{"read by address", "GET /api/x HTTP/1.1\nHost: 100.64.0.1:8787", 200},
		{"read by name", "GET /api/x HTTP/1.1\nHost: Desk.tail0000.ts.net:8787", 200},
		{"read by short name", "GET /api/x HTTP/1.1\nHost: desk:8787", 200},
		{"name of another device", "GET /api/x HTTP/1.1\nHost: phone:8787", 421},
		{"passes for a local program", "POST /api/x HTTP/1.1\nHost: localhost:8787", 421},
		{"write without origin", "POST /api/x HTTP/1.1\nHost: desk:8787", 403},
		{"write with origin", "POST /api/x HTTP/1.1\nHost: desk:8787\nOrigin: http://desk:8787", 200},
	} {
		if resp := raw(t, addr, c.req); resp.StatusCode != c.want {
			t.Errorf("%s: got %d, want %d", c.name, resp.StatusCode, c.want)
		}
	}
}

func status(selfTags, peerTags []string) map[string]any {
	node := func(user int, tags []string, name, ip string) map[string]any {
		return map[string]any{"UserID": user, "Tags": tags, "DNSName": name + ".tail0000.ts.net.", "TailscaleIPs": []string{ip, "fd7a::" + ip[strings.LastIndexByte(ip, '.')+1:]}}
	}
	return map[string]any{
		"Self":           node(7, selfTags, "desk", "100.64.0.1"),
		"CurrentTailnet": map[string]any{"MagicDNSEnabled": true},
		"Peer": map[string]any{
			"a": node(7, peerTags, "phone", "100.64.0.2"),
			"b": node(8, nil, "friend", "100.64.0.3"),
		},
	}
}

func fakeTailscaled(t *testing.T, answer any) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ts") // t.TempDir() can be too long for a socket
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/localapi/v0/status" || answer == nil {
			http.Error(w, "no", 500)
			return
		}
		_ = json.NewEncoder(w).Encode(answer)
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close(); os.RemoveAll(dir) })
	return sock
}

func TestTailscaleClients(t *testing.T) {
	const phone, friend, self, stranger = "100.64.0.2", "100.64.0.3", "100.64.0.1", "100.64.0.9"
	own, all := config.Config{TailscaleBind: true}, config.Config{TailscaleBind: true, TailscaleAll: true}
	cases := []struct {
		name   string
		cfg    config.Config
		answer any
		client string
		want   bool
	}{
		{"own device", own, status(nil, nil), phone, true},
		{"own device over IPv6", own, status(nil, nil), "fd7a::2", true},
		{"device of another person", own, status(nil, nil), friend, false},
		{"unknown device", own, status(nil, nil), stranger, false},
		{"tagged device", own, status(nil, []string{"tag:server"}), phone, false},
		{"this computer is tagged too", own, status([]string{"tag:server"}, nil), phone, false},
		{"tailscaled does not answer", own, nil, phone, false},
		{"container or LAN", own, status(nil, nil), "172.17.0.2", false},
		{"Tailscale off", config.Config{}, status(nil, nil), phone, false},
		{"everyone let in", all, status(nil, nil), friend, true},
		{"everyone let in, but not a container", all, status(nil, nil), "172.17.0.2", false},
		// a connection from this computer to its own address needs the owner of the socket
		{"this computer, owner unknown", own, status(nil, nil), self, false},
	}
	for _, c := range cases {
		s := New(c.cfg, nil, nil, nil, nil, nil, nil)
		s.ts.sock = fakeTailscaled(t, c.answer)
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = net.JoinHostPort(c.client, "40000")
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, net.TCPAddrFromAddrPort(netip.MustParseAddrPort("100.64.0.1:8787"))))
		if got := s.clientAllowed(r); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// A device added to the tailnet, or taken away, counts within seconds.
func TestTailscaleRefresh(t *testing.T) {
	answer := status(nil, nil)
	ts := &tailnet{sock: fakeTailscaled(t, answer)}
	phone := netip.MustParseAddr("100.64.0.2")
	if !ts.owns(t.Context(), phone) {
		t.Fatal("own device refused")
	}
	delete(answer["Peer"].(map[string]any), "a")
	ts.at = ts.at.Add(-tailscaleRetry - time.Second)
	if !ts.owns(t.Context(), phone) {
		t.Fatal("a known device needs no new question yet")
	}
	ts.at = ts.at.Add(-tailscaleFresh)
	if ts.owns(t.Context(), phone) {
		t.Fatal("removed device still let in")
	}
}

func TestSocketOwner(t *testing.T) {
	const table = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:2253 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 28793 1 0000000000000000 100 0 0 10 0
   1: 0100007F:9C40 0100007F:2253 01 00000000:00000000 00:00000000 00000000  1001        0 30001 1 0000000000000000 20 4 30 10 -1
   2: 0100007F:2253 0100007F:9C40 01 00000000:00000000 00:00000000 00000000  1000        0 30002 1 0000000000000000 20 4 30 10 -1
   3: 0100007F:9C41 0100007F:2253 06 00000000:00000000 03:00001770 00000000     0        0 0 3 0000000000000000
   4: 0000000000000000FFFF00000100007F:9C42 0000000000000000FFFF00000100007F:2253 01 00000000:00000000 00:00000000 00000000  1002        0 30003 1 0000000000000000 20 4 30 10 -1
`
	if isAddr("7F000001:2253", netip.MustParseAddrPort("127.0.0.1:8787")) {
		t.Skip("the table above is from a little-endian machine")
	}
	server := netip.MustParseAddrPort("127.0.0.1:8787")
	for _, c := range []struct {
		client string
		uid    int
		ok     bool
	}{
		{"127.0.0.1:40000", 1001, true},
		{"127.0.0.1:40001", 0, false}, // already closed: listed as root's, but it says nothing
		{"127.0.0.1:40002", 1002, true},
		{"127.0.0.1:40003", 0, false},
	} {
		if uid, ok := socketOwner(table, netip.MustParseAddrPort(c.client), server); uid != c.uid || ok != c.ok {
			t.Errorf("%s: got %d %v, want %d %v", c.client, uid, ok, c.uid, c.ok)
		}
	}
}
