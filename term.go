package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	tiocgptn   = 0x80045430
	tiocsptlck = 0x40045431
	tiocswinsz = 0x5414
	scrollMax  = 256 << 10
	maxTerms   = 8
)

type winsize struct{ Rows, Cols, X, Y uint16 }

func openPTY() (master, slave *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	var n uint32
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), tiocgptn, uintptr(unsafe.Pointer(&n))); e != 0 {
		master.Close()
		return nil, nil, e
	}
	var unlock int32
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), tiocsptlck, uintptr(unsafe.Pointer(&unlock))); e != 0 {
		master.Close()
		return nil, nil, e
	}
	slave, err = os.OpenFile("/dev/pts/"+strconv.Itoa(int(n)), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		return nil, nil, err
	}
	return master, slave, nil
}

func setWinsize(f *os.File, cols, rows int) {
	if cols < 2 || rows < 2 || cols > 1000 || rows > 1000 {
		return
	}
	ws := winsize{Rows: uint16(rows), Cols: uint16(cols)}
	syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), tiocswinsz, uintptr(unsafe.Pointer(&ws)))
}

type termSession struct {
	id       string
	created  time.Time
	ptmx     *os.File
	cmd      *exec.Cmd
	mu       sync.Mutex
	buf      []byte
	base     int64 // stream offset of buf[0]
	notify   chan struct{}
	done     bool
	attached int
	last     time.Time
}

var (
	termMu sync.Mutex
	terms  = map[string]*termSession{}
)

var errTooMany = errors.New("too_many")

func shellEnv(shell string) []string {
	skip := map[string]bool{"TERM": true, "HOME": true, "USER": true, "LOGNAME": true, "SHELL": true, "INVOCATION_ID": true, "JOURNAL_STREAM": true, "NOTIFY_SOCKET": true}
	var env []string
	for _, e := range os.Environ() {
		if k, _, ok := strings.Cut(e, "="); ok && !skip[k] {
			env = append(env, e)
		}
	}
	home, name := "/root", "root"
	if u, err := user.Current(); err == nil {
		home, name = u.HomeDir, u.Username
	}
	env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor", "HOME="+home, "USER="+name, "LOGNAME="+name, "SHELL="+shell)
	if os.Getenv("LANG") == "" {
		env = append(env, "LANG=C.UTF-8")
	}
	return env
}

