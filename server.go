package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

type App struct {
	mu       sync.RWMutex
	cfg      *Config
	sessions map[string]time.Time
	limit    limiter
	static   http.Handler
	index    []byte
	prefix   string // "" (served at the root) or "/secretpath"
}

func hashTok(t string) string { h := sha256.Sum256([]byte(t)); return hex.EncodeToString(h[:]) }

func sessionsFile() string { return filepath.Join(configDir(), "sessions.json") }

func (a *App) loadSessions() {
	b, err := os.ReadFile(sessionsFile())
	if err != nil {
		return
	}
	var st sessionStore
	if json.Unmarshal(b, &st) != nil || st.Cred != credTag(a.cfg) {
		return // credentials changed (e.g. reset from the terminal menu): sign everyone out
	}
	for k, exp := range st.Sessions {
		if t := time.Unix(exp, 0); t.After(time.Now()) {
			a.sessions[k] = t
		}
	}
}

type sessionStore struct {
	Cred     string           `json:"cred"`
	Sessions map[string]int64 `json:"sessions"`
}

func credTag(c *Config) string { return hashTok(c.Username + "\x00" + c.PassHash) }

// caller holds a.mu
func (a *App) saveSessionsLocked() {
	m := map[string]int64{}
	for k, t := range a.sessions {
		if t.After(time.Now()) {
			m[k] = t.Unix()
		}
	}
	b, _ := json.Marshal(sessionStore{Cred: credTag(a.cfg), Sessions: m})
	os.MkdirAll(configDir(), 0o700)
	os.WriteFile(sessionsFile(), b, 0o600)
}

func newApp(cfg *Config) *App {
	sub, _ := fs.Sub(webFS, "web")
	idx, _ := fs.ReadFile(sub, "index.html")
	bp := ""
	if cfg.BasePath != "" {
		bp = "/" + cfg.BasePath
	}
	idx = []byte(strings.NewReplacer("__BP__", bp, "__V__", Version).Replace(string(idx)))
	app := &App{
		prefix:   bp,
		cfg:      cfg,
		sessions: map[string]time.Time{},
		limit:    limiter{m: map[string]*failInfo{}},
		static:   http.FileServer(http.FS(sub)),
		index:    idx,
	}
	app.loadSessions()
	return app
}

