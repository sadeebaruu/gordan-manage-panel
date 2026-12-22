package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Share struct {
	Token   string `json:"token"`
	Path    string `json:"path"`
	Created int64  `json:"created"`
	Expires int64  `json:"expires"` // unix seconds, 0 = never
	MaxDL   int    `json:"max_dl"`  // 0 = unlimited
	Count   int    `json:"count"`
}

var (
	shMu   sync.Mutex
	shares = map[string]*Share{}
)

func sharesFile() string { return filepath.Join(configDir(), "shares.json") }

func loadShares() {
	b, err := os.ReadFile(sharesFile())
	if err != nil {
		return
	}
	var l []*Share
	if json.Unmarshal(b, &l) != nil {
		return
	}
	shMu.Lock()
	for _, s := range l {
		shares[s.Token] = s
	}
	shMu.Unlock()
}

// callers must hold shMu
func saveSharesLocked() {
	l := make([]*Share, 0, len(shares))
	for _, s := range shares {
		l = append(l, s)
	}
	b, _ := json.MarshalIndent(l, "", " ")
	os.MkdirAll(configDir(), 0o700)
	os.WriteFile(sharesFile(), b, 0o600)
}

func (s *Share) dead() bool {
	return (s.Expires > 0 && time.Now().Unix() > s.Expires) || (s.MaxDL > 0 && s.Count >= s.MaxDL)
}

func (a *App) shareCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path  string
		Hours int
		Max   int
	}
	if !decodeBody(w, r, &in) {
		return
	}
	p, err := cleanPath(in.Path)
	if err != nil || p == "/" {
		badPath(w)
		return
	}
	if _, err := os.Stat(p); err != nil {
		fsErr(w, err)
		return
	}
	s := &Share{Token: randStr(24), Path: p, Created: time.Now().Unix(), MaxDL: in.Max}
	if in.Hours > 0 {
		s.Expires = time.Now().Add(time.Duration(in.Hours) * time.Hour).Unix()
	}
	shMu.Lock()
	shares[s.Token] = s
	saveSharesLocked()
	shMu.Unlock()
	writeJSON(w, 200, map[string]any{"token": s.Token, "name": filepath.Base(p)})
}

func (a *App) shareList(w http.ResponseWriter, r *http.Request) {
	shMu.Lock()
	out := []map[string]any{}
	changed := false
	for k, s := range shares {
		if s.dead() {
			delete(shares, k)
			changed = true
			continue
		}
		_, err := os.Stat(s.Path)
		out = append(out, map[string]any{
			"token": s.Token, "path": s.Path, "name": filepath.Base(s.Path), "created": s.Created,
			"expires": s.Expires, "max_dl": s.MaxDL, "count": s.Count, "exists": err == nil,
		})
	}
	if changed {
		saveSharesLocked()
	}
	shMu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i]["created"].(int64) > out[j]["created"].(int64) })
	writeJSON(w, 200, map[string]any{"shares": out})
}

func (a *App) shareDelete(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if !decodeBody(w, r, &in) {
		return
	}
	shMu.Lock()
	delete(shares, in.Token)
	saveSharesLocked()
	shMu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true})
}

// public: /s/<token>/<name>
func (a *App) handleShare(w http.ResponseWriter, r *http.Request, sub string) {
	parts := strings.SplitN(strings.TrimPrefix(sub, "/s/"), "/", 2)
	shMu.Lock()
	s := shares[parts[0]]
	if s == nil || s.dead() {
		shMu.Unlock()
		http.NotFound(w, r)
		return
	}
	rg := r.Header.Get("Range")
	if rg == "" || strings.HasPrefix(rg, "bytes=0-") {
		s.Count++
		saveSharesLocked()
	}
	path := s.Path
	shMu.Unlock()
	st, err := os.Stat(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if st.IsDir() {
		streamZip(w, zipName([]string{path}), []string{path})
		return
	}
	serveFile(w, r, path, false)
}