func newTerm(cols, rows int) (*termSession, error) {
	termMu.Lock()
	if len(terms) >= maxTerms {
		termMu.Unlock()
		return nil, errTooMany
	}
	termMu.Unlock()
	master, slave, err := openPTY()
	if err != nil {
		return nil, err
	}
	setWinsize(master, cols, rows)
	shell, args := "/bin/bash", []string{"-l"}
	if _, err := os.Stat(shell); err != nil {
		shell, args = "/bin/sh", nil
	}
	cmd := exec.Command(shell, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	cmd.Env = shellEnv(shell)
	for _, e := range cmd.Env {
		if strings.HasPrefix(e, "HOME=") {
			cmd.Dir = strings.TrimPrefix(e, "HOME=")
		}
	}
	if err := cmd.Start(); err != nil {
		master.Close()
		slave.Close()
		return nil, err
	}
	slave.Close()
	s := &termSession{id: randHex(16), created: time.Now(), ptmx: master, cmd: cmd, notify: make(chan struct{}), last: time.Now()}
	termMu.Lock()
	full := len(terms) >= maxTerms // re-check: requests may have raced past the first test
	if !full {
		terms[s.id] = s
	}
	termMu.Unlock()
	if full {
		go cmd.Wait()
		s.kill()
		return nil, errTooMany
	}
	go s.readLoop()
	go func() {
		cmd.Wait()
		time.Sleep(600 * time.Millisecond)
		master.Close() // unblocks readLoop even if a background job still holds the tty
	}()
	return s, nil
}

func (s *termSession) readLoop() {
	b := make([]byte, 32<<10)
	for {
		n, err := s.ptmx.Read(b)
		if n > 0 {
			s.mu.Lock()
			s.buf = append(s.buf, b[:n]...)
			if len(s.buf) > scrollMax*2 {
				drop := len(s.buf) - scrollMax
				s.buf = append([]byte(nil), s.buf[drop:]...)
				s.base += int64(drop)
			}
			close(s.notify)
			s.notify = make(chan struct{})
			s.mu.Unlock()
		}
		if err != nil {
			break
		}
	}
	s.mu.Lock()
	s.done = true
	close(s.notify)
	s.notify = make(chan struct{})
	s.mu.Unlock()
}

// snapshot returns data from stream offset pos, the new offset, whether the session ended and a channel that closes on new data.
func (s *termSession) snapshot(pos int64) ([]byte, int64, bool, <-chan struct{}, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if pos < s.base {
		pos = s.base
	}
	end := s.base + int64(len(s.buf))
	if pos > end {
		pos = end
	}
	data := append([]byte(nil), s.buf[pos-s.base:]...)
	return data, end, s.done, s.notify, pos
}

func (s *termSession) write(p []byte) {
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()
	s.ptmx.Write(p)
}

func (s *termSession) kill() {
	if s.cmd.Process != nil {
		syscall.Kill(-s.cmd.Process.Pid, syscall.SIGHUP)
		pid := s.cmd.Process.Pid
		time.AfterFunc(2*time.Second, func() { syscall.Kill(-pid, syscall.SIGKILL) })
	}
	s.ptmx.Close()
}

func getTerm(id string) *termSession {
	termMu.Lock()
	defer termMu.Unlock()
	return terms[id]
}

func init() {
	go func() {
		for range time.Tick(time.Minute) {
			termMu.Lock()
			for id, s := range terms {
				s.mu.Lock()
				idle := s.attached == 0 && time.Since(s.last) > 3*time.Hour
				gone := s.done && s.attached == 0 && time.Since(s.last) > 10*time.Minute
				s.mu.Unlock()
				if idle || gone {
					delete(terms, id)
					go s.kill()
				}
			}
			termMu.Unlock()
		}
	}()
}

func killAllTerms() {
	termMu.Lock()
	defer termMu.Unlock()
	for id, s := range terms {
		delete(terms, id)
		go s.kill()
	}
}

// ---------------------------------------------------------------- HTTP API

func (a *App) termAllowed(w http.ResponseWriter) bool {
	a.mu.RLock()
	off := a.cfg.NoTerminal
	a.mu.RUnlock()
	if off {
		writeErr(w, 403, "disabled")
		return false
	}
	return true
}

func (a *App) termAPI(w http.ResponseWriter, r *http.Request, name string) {
	if !a.termAllowed(w) {
		return
	}
	switch name {
	case "new":
		var in struct{ Cols, Rows int }
		if !decodeBody(w, r, &in) {
			return
		}
		s, err := newTerm(in.Cols, in.Rows)
		if errors.Is(err, errTooMany) {
			writeErr(w, 429, "too_many")
			return
		} else if err != nil {
			writeErr(w, 500, "error", err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"id": s.id})
	case "list":
		termMu.Lock()
		out := []map[string]any{}
		for _, s := range terms {
			s.mu.Lock()
			out = append(out, map[string]any{"id": s.id, "created": s.created.Unix(), "done": s.done})
			s.mu.Unlock()
		}
		termMu.Unlock()
		sortByCreated(out)
		writeJSON(w, 200, map[string]any{"sessions": out})
	case "close":
		var in struct{ ID string }
		if !decodeBody(w, r, &in) {
			return
		}
		termMu.Lock()
		s := terms[in.ID]
		delete(terms, in.ID)
		termMu.Unlock()
		if s != nil {
			s.kill()
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	case "input":
		s := getTerm(r.URL.Query().Get("id"))
		if s == nil {
			writeErr(w, 404, "not_found")
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeErr(w, 400, "bad_request")
			return
		}
		s.write(b)
		writeJSON(w, 200, map[string]any{"ok": true})
	case "resize":
		var in struct {
			ID         string
			Cols, Rows int
		}
		if !decodeBody(w, r, &in) {
			return
		}
		if s := getTerm(in.ID); s != nil {
			setWinsize(s.ptmx, in.Cols, in.Rows)
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	case "read": // long-poll fallback for proxies that block WebSockets
		s := getTerm(r.URL.Query().Get("id"))
		if s == nil {
			writeErr(w, 404, "not_found")
			return
		}
		pos, _ := strconv.ParseInt(r.URL.Query().Get("pos"), 10, 64)
		wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
		if wait < 0 || wait > 25 {
			wait = 20
		}
		s.mu.Lock()
		s.last = time.Now()
		s.mu.Unlock()
		data, end, done, ch, _ := s.snapshot(pos)
		if len(data) == 0 && !done && wait > 0 {
			select {
			case <-ch:
			case <-time.After(time.Duration(wait) * time.Second):
			case <-r.Context().Done():
				return
			}
			if !a.authed(r) { // signed out while waiting
				writeErr(w, 401, "unauthorized")
				return
			}
			data, end, done, _, _ = s.snapshot(pos)
		}
		h := w.Header()
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Term-Pos", strconv.FormatInt(end, 10))
		if done {
			h.Set("X-Term-Done", "1")
		}
		w.Write(data)
	case "ws":
		a.termWS(w, r)
	default:
		writeErr(w, 404, "not_found")
	}
}

func sortByCreated(l []map[string]any) {
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && l[j]["created"].(int64) < l[j-1]["created"].(int64); j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
}

func (a *App) termWS(w http.ResponseWriter, r *http.Request) {
	s := getTerm(r.URL.Query().Get("id"))
	if s == nil {
		writeErr(w, 404, "not_found")
		return
	}
	// Access needs the session cookie plus the unguessable 128-bit terminal id.
	c, err := wsUpgrade(w, r)
	if err != nil {
		return
	}
	defer c.close()
	// an open socket must not survive logout or session expiry
	closed := make(chan struct{})
	defer close(closed)
	go func() {
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-closed:
				return
			case <-tick.C:
				if !a.authed(r) {
					c.c.Close()
					return
				}
			}
		}
	}()
	s.mu.Lock()
	s.attached++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.attached--
		s.last = time.Now()
		s.mu.Unlock()
	}()

	pos, hasPos := int64(0), false
	if v := r.URL.Query().Get("pos"); v != "" {
		pos, _ = strconv.ParseInt(v, 10, 64)
		hasPos = true
	}
	_, _, _, _, start := s.snapshot(pos)
	if !hasPos {
		_, _, _, _, start = s.snapshot(0)
	}
	hello, _ := json.Marshal(map[string]any{"type": "hello", "pos": start})
	if c.write(0x1, hello) != nil {
		return
	}
	stop := make(chan struct{})
	go func() { // output: pty -> browser
		defer close(stop)
		cur := start
		for {
			data, end, done, ch, _ := s.snapshot(cur)
			for len(data) > 0 {
				n := len(data)
				if n > 32<<10 {
					n = 32 << 10
				}
				if c.write(0x2, data[:n]) != nil {
					return
				}
				data = data[n:]
			}
			cur = end
			if done {
				c.write(0x1, []byte(`{"type":"exit"}`))
				return
			}
			select {
			case <-ch:
			case <-time.After(25 * time.Second):
				if c.write(0x9, nil) != nil {
					return
				}
			}
		}
	}()
	go func() { <-stop; c.c.Close() }()
	for { // input: browser -> pty
		op, p, err := c.readMessage()
		if err != nil || !a.authed(r) {
			return
		}
		if op == 0x2 {
			s.write(p)
		} else if op == 0x1 {
			var m struct {
				Type       string
				Cols, Rows int
			}
			if json.Unmarshal(p, &m) == nil && m.Type == "resize" {
				setWinsize(s.ptmx, m.Cols, m.Rows)
			}
		}
	}
}
