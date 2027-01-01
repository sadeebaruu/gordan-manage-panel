package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

const confMax, keepVersions = 1 << 20, 20

var (
	confMu    sync.Mutex
	versionRe = regexp.MustCompile(`^[0-9]{1,20}$`)
)

func init() {
	for _, n := range []string{"conf/open", "conf/save", "conf/apply"} {
		postOnly[n] = true
	}
}

func confKind(p string) string {
	switch {
	case strings.HasPrefix(p, "/etc/nginx/"):
		return "nginx"
	case filepath.Base(p) == "sshd_config" || strings.HasPrefix(p, "/etc/ssh/sshd_config.d/"):
		return "ssh"
	case strings.HasSuffix(p, ".service") || strings.HasSuffix(p, ".timer"):
		return "systemd"
	case strings.HasSuffix(p, ".json"):
		return "json"
	}
	return ""
}

// validate checks the file already written to p. checked is false when no checker exists.
func validate(p string, data []byte) (checked, ok bool, out string) {
	var cmd []string
	switch confKind(p) {
	case "json":
		return true, json.Valid(data), "JSON"
	case "nginx":
		cmd = []string{"nginx", "-t"}
	case "ssh":
		cmd = []string{"sshd", "-t"}
		if filepath.Base(p) == "sshd_config" {
			cmd = append(cmd, "-f", p)
		}
	case "systemd":
		cmd = []string{"systemd-analyze", "verify", p}
	default:
		return false, true, ""
	}
	if _, err := exec.LookPath(cmd[0]); err != nil {
		return false, true, ""
	}
	out, err := runCmd(30*time.Second, cmd[0], cmd[1:]...)
	if err != nil {
		out += "\n" + err.Error()
	}
	return true, err == nil, out
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func versionDir(p string) string { return filepath.Join(configDir(), "versions", sum([]byte(p))[:24]) }

func keepVersion(p string, old []byte) error {
	d := versionDir(p)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(d, strconv.FormatInt(time.Now().UnixNano(), 10)), old, 0o600); err != nil {
		return err
	}
	ents, _ := os.ReadDir(d) // sorted by name, which is the timestamp
	for i := 0; i < len(ents)-keepVersions; i++ {
		os.Remove(filepath.Join(d, ents[i].Name()))
	}
	return nil
}

func readConf(p string) ([]byte, bool) {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() > confMax {
		return nil, false
	}
	b, err := os.ReadFile(p)
	return b, err == nil && !bytes.ContainsRune(b, 0)
}

func confList(w http.ResponseWriter) {
	out := []string{}
	for _, g := range []string{"/etc/nginx/nginx.conf", "/etc/nginx/sites-available/*", "/etc/nginx/conf.d/*.conf",
		"/etc/ssh/sshd_config", "/etc/ssh/sshd_config.d/*.conf", "/etc/systemd/system/*.service",
		"/etc/systemd/system/*.timer", "/etc/fstab", "/etc/hosts", "/etc/resolv.conf"} {
		m, _ := filepath.Glob(g)
		out = append(out, m...)
	}
	writeJSON(w, 200, map[string]any{"files": out})
}

func confHandle(w http.ResponseWriter, r *http.Request, name string) {
	var in struct{ Path, Content, Base, Version string }
	if !decodeBody(w, r, &in) {
		return
	}
	p := filepath.Clean(in.Path)
	if !filepath.IsAbs(p) {
		writeErr(w, 400, "bad_request")
		return
	}
	confMu.Lock()
	defer confMu.Unlock()
	fail := func(msg string) { writeJSON(w, 200, map[string]any{"ok": false, "out": msg}) }
	if name == "conf/apply" {
		sh := map[string]string{"nginx": "nginx -s reload", "ssh": "systemctl reload ssh || systemctl reload sshd", "systemd": "systemctl daemon-reload"}[confKind(p)]
		if sh == "" {
			fail("-")
			return
		}
		out, err := runCmd(30*time.Second, "sh", "-c", sh)
		if err != nil {
			out += "\n" + err.Error()
		}
		writeJSON(w, 200, map[string]any{"ok": err == nil, "out": out})
		return
	}
	old, ok := readConf(p)
	if !ok {
		fail("cannot open: missing, binary, or over 1 MB")
		return
	}
	if name == "conf/open" {
		if in.Version != "" {
			if !versionRe.MatchString(in.Version) {
				writeErr(w, 400, "bad_request")
				return
			}
			b, err := os.ReadFile(filepath.Join(versionDir(p), in.Version))
			if err != nil {
				fail(err.Error())
				return
			}
			writeJSON(w, 200, map[string]any{"ok": true, "content": string(b)})
			return
		}
		ids := []string{}
		ents, _ := os.ReadDir(versionDir(p))
		for i := len(ents) - 1; i >= 0; i-- {
			ids = append(ids, ents[i].Name())
		}
		writeJSON(w, 200, map[string]any{"ok": true, "content": string(old), "base": sum(old), "versions": ids})
		return
	}
	data := []byte(in.Content)
	if in.Base != sum(old) {
		fail("the file changed on disk; open it again")
		return
	}
	if len(data) > confMax {
		fail("too large")
		return
	}
	if err := keepVersion(p, old); err != nil {
		fail(err.Error())
		return
	}
	// Writing in place keeps the owner, mode and symlink; a failed check puts the old bytes back.
	if err := os.WriteFile(p, data, 0o644); err != nil {
		os.WriteFile(p, old, 0o644)
		fail(err.Error())
		return
	}
	checked, valid, out := validate(p, data)
	if !valid {
		if err := os.WriteFile(p, old, 0o644); err != nil {
			out += "\nRESTORE FAILED: " + err.Error()
		}
		fail(out)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "checked": checked, "out": out, "kind": confKind(p)})
}

func (a *App) confRoute(w http.ResponseWriter, r *http.Request, n string) { confHandle(w, r, n) }
