package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"academy/internal/docker"
)

var sessionRe = regexp.MustCompile(`^[a-z0-9]{1,16}$`)

// boxFiles are pushed into the attacker box at every terminal connection, so changes to
// them apply without rebuilding the 3 GB image.
var boxFiles = map[string]string{
	"tmux.conf": "/etc/tmux.conf",
	"motd":      "/etc/motd",
	"bashrc":    "/etc/academy.bashrc",
}

// syncBoxFiles copies the files above from content/images/attacker into the attacker box
// and reloads the tmux configuration in a running tmux server.
func (s *Server) syncBoxFiles(ctx context.Context) {
	var script strings.Builder
	var env []string
	i := 0
	for src, dst := range boxFiles {
		b, err := os.ReadFile(filepath.Join(s.cfg.ContentDir, "images", "attacker", src))
		if err != nil {
			continue
		}
		fmt.Fprintf(&script, `printf %%s "$C%d" | base64 -d > "$D%d.new" && mv "$D%d.new" "$D%d" && `, i, i, i, i)
		env = append(env, fmt.Sprintf("C%d=%s", i, base64.StdEncoding.EncodeToString(b)), fmt.Sprintf("D%d=%s", i, dst))
		i++
	}
	script.WriteString(`{ tmux source-file /etc/tmux.conf 2>/dev/null || true; }`)
	if out, code, err := s.dk.Run(ctx, s.labs.AttackerBox(), []string{"sh", "-c", script.String()}, env); err != nil || code != 0 {
		log.Printf("attacker box files sync: %v %d %s", err, code, strings.TrimSpace(out))
	}
}

