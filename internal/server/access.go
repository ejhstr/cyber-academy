package server

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Who may use the academy. There is no login, so the server looks at the connection itself: it
// answers programs run by the same user on this computer and, over Tailscale, the devices of the
// same person. guard() adds the checks against web pages that try to use the owner's browser.

type localKey struct{}

// withConn remembers, for each connection, how to find out whether it comes from our own user.
// The answer cannot change, so it is looked up once.
func withConn(ctx context.Context, c net.Conn) context.Context {
	return context.WithValue(ctx, localKey{}, sync.OnceValue(func() bool {
		client, err1 := netip.ParseAddrPort(c.RemoteAddr().String())
		server, err2 := netip.ParseAddrPort(c.LocalAddr().String())
		return err1 == nil && err2 == nil && sameUser(client, server)
	}))
}

// clientAllowed reports whether the other end of the connection may use the academy.
func (s *Server) clientAllowed(r *http.Request) bool {
	client, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := client.Addr().Unmap()
	if ip.IsLoopback() || ip == serverIP(r) {
		same, ok := r.Context().Value(localKey{}).(func() bool)
		return ok && same()
	}
	if s.cfg.TailscaleAll && tailscaleRange.Contains(ip) {
		return true
	}
	return s.cfg.TailscaleBind && s.ts.owns(r.Context(), ip)
}

// serverIP is the address of ours that the client connected to.
func serverIP(r *http.Request) netip.Addr {
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		if ap, err := netip.ParseAddrPort(a.String()); err == nil {
			return ap.Addr().Unmap()
		}
	}
	return netip.Addr{}
}

// ---- this computer ----

// sameUser reports whether a program on this computer that is connected to us runs as our own user.
// Root is refused too: it needs no permission from us, but a proxy that runs as root could be passing
// on somebody else's connection. Linux lists the owner of every socket in /proc/net; elsewhere there
// is no telling.
func sameUser(client, server netip.AddrPort) bool {
	if runtime.GOOS != "linux" {
		return true
	}
	found := false
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, err := os.ReadFile(f)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false
		}
		found = true
		if uid, ok := socketOwner(string(b), client, server); ok {
			return uid == os.Getuid()
		}
	}
	return !found
}

// socketOwner finds the socket that goes from one address to another in a /proc/net/tcp table.
// A socket its program has already closed is listed with inode 0 and the wrong owner: it is ignored.
func socketOwner(table string, from, to netip.AddrPort) (uid int, ok bool) {
	for _, line := range strings.Split(table, "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || f[9] == "0" || !isAddr(f[1], from) || !isAddr(f[2], to) {
			continue
		}
		uid, err := strconv.Atoi(f[7])
		return uid, err == nil
	}
	return 0, false
}

// isAddr compares an address with its form in /proc/net: words of 32 bits, printed in hexadecimal
// as the machine stores them. An IPv4 address may also be there as ::ffff:a.b.c.d.
func isAddr(hex string, a netip.AddrPort) bool {
	v6 := a.Addr().As16()
	var words string
	for i := 0; i < 16; i += 4 {
		words += fmt.Sprintf("%08X", binary.NativeEndian.Uint32(v6[i:]))
	}
	port := fmt.Sprintf(":%04X", a.Port())
	return hex == words+port || a.Addr().Unmap().Is4() && hex == words[24:]+port
}

// ---- Tailscale ----

// tailscaleRange is where every Tailscale IPv4 address is.
var tailscaleRange = netip.MustParsePrefix("100.64.0.0/10")

const (
	tailscaledSock = "/var/run/tailscale/tailscaled.sock"
	tailscaleFresh = 30 * time.Second // how long a list of devices is good for
	tailscaleRetry = 3 * time.Second  // how soon to ask again about a device that is not in it
)

// tailnet knows which Tailscale devices belong to the owner of this computer. It asks tailscaled,
// which knows for certain who is behind an address.
type tailnet struct {
	sock string

	mu    sync.Mutex
	at    time.Time
	own   map[netip.Addr]bool
	names map[string]bool // names of this computer, for the Host check
	down  bool
}

type tailscaleNode struct {
	UserID       int64
	DNSName      string
	Tags         []string
	TailscaleIPs []netip.Addr
}

// owns reports whether an address belongs to a device of the owner. When tailscaled does not
// answer, no address does.
func (t *tailnet) owns(ctx context.Context, ip netip.Addr) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if age := time.Since(t.at); age > tailscaleFresh || age > tailscaleRetry && !t.own[ip] {
		t.refresh(ctx)
	}
	return t.own[ip]
}

// isName reports whether this is one of the names of this computer in the tailnet.
func (t *tailnet) isName(ctx context.Context, name string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if age := time.Since(t.at); age > tailscaleFresh || age > tailscaleRetry && !t.names[name] {
		t.refresh(ctx)
	}
	return t.names[name]
}

func (t *tailnet) refresh(ctx context.Context) {
	own, names, err := t.ask(ctx)
	if ctx.Err() != nil {
		return // the client left: says nothing about tailscaled
	}
	t.at, t.own, t.names = time.Now(), own, names
	if err != nil && !t.down {
		log.Printf("Tailscale does not say whose devices are connecting, so they are refused: %v", err)
	}
	t.down = err != nil
}

func (t *tailnet) ask(ctx context.Context) (own map[netip.Addr]bool, names map[string]bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cl := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", t.sock)
		},
	}}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://local-tailscaled.sock/localapi/v0/status", nil)
	if err != nil {
		return nil, nil, err
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("tailscaled: HTTP %d", resp.StatusCode)
	}
	var st struct {
		Self           *tailscaleNode
		Peer           map[string]*tailscaleNode
		CurrentTailnet *struct{ MagicDNSEnabled bool }
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&st); err != nil {
		return nil, nil, err
	}
	if st.Self == nil || st.Self.UserID == 0 {
		return nil, nil, errors.New("not logged in")
	}
	own, names = map[netip.Addr]bool{}, map[string]bool{}
	for _, ip := range st.Self.TailscaleIPs {
		own[ip] = true
	}
	for _, p := range st.Peer {
		// a tagged device belongs to nobody: all of them share one user, even if this is one too
		if p == nil || p.UserID != st.Self.UserID || len(p.Tags) > 0 || len(st.Self.Tags) > 0 {
			continue
		}
		for _, ip := range p.TailscaleIPs {
			own[ip] = true
		}
	}
	if name := strings.ToLower(strings.TrimSuffix(st.Self.DNSName, ".")); name != "" && st.CurrentTailnet != nil && st.CurrentTailnet.MagicDNSEnabled {
		short, _, _ := strings.Cut(name, ".")
		names[name], names[short] = true, true
	}
	return own, names, nil
}

// tailscaleIP returns the IPv4 address of this computer in its tailnet, if it is connected.
func tailscaleIP() string {
	ifc, err := net.InterfaceByName("tailscale0")
	if err != nil {
		return ""
	}
	addrs, _ := ifc.Addrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
			return ipn.IP.String()
		}
	}
	return ""
}
