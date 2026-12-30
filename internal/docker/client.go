// Package docker is a minimal Docker Engine API client over the unix socket.
// It avoids the official SDK to keep the binary and memory footprint small.
package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	sock string
	http *http.Client
}

func New(sock string) *Client {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
		MaxIdleConns: 4,
	}
	return &Client{sock: sock, http: &http.Client{Transport: tr}}
}

// Host is the address of this daemon for the docker command (DOCKER_HOST).
func (c *Client) Host() string { return "unix://" + c.sock }

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("docker %d: %s", e.Status, e.Message) }

func IsNotFound(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == 404
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var m struct{ Message string }
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = json.Unmarshal(raw, &m)
		if m.Message == "" {
			m.Message = strings.TrimSpace(string(raw))
		}
		return &APIError{Status: resp.StatusCode, Message: m.Message}
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func (c *Client) Ping(ctx context.Context) error { return c.do(ctx, "GET", "/_ping", nil, nil) }

// DataDir is the folder where the daemon keeps images and containers.
func (c *Client) DataDir(ctx context.Context) (string, error) {
	var out struct{ DockerRootDir string }
	err := c.do(ctx, "GET", "/info", nil, &out)
	return out.DockerRootDir, err
}

func (c *Client) ImageExists(ctx context.Context, ref string) (bool, error) {
	err := c.do(ctx, "GET", "/images/"+url.PathEscape(ref)+"/json", nil, nil)
	if IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

type ImageInfo struct {
	Id     string
	Config struct{ Labels map[string]string }
}

func (c *Client) ImageInspect(ctx context.Context, ref string) (*ImageInfo, error) {
	var out ImageInfo
	if err := c.do(ctx, "GET", "/images/"+url.PathEscape(ref)+"/json", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ImageRemove deletes an image; Docker refuses while a container still uses it.
func (c *Client) ImageRemove(ctx context.Context, id string) error {
	err := c.do(ctx, "DELETE", "/images/"+url.PathEscape(id), nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// ---- networks ----

type NetworkSpec struct {
	Name     string
	Subnet   string
	Internal bool
	Labels   map[string]string
}

// hostless keeps the host itself off an internal network. Docker's "internal" only stops traffic
// from being routed out: the host still gets an address on the bridge, and a container could use
// it to reach whatever listens on every interface (sshd, a web server…). Containers go on talking
// to each other at layer 2.
//
// The first option removes the IPv4 address. The second one is about IPv6: Linux gives every
// interface a link-local fe80:: address by itself, and root in a container can bring up an
// interface that talks to it. Linux switches IPv6 off on an interface whose MTU is below 1280, the
// IPv6 minimum. Docker's own gateway_mode_ipv4=isolated leaves the fe80:: address in place.
var hostless = map[string]string{
	"com.docker.network.bridge.inhibit_ipv4": "true",
	"com.docker.network.driver.mtu":          "1279",
}

// NetworkCreate makes a network. One with the same name but weaker isolation, left by an older
// version, is replaced: the containers that were on it must then be connected again.
func (c *Client) NetworkCreate(ctx context.Context, n NetworkSpec) error {
	// CheckDuplicate: before version 25 Docker looks for a network with the same name only when asked,
	// and otherwise fails because the addresses are taken. Newer ones always look, and ignore it.
	body := map[string]any{"Name": n.Name, "CheckDuplicate": true, "Driver": "bridge", "Internal": n.Internal, "Labels": n.Labels}
	if n.Subnet != "" {
		body["IPAM"] = map[string]any{"Config": []map[string]string{{"Subnet": n.Subnet}}}
	}
	if n.Internal {
		body["Options"] = hostless
	}
	err := c.do(ctx, "POST", "/networks/create", body, nil)
	var e *APIError
	if !errors.As(err, &e) || e.Status != 409 {
		return err
	}
	old, err := c.NetworkInspect(ctx, n.Name)
	if err != nil {
		return err
	}
	if !n.Internal || old.hostless() {
		return nil
	}
	cs, err := c.containers(ctx, map[string][]string{"network": {n.Name}})
	if err != nil {
		return err
	}
	for _, m := range cs {
		if err := c.NetworkDisconnect(ctx, n.Name, m.Id); err != nil {
			return err
		}
	}
	if err := c.NetworkRemove(ctx, n.Name); err != nil {
		return err
	}
	return c.do(ctx, "POST", "/networks/create", body, nil)
}

type NetworkInfo struct {
	Id       string
	Internal bool
	Options  map[string]string
}

func (n *NetworkInfo) hostless() bool {
	for k, v := range hostless {
		if n.Options[k] != v {
			return false
		}
	}
	return n.Internal
}

func (c *Client) NetworkInspect(ctx context.Context, name string) (*NetworkInfo, error) {
	var out NetworkInfo
	if err := c.do(ctx, "GET", "/networks/"+url.PathEscape(name), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// HostAddrs lists the addresses the host has on a network, which should be none. It finds nothing
// when Docker runs in a virtual machine: the bridge is in there, away from the host.
func (c *Client) HostAddrs(ctx context.Context, name string) ([]net.Addr, error) {
	n, err := c.NetworkInspect(ctx, name)
	if err != nil {
		return nil, err
	}
	if len(n.Id) < 12 {
		return nil, fmt.Errorf("network %s: unexpected id %q", name, n.Id)
	}
	br, err := net.InterfaceByName("br-" + n.Id[:12])
	if err != nil {
		return nil, nil
	}
	return br.Addrs()
}

func (c *Client) NetworkRemove(ctx context.Context, name string) error {
	err := c.do(ctx, "DELETE", "/networks/"+url.PathEscape(name), nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

func (c *Client) NetworkConnect(ctx context.Context, network, container, ip string) error {
	ep := map[string]any{}
	if ip != "" {
		ep["IPAMConfig"] = map[string]string{"IPv4Address": ip}
	}
	err := c.do(ctx, "POST", "/networks/"+url.PathEscape(network)+"/connect",
		map[string]any{"Container": container, "EndpointConfig": ep}, nil)
	var e *APIError
	if errors.As(err, &e) && strings.Contains(e.Message, "already exists in network") {
		return nil // already connected
	}
	return err
}

func (c *Client) NetworkDisconnect(ctx context.Context, network, container string) error {
	err := c.do(ctx, "POST", "/networks/"+url.PathEscape(network)+"/disconnect",
		map[string]any{"Container": container, "Force": true}, nil)
	var e *APIError
	if IsNotFound(err) || (errors.As(err, &e) && strings.Contains(e.Message, "not connected")) {
		return nil
	}
	return err
}

type NetworkSummary struct {
	Name   string
	Labels map[string]string
}

func (c *Client) NetworksByLabel(ctx context.Context, label string) ([]NetworkSummary, error) {
	f, _ := json.Marshal(map[string][]string{"label": {label}})
	var out []NetworkSummary
	err := c.do(ctx, "GET", "/networks?filters="+url.QueryEscape(string(f)), nil, &out)
	return out, err
}

// ---- containers ----

type ContainerSpec struct {
	Name       string
	Image      string
	Hostname   string
	Env        []string
	Cmd        []string
	Labels     map[string]string
	MemoryMB   int
	CPUs       float64
	Pids       int    // most processes and threads at once
	Network    string // primary network
	IP         string // fixed IP on primary network
	Binds      []string
	Init       bool
	ExtraHosts []string
	DNS        []string
}

func (c *Client) ContainerCreate(ctx context.Context, s ContainerSpec) (string, error) {
	host := map[string]any{
		"NetworkMode":   s.Network,
		"Binds":         s.Binds,
		"Init":          s.Init,
		"ExtraHosts":    s.ExtraHosts,
		"Dns":           s.DNS,
		"CapDrop":       []string{"MKNOD"}, // a device node made in a container can be opened from the host
		"RestartPolicy": map[string]string{"Name": "no"},
		"LogConfig":     map[string]any{"Type": "json-file", "Config": map[string]string{"max-size": "2m", "max-file": "2"}},
	}
	if s.MemoryMB > 0 {
		host["Memory"] = int64(s.MemoryMB) << 20
		host["MemorySwap"] = int64(s.MemoryMB*2) << 20
	}
	if s.CPUs > 0 {
		host["NanoCpus"] = int64(s.CPUs * 1e9)
	}
	if s.Pids > 0 {
		host["PidsLimit"] = s.Pids
	}
	body := map[string]any{
		"Image": s.Image, "Hostname": s.Hostname, "Env": s.Env, "Labels": s.Labels, "HostConfig": host,
	}
	if len(s.Cmd) > 0 {
		body["Cmd"] = s.Cmd
	}
	if s.Network != "" {
		ep := map[string]any{}
		if s.IP != "" {
			ep["IPAMConfig"] = map[string]string{"IPv4Address": s.IP}
		}
		body["NetworkingConfig"] = map[string]any{"EndpointsConfig": map[string]any{s.Network: ep}}
	}
	var out struct{ Id string }
	err := c.do(ctx, "POST", "/containers/create?name="+url.QueryEscape(s.Name), body, &out)
	return out.Id, err
}

// ContainerSetPids sets the process limit of an existing container.
func (c *Client) ContainerSetPids(ctx context.Context, id string, pids int) error {
	return c.do(ctx, "POST", "/containers/"+url.PathEscape(id)+"/update", map[string]any{"PidsLimit": pids}, nil)
}

func (c *Client) ContainerStart(ctx context.Context, id string) error {
	err := c.do(ctx, "POST", "/containers/"+url.PathEscape(id)+"/start", nil, nil)
	var e *APIError
	if errors.As(err, &e) && e.Status == 304 {
		return nil
	}
	return err
}

func (c *Client) ContainerStop(ctx context.Context, id string, timeout int) error {
	err := c.do(ctx, "POST", fmt.Sprintf("/containers/%s/stop?t=%d", url.PathEscape(id), timeout), nil, nil)
	var e *APIError
	if IsNotFound(err) || (errors.As(err, &e) && e.Status == 304) {
		return nil
	}
	return err
}

func (c *Client) ContainerRemove(ctx context.Context, id string) error {
	err := c.do(ctx, "DELETE", "/containers/"+url.PathEscape(id)+"?force=true&v=true", nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

type ContainerInfo struct {
	Id    string
	Name  string
	Image string // ID of the image it was created from
	State struct {
		Status  string
		Running bool
	}
	Config          struct{ Labels map[string]string } // those of the image too
	HostConfig      struct{ CapAdd, CapDrop []string }
	NetworkSettings struct {
		Networks map[string]struct{ IPAddress string }
	}
}

func (c *Client) ContainerInspect(ctx context.Context, id string) (*ContainerInfo, error) {
	var out ContainerInfo
	if err := c.do(ctx, "GET", "/containers/"+url.PathEscape(id)+"/json", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

type ContainerSummary struct {
	Id     string
	Names  []string
	State  string
	Labels map[string]string
}

func (c *Client) ContainersByLabel(ctx context.Context, label string) ([]ContainerSummary, error) {
	return c.containers(ctx, map[string][]string{"label": {label}})
}

// containers lists the containers that match a filter, stopped ones included.
func (c *Client) containers(ctx context.Context, filter map[string][]string) ([]ContainerSummary, error) {
	f, _ := json.Marshal(filter)
	var out []ContainerSummary
	err := c.do(ctx, "GET", "/containers/json?all=1&filters="+url.QueryEscape(string(f)), nil, &out)
	return out, err
}

// ContainerLogs returns the last `tail` lines of combined stdout/stderr.
func (c *Client) ContainerLogs(ctx context.Context, id string, tail int) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET",
		fmt.Sprintf("http://docker/containers/%s/logs?stdout=1&stderr=1&timestamps=1&tail=%d", url.PathEscape(id), tail), nil)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", &APIError{Status: resp.StatusCode, Message: "logs"}
	}
	var buf bytes.Buffer
	demux(resp.Body, &buf)
	return buf.String(), nil
}

// demux strips Docker's 8-byte stream headers (non-TTY containers).
func demux(r io.Reader, w io.Writer) {
	br := bufio.NewReader(r)
	hdr := make([]byte, 8)
	for {
		if _, err := io.ReadFull(br, hdr); err != nil {
			return
		}
		if hdr[0] > 2 || hdr[1] != 0 { // not multiplexed: dump raw
			if _, err := w.Write(hdr); err == nil {
				_, _ = io.Copy(w, br)
			}
			return
		}
		n := int64(hdr[4])<<24 | int64(hdr[5])<<16 | int64(hdr[6])<<8 | int64(hdr[7])
		if _, err := io.CopyN(w, br, n); err != nil {
			return
		}
	}
}

// DemuxReader returns a stream of the stdout+stderr payloads of a non-TTY attach stream.
// Close it when done, or the goroutine that feeds it stays blocked for ever.
func DemuxReader(r io.Reader) io.ReadCloser {
	pr, pw := io.Pipe()
	go func() {
		demux(r, pw)
		pw.Close()
	}()
	return pr
}

// ---- exec ----

type ExecSpec struct {
	Cmd     []string
	Env     []string
	User    string
	WorkDir string
	Tty     bool
	Stdin   bool
	Rows    int
	Cols    int
}

func (c *Client) ExecCreate(ctx context.Context, container string, s ExecSpec) (string, error) {
	body := map[string]any{
		"AttachStdin": s.Stdin, "AttachStdout": true, "AttachStderr": true,
		"Tty": s.Tty, "Cmd": s.Cmd, "Env": s.Env, "User": s.User, "WorkingDir": s.WorkDir,
	}
	if s.Rows > 0 && s.Cols > 0 {
		body["ConsoleSize"] = []int{s.Rows, s.Cols}
	}
	var out struct{ Id string }
	err := c.do(ctx, "POST", "/containers/"+url.PathEscape(container)+"/exec", body, &out)
	return out.Id, err
}

// HijackedConn is a raw bidirectional stream to an exec process.
type HijackedConn struct {
	net.Conn
	Reader *bufio.Reader
}

func (h *HijackedConn) Read(p []byte) (int, error) { return h.Reader.Read(p) }

// CloseWrite half-closes the stream so the process sees EOF on stdin.
func (h *HijackedConn) CloseWrite() error {
	if uc, ok := h.Conn.(*net.UnixConn); ok {
		return uc.CloseWrite()
	}
	return nil
}

func (c *Client) ExecAttach(ctx context.Context, execID string, tty bool) (*HijackedConn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", c.sock)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]bool{"Detach": false, "Tty": tty})
	req := fmt.Sprintf("POST /exec/%s/start HTTP/1.1\r\nHost: docker\r\nContent-Type: application/json\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: %d\r\n\r\n%s",
		execID, len(body), body)
	if _, err := conn.Write([]byte(req)); err != nil {
		conn.Close()
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols && resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		conn.Close()
		return nil, &APIError{Status: resp.StatusCode, Message: string(msg)}
	}
	return &HijackedConn{Conn: conn, Reader: br}, nil
}

func (c *Client) ExecResize(ctx context.Context, execID string, rows, cols int) error {
	return c.do(ctx, "POST", fmt.Sprintf("/exec/%s/resize?h=%d&w=%d", execID, rows, cols), nil, nil)
}

func (c *Client) ExecExitCode(ctx context.Context, execID string) (int, error) {
	var out struct {
		Running  bool
		ExitCode int
	}
	err := c.do(ctx, "GET", "/exec/"+execID+"/json", nil, &out)
	return out.ExitCode, err
}

// maxOutput is the most output Run keeps. What answers is a program inside a container: it may print
// without end, and that would fill the memory of the server.
const maxOutput = 64 << 10

type capped struct {
	buf  bytes.Buffer // not embedded: io.Copy would fill it through its ReadFrom, past the limit
	full bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.buf.Len()+len(p) > maxOutput {
		c.full = true
		return 0, io.ErrShortWrite
	}
	return c.buf.Write(p)
}

// Run executes a command non-interactively and returns combined output and exit code.
func (c *Client) Run(ctx context.Context, container string, cmd []string, env []string) (string, int, error) {
	id, err := c.ExecCreate(ctx, container, ExecSpec{Cmd: cmd, Env: env, User: "root", Tty: false})
	if err != nil {
		return "", -1, err
	}
	conn, err := c.ExecAttach(ctx, id, false)
	if err != nil {
		return "", -1, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	var out capped
	demux(conn, &out)
	conn.Close()
	if ctx.Err() != nil {
		return out.buf.String(), -1, ctx.Err()
	}
	if out.full {
		return out.buf.String(), -1, fmt.Errorf("more than %d KB of output", maxOutput>>10)
	}
	// exit code may lag a moment behind stream close
	code := -1
	for i := 0; i < 20; i++ {
		var info struct {
			Running  bool
			ExitCode int
		}
		if err := c.do(ctx, "GET", "/exec/"+id+"/json", nil, &info); err == nil && !info.Running {
			code = info.ExitCode
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return out.buf.String(), code, nil
}
