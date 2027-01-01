package main

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type project struct {
	Name   string `json:"name"`
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
	Build  string `json:"build"`
	Test   string `json:"test"`
	Deploy string `json:"deploy"`
}

var (
	nameRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	repoRe   = regexp.MustCompile(`^(https://[^@\s]+|ssh://\S+|git@[^\s:]+:\S+|/\S+)$`) // no passwords in URLs
	branchRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]{0,100}$`)

	dep struct {
		sync.Mutex
		running   bool
		name, log string
	}
)

func init() {
	packages["git"] = [5]string{"git", "git", "git", "git", "git"}
	for _, n := range []string{"deploy/save", "deploy/delete", "deploy/run"} {
		postOnly[n] = true
	}
}

func deployRoot() string {
	if d := os.Getenv("GORDAN_DEPLOY_DIR"); d != "" {
		return d
	}
	return "/opt/gordan-deploy"
}

func loadProjects() map[string]project {
	m := map[string]project{}
	b, _ := os.ReadFile(filepath.Join(configDir(), "deploy.json"))
	json.Unmarshal(b, &m)
	return m
}

// releases lists successful releases, newest first.
func releases(name string) (ids []string, current string) {
	base := filepath.Join(deployRoot(), name)
	marks, _ := filepath.Glob(filepath.Join(base, "releases", "*.ok"))
	slices.Sort(marks)
	slices.Reverse(marks)
	ids = []string{}
	for _, m := range marks {
		ids = append(ids, strings.TrimSuffix(filepath.Base(m), ".ok"))
	}
	t, _ := os.Readlink(filepath.Join(base, "current"))
	if t != "" {
		current = filepath.Base(t)
	}
	return
}

func depLog(s string) {
	dep.Lock()
	dep.log += s + "\n"
	if len(dep.log) > 200000 {
		dep.log = dep.log[len(dep.log)-200000:]
	}
	dep.Unlock()
}

func step(title, dir, script string) bool {
	if strings.TrimSpace(script) == "" {
		return true
	}
	depLog("▶ " + title)
	out, err := runCmd(15*time.Minute, "sh", "-c", `export HOME="${HOME:-/root}"; cd "$1" || exit 1; eval "$2"`, "sh", dir, script)
	depLog(out)
	if err != nil {
		depLog("✗ " + title + ": " + err.Error())
		return false
	}
	depLog("✓ " + title)
	return true
}

// activate atomically points "current" at dir.
func activate(base, dir string) error {
	tmp := filepath.Join(base, ".current")
	os.Remove(tmp)
	if err := os.Symlink(dir, tmp); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(base, "current"))
}

// switchTo activates a release and runs the deploy command, going back if that fails.
func switchTo(p project, base, dir string) bool {
	prev, _ := os.Readlink(filepath.Join(base, "current"))
	if err := activate(base, dir); err != nil {
		depLog(err.Error())
		return false
	}
	if step("deploy", dir, p.Deploy) {
		return true
	}
	if prev != "" && prev != dir && activate(base, prev) == nil {
		depLog("↩ automatic rollback")
		step("deploy (previous release)", prev, p.Deploy)
	} else if prev == "" {
		os.Remove(filepath.Join(base, "current"))
	}
	return false
}

func runDeploy(p project, rollback string) {
	defer func() {
		dep.Lock()
		dep.running = false
		dep.Unlock()
	}()
	base := filepath.Join(deployRoot(), p.Name)
	rel := filepath.Join(base, "releases")
	if rollback != "" {
		if switchTo(p, base, filepath.Join(rel, rollback)) {
			depLog("✅ rolled back")
		}
		return
	}
	if err := os.MkdirAll(rel, 0o755); err != nil {
		depLog(err.Error())
		return
	}
	dir := filepath.Join(rel, strconv.FormatInt(time.Now().Unix(), 10))
	depLog("▶ fetch")
	out, err := runCmd(10*time.Minute, "git", "clone", "--depth", "1", "--branch", p.Branch, "--", p.Repo, dir)
	depLog(out)
	if err != nil || !step("build", dir, p.Build) || !step("test", dir, p.Test) || !switchTo(p, base, dir) {
		os.RemoveAll(dir)
		depLog("❌ failed")
		return
	}
	os.WriteFile(dir+".ok", nil, 0o600)
	ids, cur := releases(p.Name)
	for i, id := range ids {
		if i >= 5 && id != cur {
			os.RemoveAll(filepath.Join(rel, id))
			os.Remove(filepath.Join(rel, id+".ok"))
		}
	}
	depLog("✅ done")
}

func (a *App) deploy(w http.ResponseWriter, r *http.Request, name string) {
	a.mu.RLock()
	off := a.cfg.NoTerminal // deploy commands are a shell, so they follow the terminal switch
	a.mu.RUnlock()
	all := loadProjects()
	if name == "deploy/list" {
		list := []map[string]any{}
		for n, p := range all {
			ids, cur := releases(n)
			list = append(list, map[string]any{"p": p, "releases": ids, "current": cur, "path": filepath.Join(deployRoot(), n, "current")})
		}
		_, gitErr := exec.LookPath("git")
		dep.Lock()
		defer dep.Unlock()
		writeJSON(w, 200, map[string]any{"projects": list, "git": gitErr == nil, "off": off,
			"job": map[string]any{"running": dep.running, "name": dep.name, "log": dep.log}})
		return
	}
	var in struct {
		project
		Release string
	}
	if !decodeBody(w, r, &in) {
		return
	}
	dep.Lock()
	defer dep.Unlock()
	if off || dep.running {
		writeErr(w, 403, "protected")
		return
	}
	p, known := all[in.Name]
	switch name {
	case "deploy/save":
		if !nameRe.MatchString(in.Name) || !repoRe.MatchString(in.Repo) || !branchRe.MatchString(in.Branch) {
			writeErr(w, 400, "bad_request")
			return
		}
		all[in.Name] = in.project
	case "deploy/delete":
		delete(all, in.Name) // released files stay on disk
	case "deploy/run":
		ids, _ := releases(in.Name)
		if !known || in.Release != "" && !slices.Contains(ids, in.Release) {
			writeErr(w, 400, "bad_request")
			return
		}
		dep.running, dep.name, dep.log = true, in.Name, ""
		go runDeploy(p, in.Release)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	b, _ := json.MarshalIndent(all, "", "  ")
	if err := os.WriteFile(filepath.Join(configDir(), "deploy.json"), b, 0o600); err != nil {
		fsErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
