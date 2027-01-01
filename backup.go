package main

import (
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	backupRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,120}\.tar\.gz$`)
	bk       struct {
		sync.Mutex
		running bool
		msg     string
	}
)

func init() {
	for _, n := range []string{"backup/create", "backup/restore", "backup/delete", "logs"} {
		postOnly[n] = true
	}
}

func backupDir() string {
	if d := os.Getenv("GORDAN_BACKUP_DIR"); d != "" {
		return d
	}
	return "/var/backups/gordan"
}

// tarRun runs tar in the background. Exit status 1 only means a file changed while being read.
func tarRun(done func(ok bool), args ...string) {
	go func() {
		out, err := runCmd(2*time.Hour, "tar", args...)
		var ee *exec.ExitError
		ok := err == nil || errors.As(err, &ee) && ee.ExitCode() == 1
		done(ok)
		bk.Lock()
		defer bk.Unlock()
		bk.running = false
		if ok {
			bk.msg = "✓ " + out
		} else {
			bk.msg = "✗ " + out + " " + err.Error()
		}
	}()
}

func (a *App) backup(w http.ResponseWriter, r *http.Request, name string) {
	dir := backupDir()
	if name == "backup/list" {
		list := []map[string]any{}
		m, _ := filepath.Glob(filepath.Join(dir, "*.tar.gz"))
		for _, f := range m {
			st, err := os.Stat(f)
			src, _ := os.ReadFile(f + ".src")
			if err == nil {
				list = append(list, map[string]any{"name": filepath.Base(f), "path": f, "size": st.Size(), "time": st.ModTime().Unix(), "src": string(src)})
			}
		}
		bk.Lock()
		defer bk.Unlock()
		writeJSON(w, 200, map[string]any{"list": list, "running": bk.running, "msg": bk.msg})
		return
	}
	var in struct{ Path, Name, Dest string }
	if !decodeBody(w, r, &in) {
		return
	}
	bk.Lock()
	defer bk.Unlock()
	if bk.running {
		writeErr(w, 403, "protected")
		return
	}
	file := filepath.Join(dir, in.Name)
	switch name {
	case "backup/create":
		src := filepath.Clean(in.Path)
		if !filepath.IsAbs(src) || src == "/" || within(dir, src) || within(src, dir) {
			writeErr(w, 400, "bad_request")
			return
		}
		if _, err := os.Lstat(src); err != nil {
			fsErr(w, err)
			return
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			fsErr(w, err)
			return
		}
		base := regexp.MustCompile(`[^A-Za-z0-9_.-]`).ReplaceAllString(filepath.Base(src), "_")
		if len(base) > 60 {
			base = base[:60]
		}
		file = filepath.Join(dir, "b_"+base+"-"+strconv.FormatInt(time.Now().UnixNano(), 36)+".tar.gz")
		// created first so the archive is never readable by others
		if err := os.WriteFile(file+".part", nil, 0o600); err != nil {
			fsErr(w, err)
			return
		}
		bk.running, bk.msg = true, ""
		tarRun(func(ok bool) {
			if ok {
				os.WriteFile(file+".src", []byte(src), 0o600)
				os.Rename(file+".part", file)
			} else {
				os.Remove(file + ".part")
			}
		}, "-czf", file+".part", "-C", filepath.Dir(src), "--", filepath.Base(src))
	case "backup/restore":
		if !backupRe.MatchString(in.Name) {
			writeErr(w, 400, "bad_request")
			return
		}
		dest := strings.TrimSpace(in.Dest)
		if dest == "" { // back to where it came from
			src, err := os.ReadFile(file + ".src")
			if err != nil {
				fsErr(w, err)
				return
			}
			dest = filepath.Dir(string(src))
		}
		if !filepath.IsAbs(dest) {
			writeErr(w, 400, "bad_request")
			return
		}
		if err := os.MkdirAll(dest, 0o755); err != nil {
			fsErr(w, err)
			return
		}
		bk.running, bk.msg = true, ""
		tarRun(func(bool) {}, "-xzf", file, "-C", dest)
	case "backup/delete":
		if !backupRe.MatchString(in.Name) {
			writeErr(w, 400, "bad_request")
			return
		}
		os.Remove(file)
		os.Remove(file + ".src")
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func logQuery(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Unit, Since, Q string
		Errors         bool
	}
	if !decodeBody(w, r, &in) {
		return
	}
	since := map[string]string{"hour": "-1 hour", "today": "today", "week": "-7 days"}[in.Since]
	if since == "" || in.Unit != "" && !validUnit(in.Unit) {
		writeErr(w, 400, "bad_request")
		return
	}
	var out string
	var err error
	if _, e := exec.LookPath("journalctl"); e == nil {
		args := []string{"--no-pager", "-n", "3000", "--since", since}
		if in.Unit != "" {
			args = append(args, "-u", in.Unit)
		}
		if in.Errors {
			args = append(args, "-p", "err")
		}
		out, err = runCmd(30*time.Second, "journalctl", args...)
	} else { // no journal: plain syslog, without unit or date filters
		out, err = runCmd(30*time.Second, "sh", "-c", "tail -q -n 3000 /var/log/syslog /var/log/messages 2>/dev/null")
	}
	q := strings.ToLower(in.Q)
	keep := []string{}
	for _, l := range strings.Split(out, "\n") {
		if q == "" || strings.Contains(strings.ToLower(l), q) {
			keep = append(keep, l)
		}
	}
	if len(keep) > 500 {
		keep = keep[len(keep)-500:]
	}
	s := strings.Join(keep, "\n")
	if s == "" && err != nil {
		s = err.Error()
	}
	writeJSON(w, 200, map[string]any{"out": s})
}