// handleTerminal bridges a WebSocket to a tmux session inside the attacker container.
//
// tmux keeps the shell alive across disconnects (e.g. switching apps on the phone). The
// bridge attaches in tmux control mode (tmux -C): tmux then forwards every byte the shell
// prints (%output lines) instead of re-drawing its own screen, so the browser terminal gets
// the complete output and a real scrollback. Keystrokes go back as `send-keys -H`.
// On connect the session's history and screen are replayed, so scrolling back also works
// after a reconnect.
//
// Protocol: binary frames = raw terminal bytes; text frames = JSON control {"type":"resize","cols":N,"rows":N}.
func (s *Server) handleTerminal(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	session := q.Get("session")
	if !sessionRe.MatchString(session) {
		session = "main"
	}
	cols, _ := strconv.Atoi(q.Get("cols"))
	rows, _ := strconv.Atoi(q.Get("rows"))
	if cols <= 0 || cols > 500 {
		cols = 100
	}
	if rows <= 0 || rows > 200 {
		rows = 30
	}

	// Only real browser WebSocket handshakes from our own origin may proceed: a plain
	// cross-site GET (e.g. <img src>) carries no Origin and must not start containers.
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || r.Header.Get("Origin") == "" {
		http.Error(w, "websocket handshake required", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	if err := s.labs.EnsureAttacker(ctx); err != nil {
		http.Error(w, "attacker container: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	s.syncBoxFiles(ctx)
	env := []string{"LANG=C.UTF-8", "COLORTERM=truecolor", "S=" + session, "C=" + strconv.Itoa(cols), "R=" + strconv.Itoa(rows)}
	if out, code, err := s.dk.Run(ctx, s.labs.AttackerBox(), []string{"sh", "-c",
		`cd /root && { tmux has-session -t "=$S" 2>/dev/null || tmux new-session -d -s "$S" -x "$C" -y "$R"; }`}, env); err != nil || code != 0 {
		http.Error(w, fmt.Sprintf("tmux session: %v %s", err, strings.TrimSpace(out)), http.StatusServiceUnavailable)
		return
	}

	ws, err := websocket.Accept(w, r, nil) // Origin already checked by guard
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)

	execID, err := s.dk.ExecCreate(ctx, s.labs.AttackerBox(), docker.ExecSpec{
		Cmd:  []string{"tmux", "-C", "attach-session", "-t", "=" + session},
		Env:  env,
		User: "root", WorkDir: "/root", Tty: false, Stdin: true,
	})
	if err != nil {
		ws.Close(websocket.StatusInternalError, "exec: "+err.Error())
		return
	}
	conn, err := s.dk.ExecAttach(ctx, execID, false)
	if err != nil {
		ws.Close(websocket.StatusInternalError, "attach: "+err.Error())
		return
	}
	defer conn.Close()
	defer conn.CloseWrite() // EOF on stdin detaches the control client; the shell lives on

	var wmu sync.Mutex
	command := func(line string) error {
		wmu.Lock()
		defer wmu.Unlock()
		_, err := io.WriteString(conn, line+"\n")
		return err
	}
	// size the window to the browser, then ask where the cursor is and for history + screen
	_ = command(fmt.Sprintf("resize-window -x %d -y %d", cols, rows))
	_ = command(`display-message -p "@@academy #{cursor_x} #{cursor_y} #{alternate_on}"`)
	_ = command("capture-pane -p -e -J -S -3000")

	s.labs.TerminalOpened()
	defer s.labs.TerminalClosed()
	touch := func() {
		s.labs.Touch(s.labs.RunningLab())
	}
	touch()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// tmux -> browser
	c0, r0 := cols, rows
	out := docker.DemuxReader(conn)
	defer out.Close()
	go func() {
		defer cancel()
		show := func(b []byte) error { return ws.Write(ctx, websocket.MessageBinary, b) }
		ended := readControl(out, show, func(alt bool) {
			if alt { // a full-screen program (vim, less…) redraws on SIGWINCH
				_ = command(fmt.Sprintf("resize-window -x %d -y %d", c0, max(r0-1, 2)))
				_ = command(fmt.Sprintf("resize-window -x %d -y %d", c0, r0))
			}
		})
		if ended {
			ws.Close(websocket.StatusNormalClosure, "session ended")
		}
	}()

	// browser -> tmux
	lastTouch := time.Now()
	for {
		typ, data, err := ws.Read(ctx)
		if err != nil {
			return
		}
		if time.Since(lastTouch) > 30*time.Second {
			touch()
			lastTouch = time.Now()
		}
		if typ == websocket.MessageText {
			var c struct {
				Type string `json:"type"`
				Cols int    `json:"cols"`
				Rows int    `json:"rows"`
			}
			if json.Unmarshal(data, &c) == nil && c.Type == "resize" && c.Cols > 0 && c.Rows > 0 && c.Cols <= 500 && c.Rows <= 200 {
				if command(fmt.Sprintf("resize-window -x %d -y %d", c.Cols, c.Rows)) != nil {
					return
				}
			}
			continue
		}
		for _, line := range sendKeys(data) {
			if command(line) != nil {
				return
			}
		}
	}
}

// sendKeys turns raw terminal input into `send-keys -H` commands (hex bytes are written
// to the shell literally, so escape sequences, UTF-8 and pastes pass through unchanged).
func sendKeys(data []byte) []string {
	const chunk = 256
	var out []string
	for len(data) > 0 {
		n := min(chunk, len(data))
		var b strings.Builder
		b.WriteString("send-keys -H")
		for _, c := range data[:n] {
			fmt.Fprintf(&b, " %02x", c)
		}
		out = append(out, b.String())
		data = data[n:]
	}
	return out
}

// readControl parses the tmux control-mode stream. Output that arrives before the reply to
// our capture-pane command is already contained in the capture, so it is dropped; after the
// capture is sent, every %output line goes to the browser. It returns true when the tmux
// session ended (the shell exited) and false when the stream broke or the browser left.
//
// A reply is what stands between "%begin <time> <number> <flags>" and "%end" (or "%error") with
// the same three values: the capture holds whatever is on the screen, "%end" at the start of a
// line included.
func readControl(rd io.Reader, show func([]byte) error, onReady func(alt bool)) bool {
	br := bufio.NewReaderSize(rd, 64<<10)
	var line, id []byte
	var block [][]byte
	size := 0 // of the block
	inBlock, ready, wantCapture := false, false, false
	var cx, cy, alt int
	for {
		var err error
		if line, err = readLine(br, line); err != nil {
			return false
		}
		switch {
		case inBlock:
			isEnd, isErr := bytes.Equal(line, append([]byte("%end "), id...)), bytes.Equal(line, append([]byte("%error "), id...))
			if !isEnd && !isErr {
				block = append(block, append([]byte(nil), line...))
				for size += lineCost + len(line); size > maxHistory; block = block[1:] {
					size -= lineCost + len(block[0])
				}
				continue
			}
			inBlock = false
			if ready {
				continue
			}
			if isErr { // never leave the terminal mute because a setup command failed
				ready = true
				continue
			}
			if len(block) == 1 && bytes.HasPrefix(block[0], []byte("@@academy ")) {
				f := strings.Fields(string(block[0]))
				if len(f) == 4 {
					cx, _ = strconv.Atoi(f[1])
					cy, _ = strconv.Atoi(f[2])
					alt, _ = strconv.Atoi(f[3])
				}
				wantCapture = true
				continue
			}
			if wantCapture {
				var b bytes.Buffer
				b.WriteString("\x1b[0m")
				b.Write(bytes.Join(block, []byte("\r\n")))
				fmt.Fprintf(&b, "\x1b[0m\x1b[%d;%dH", cy+1, cx+1)
				if show(b.Bytes()) != nil {
					return false
				}
				ready, wantCapture = true, false
				onReady(alt == 1)
			}
		case bytes.HasPrefix(line, []byte("%begin ")):
			inBlock, block, size, id = true, nil, 0, append(id[:0], line[len("%begin "):]...)
		case bytes.HasPrefix(line, []byte("%output ")):
			if !ready {
				continue
			}
			rest := line[len("%output "):]
			if i := bytes.IndexByte(rest, ' '); i >= 0 {
				if show(unescapeOutput(rest[i+1:])) != nil {
					return false
				}
			}
		case bytes.Equal(line, []byte("%exit")) || bytes.HasPrefix(line, []byte("%exit ")):
			return true
		}
	}
}

// Limits on what the programs in the labs can make us hold in memory.
const (
	maxLine    = 1 << 20 // a longer line is cut
	maxHistory = 4 << 20 // of a longer history the oldest lines are dropped
	lineCost   = 24      // what an empty line takes
)

// readLine reads the next line, without its newline, into buf.
func readLine(br *bufio.Reader, buf []byte) ([]byte, error) {
	buf = buf[:0]
	for {
		part, err := br.ReadSlice('\n')
		if err == nil {
			part = part[:len(part)-1]
		}
		buf = append(buf, part[:min(len(part), maxLine-len(buf))]...)
		if err != bufio.ErrBufferFull {
			return buf, err
		}
	}
}

// unescapeOutput decodes tmux control-mode output: bytes below 32 and the backslash are
// sent as \ooo octal escapes, everything else is raw.
func unescapeOutput(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] == '\\' && i+3 < len(b) && isOct(b[i+1]) && isOct(b[i+2]) && isOct(b[i+3]) {
			out = append(out, (b[i+1]-'0')<<6|(b[i+2]-'0')<<3|(b[i+3]-'0'))
			i += 3
			continue
		}
		out = append(out, b[i])
	}
	return out
}

func isOct(c byte) bool { return c >= '0' && c <= '7' }