func serve() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("cannot read %s: %v\nRun: gordan-manage init", configPath(), err)
	}
	app := newApp(cfg)
	startSampler()
	startHistory()
	loadShares()
	startTelegram(app)
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           app,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	if cfg.BasePath == "" {
		log.Printf("WARNING: base_path is empty, so the panel is served at the root URL. A secret path is safer (gordan-manage menu, option 3).")
	}
	shown := ""
	if cfg.BasePath != "" {
		shown = cfg.BasePath + "/"
	}
	if cfg.TLS {
		crt, key, err := ensureCert(cfg)
		if err != nil {
			log.Fatalf("certificate: %v", err)
		}
		cert, err := tls.LoadX509KeyPair(crt, key)
		if err != nil {
			log.Fatalf("cannot load certificate: %v", err)
		}
		ln, err := net.Listen("tcp", srv.Addr)
		if err != nil {
			log.Fatal(err)
		}
		sn := newSniffer(ln)
		redirect := &http.Server{Handler: http.HandlerFunc(redirectToHTTPS), ReadHeaderTimeout: 10 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
		go redirect.Serve(sn.plain)
		tlsLn := tls.NewListener(sn.tls, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
		log.Printf("Gordan Manage Panel %s listening on https://0.0.0.0:%d/%s", Version, cfg.Port, shown)
		log.Fatal(srv.Serve(tlsLn))
	}
	log.Printf("Gordan Manage Panel %s listening on http://0.0.0.0:%d/%s", Version, cfg.Port, shown)
	log.Fatal(srv.ListenAndServe())
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	prefix := a.prefix
	p := r.URL.Path
	if prefix != "" {
		if p == prefix {
			http.Redirect(w, r, prefix+"/", http.StatusFound)
			return
		}
		if !strings.HasPrefix(p, prefix+"/") {
			http.NotFound(w, r)
			return
		}
	}
	sub := strings.TrimPrefix(p, prefix)
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	if r.TLS != nil && a.cfg.CertFile != "" {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
	switch {
	case sub == "/":
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-store")
		w.Write(a.index)
	case strings.HasPrefix(sub, "/static/"):
		if strings.HasSuffix(sub, "/") || sub == "/static/vendor" { // no directory listings
			http.NotFound(w, r)
			return
		}
		h.Set("Cache-Control", "public, max-age=3600")
		r2 := r.Clone(r.Context())
		r2.URL.Path = strings.TrimPrefix(sub, "/static")
		a.static.ServeHTTP(w, r2)
	case strings.HasPrefix(sub, "/s/"):
		a.handleShare(w, r, sub)
	case strings.HasPrefix(sub, "/api/"):
		a.handleAPI(w, r, strings.TrimPrefix(sub, "/api/"))
	default:
		http.NotFound(w, r)
	}
}

// ---------------------------------------------------------------- auth

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (a *App) cookieName() string { return "gm_session" }

func (a *App) authed(r *http.Request) bool {
	c, err := r.Cookie(a.cookieName())
	if err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key := hashTok(c.Value)
	exp, ok := a.sessions[key]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(a.sessions, key)
		return false
	}
	return true
}

func (a *App) newSession(w http.ResponseWriter, r *http.Request) {
	tok := randHex(32)
	a.mu.Lock()
	exp := time.Now().Add(time.Duration(a.cfg.SessionHours) * time.Hour)
	a.sessions[hashTok(tok)] = exp
	for k, v := range a.sessions { // drop expired ones
		if time.Now().After(v) {
			delete(a.sessions, k)
		}
	}
	a.saveSessionsLocked()
	secure := a.cfg.TLS || r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	a.mu.Unlock()
	cpath := a.prefix
	if cpath == "" {
		cpath = "/"
	}
	http.SetCookie(w, &http.Cookie{
		Name: a.cookieName(), Value: tok, Path: cpath, Expires: exp,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
	})
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("X-Requested-With") != "gordan" {
		writeErr(w, 403, "csrf")
		return
	}
	key := limitKey(r)
	// small body and a short deadline: this endpoint is reachable without a session
	rc := http.NewResponseController(w)
	rc.SetReadDeadline(time.Now().Add(10 * time.Second))
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var in struct{ Username, Password string }
	if !decodeBody(w, r, &in) {
		return
	}
	rc.SetReadDeadline(time.Time{})
	if !a.limit.attempt(key) {
		writeErr(w, 429, "locked")
		return
	}
	release, ok := hashSlot(r)
	if !ok {
		writeErr(w, 429, "locked")
		return
	}
	a.mu.RLock()
	cfg := *a.cfg
	a.mu.RUnlock()
	okPass := cfg.checkPassword(in.Password)
	okUser := subtle.ConstantTimeCompare([]byte(in.Username), []byte(cfg.Username)) == 1
	release()
	if !(okPass && okUser) {
		time.Sleep(400 * time.Millisecond)
		writeErr(w, 401, "invalid")
		return
	}
	a.limit.success(key)
	if cfg.PassIter < pbkdfIter { // upgrade an older, weaker hash
		a.mu.Lock()
		if a.cfg.PassHash == cfg.PassHash {
			a.cfg.setPassword(in.Password)
			if err := saveConfig(a.cfg); err != nil {
				log.Printf("cannot save upgraded password hash: %v", err)
			}
			a.saveSessionsLocked()
		}
		a.mu.Unlock()
	}
	a.newSession(w, r)
	writeJSON(w, 200, map[string]any{"ok": true})
}

var unitRe = regexp.MustCompile(`^[a-zA-Z0-9@:._\-\\]+\.(service|socket|timer)$`)
var userRe = regexp.MustCompile(`^[A-Za-z0-9_.\-]{3,32}$`)

// postOnly lists the routes that change something.
var postOnly = map[string]bool{
	"logout": true, "account": true, "panel/restart": true, "service/action": true,
	"fs/mkdir": true, "fs/newfile": true, "fs/rename": true, "fs/copy": true, "fs/move": true,
	"fs/delete": true, "fs/chmod": true, "fs/write": true, "upload": true,
	"share/create": true, "share/delete": true,
	"term/new": true, "term/close": true, "term/input": true, "term/resize": true,
}

// foreignOrigin reports requests that the browser says come from another site, including
// a sibling subdomain (which SameSite cookies do not stop).
func foreignOrigin(r *http.Request) bool {
	s := r.Header.Get("Sec-Fetch-Site")
	return s == "cross-site" || s == "same-site"
}

func (a *App) handleAPI(w http.ResponseWriter, r *http.Request, name string) {
	if foreignOrigin(r) {
		writeErr(w, 403, "csrf")
		return
	}
	if name == "login" {
		a.login(w, r)
		return
	}
	if !a.authed(r) {
		writeErr(w, 401, "unauthorized")
		return
	}
	if r.Method != http.MethodGet && r.Header.Get("X-Requested-With") != "gordan" {
		writeErr(w, 403, "csrf")
		return
	}
	if postOnly[name] && r.Method != http.MethodPost {
		writeErr(w, 405, "bad_request")
		return
	}
	if strings.HasPrefix(name, "term/") {
		a.termAPI(w, r, strings.TrimPrefix(name, "term/"))
		return
	}
	switch name {
	case "telegram":
		a.telegramAPI(w, r)
	case "panel/restart":
		writeJSON(w, 200, map[string]any{"ok": true})
		go func() { time.Sleep(600 * time.Millisecond); restartSelf() }()
	case "session":
		a.mu.RLock()
		u, term := a.cfg.Username, !a.cfg.NoTerminal
		a.mu.RUnlock()
		writeJSON(w, 200, map[string]any{"ok": true, "user": u, "version": Version, "repo": repoSlug, "terminal": term})
	case "logout":
		if c, err := r.Cookie(a.cookieName()); err == nil {
			a.mu.Lock()
			delete(a.sessions, hashTok(c.Value))
			a.saveSessionsLocked()
			a.mu.Unlock()
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	case "account":
		a.account(w, r)
	case "deploy/list", "deploy/save", "deploy/delete", "deploy/run":
		a.deploy(w, r, name)
	case "backup/list", "backup/create", "backup/restore", "backup/delete":
		a.backup(w, r, name)
	case "logs":
		logQuery(w, r)
	case "conf/list":
		confList(w)
	case "conf/open", "conf/save", "conf/apply":
		a.confRoute(w, r, name)
	case "tool/list":
		toolList(w)
	case "tool/run":
		toolRun(w, r)
	case "tool/install":
		toolInstall(w, r)
	case "monitor":
		writeJSON(w, 200, monitorInfo())
	case "sys":
		writeJSON(w, 200, sysInfo())
	case "ip":
		a.publicIP(w, r)
	case "services":
		a.services(w, r)
	case "service/action":
		a.serviceAction(w, r)
	case "service/logs":
		a.serviceLogs(w, r)
	case "fs/list":
		a.fsList(w, r)
	case "fs/mkdir":
		a.fsMkdir(w, r)
	case "fs/newfile":
		a.fsNewFile(w, r)
	case "fs/rename":
		a.fsRename(w, r)
	case "fs/copy":
		a.fsCopyMove(w, r, false)
	case "fs/move":
		a.fsCopyMove(w, r, true)
	case "fs/delete":
		a.fsDelete(w, r)
	case "fs/chmod":
		a.fsChmod(w, r)
	case "fs/read":
		a.fsRead(w, r)
	case "fs/write":
		a.fsWrite(w, r)
	case "fs/size":
		a.fsSize(w, r)
	case "download":
		a.download(w, r)
	case "upload":
		a.upload(w, r)
	case "share/create":
		a.shareCreate(w, r)
	case "share/list":
		a.shareList(w, r)
	case "share/delete":
		a.shareDelete(w, r)
	default:
		writeErr(w, 404, "not_found")
	}
}

func (a *App) account(w http.ResponseWriter, r *http.Request) {
	var in struct{ Current, Username, Password string }
	if !decodeBody(w, r, &in) {
		return
	}
	key := "account " + limitKey(r)
	if !a.limit.attempt(key) {
		writeErr(w, 429, "locked")
		return
	}
	release, ok := hashSlot(r)
	if !ok {
		writeErr(w, 429, "locked")
		return
	}
	defer release()
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.cfg.checkPassword(in.Current) {
		writeErr(w, 401, "invalid")
		return
	}
	a.limit.success(key)
	if in.Username != "" && !userRe.MatchString(in.Username) {
		writeErr(w, 400, "bad_user")
		return
	}
	if in.Password != "" && len(in.Password) < 8 {
		writeErr(w, 400, "weak")
		return
	}
	if in.Username == "" && in.Password == "" {
		writeErr(w, 400, "bad_request")
		return
	}
	if in.Username != "" {
		a.cfg.Username = in.Username
	}
	if in.Password != "" {
		a.cfg.setPassword(in.Password)
	}
	if err := saveConfig(a.cfg); err != nil {
		writeErr(w, 500, "error", err.Error())
		return
	}
	a.sessions = map[string]time.Time{}
	a.saveSessionsLocked()
	killAllTerms() // a root shell must not outlive a credential change
	writeJSON(w, 200, map[string]any{"ok": true})
}

// restartSelf restarts the panel service (or exits so a supervisor restarts it).
func restartSelf() {
	if hasSystemd() {
		if out, _ := exec.Command("systemctl", "is-active", serviceName).Output(); strings.TrimSpace(string(out)) == "active" {
			exec.Command("systemctl", "restart", serviceName).Run()
			return
		}
	}
	os.Exit(0)
}

// resetCredentials sets new login details and signs every web session out.
func (a *App) resetCredentials(user, pass string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Username = user
	a.cfg.setPassword(pass)
	if err := saveConfig(a.cfg); err != nil {
		return err
	}
	a.sessions = map[string]time.Time{}
	a.saveSessionsLocked()
	killAllTerms()
	return nil
}
