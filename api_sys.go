package main

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type sampler struct {
	mu             sync.RWMutex
	cpu            float64
	rxRate, txRate float64
	rx, tx         uint64
}

var smp sampler

func readCPU() (total, idle uint64) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return
	}
	line := strings.SplitN(string(b), "\n", 2)[0]
	f := strings.Fields(line)
	if len(f) < 5 {
		return
	}
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		if i < 8 {
			total += n
		}
		if i == 3 || i == 4 {
			idle += n
		}
	}
	return
}

func readNet() (rx, tx uint64) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		if strings.TrimSpace(line[:i]) == "lo" {
			continue
		}
		v := strings.Fields(line[i+1:])
		if len(v) < 9 {
			continue
		}
		a, _ := strconv.ParseUint(v[0], 10, 64)
		b, _ := strconv.ParseUint(v[8], 10, 64)
		rx += a
		tx += b
	}
	return
}

func startSampler() {
	go func() {
		pt, pi := readCPU()
		prx, ptx := readNet()
		last := time.Now()
		for {
			time.Sleep(2 * time.Second)
			t, i := readCPU()
			rx, tx := readNet()
			now := time.Now()
			dt := now.Sub(last).Seconds()
			smp.mu.Lock()
			if t > pt {
				smp.cpu = 100 * (1 - float64(i-pi)/float64(t-pt))
			}
			if dt > 0 && rx >= prx && tx >= ptx {
				smp.rxRate = float64(rx-prx) / dt
				smp.txRate = float64(tx-ptx) / dt
			}
			smp.rx, smp.tx = rx, tx
			smp.mu.Unlock()
			pt, pi, prx, ptx, last = t, i, rx, tx, now
		}
	}()
}

func readFirst(p string) string {
	b, _ := os.ReadFile(p)
	return strings.TrimSpace(string(b))
}

func meminfo() map[string]uint64 {
	m := map[string]uint64{}
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return m
	}
	for _, l := range strings.Split(string(b), "\n") {
		i := strings.Index(l, ":")
		if i < 0 {
			continue
		}
		f := strings.Fields(l[i+1:])
		if len(f) > 0 {
			v, _ := strconv.ParseUint(f[0], 10, 64)
			m[l[:i]] = v * 1024
		}
	}
	return m
}

// cgroupMem reports container memory limits when they are lower than the host's.
func cgroupMem(hostTotal uint64) (total, used uint64, ok bool) {
	s := readFirst("/sys/fs/cgroup/memory.max")
	if s == "" || s == "max" {
		return
	}
	total, _ = strconv.ParseUint(s, 10, 64)
	if total == 0 || total >= hostTotal {
		return 0, 0, false
	}
	used, _ = strconv.ParseUint(readFirst("/sys/fs/cgroup/memory.current"), 10, 64)
	if b, err := os.ReadFile("/sys/fs/cgroup/memory.stat"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "inactive_file ") {
				v, _ := strconv.ParseUint(strings.Fields(l)[1], 10, 64)
				if v < used {
					used -= v
				}
			}
		}
	}
	return total, used, true
}

func osName() string {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return runtime.GOOS
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(l, "PRETTY_NAME="), `"`)
		}
	}
	return runtime.GOOS
}

func cpuModel() string {
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "model name") || strings.HasPrefix(l, "Model") {
			if i := strings.Index(l, ":"); i >= 0 {
				return strings.TrimSpace(l[i+1:])
			}
		}
	}
	return ""
}

var skipFS = map[string]bool{
	"proc": true, "sysfs": true, "devtmpfs": true, "devpts": true, "tmpfs": true, "cgroup": true,
	"cgroup2": true, "mqueue": true, "debugfs": true, "tracefs": true, "securityfs": true,
	"pstore": true, "bpf": true, "autofs": true, "hugetlbfs": true, "fusectl": true,
	"configfs": true, "binfmt_misc": true, "rpc_pipefs": true, "nsfs": true, "squashfs": true,
	"efivarfs": true, "overlay": false,
}

func disks() []map[string]any {
	out := []map[string]any{}
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return out
	}
	defer f.Close()
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Fields(sc.Text())
		if len(p) < 3 {
			continue
		}
		dev, mnt, typ := p[0], strings.ReplaceAll(p[1], `\040`, " "), p[2]
		if skipFS[typ] {
			continue
		}
		if strings.HasPrefix(mnt, "/proc") || strings.HasPrefix(mnt, "/sys") || strings.HasPrefix(mnt, "/dev") ||
			strings.HasPrefix(mnt, "/run") || strings.HasPrefix(mnt, "/snap") || strings.HasPrefix(mnt, "/var/lib/docker") {
			continue
		}
		if typ == "overlay" && mnt != "/" {
			continue
		}
		var st syscall.Statfs_t
		if syscall.Statfs(mnt, &st) != nil || st.Blocks == 0 {
			continue
		}
		key := dev
		if typ == "overlay" {
			key = "overlay"
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		bs := uint64(st.Bsize)
		total := st.Blocks * bs
		free := st.Bavail * bs
		out = append(out, map[string]any{
			"mount": mnt, "fs": typ, "dev": dev, "total": total, "free": free,
			"used": (st.Blocks - st.Bfree) * bs,
		})
	}
	return out
}

func topProcs(n int) []map[string]any {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	type pr struct {
		pid  int
		name string
		rss  uint64
	}
	var ps []pr
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "status"))
		if err != nil {
			continue
		}
		var name string
		var rss uint64
		for _, l := range strings.Split(string(b), "\n") {
			switch {
			case strings.HasPrefix(l, "Name:"):
				name = strings.TrimSpace(l[5:])
			case strings.HasPrefix(l, "VmRSS:"):
				f := strings.Fields(l[6:])
				if len(f) > 0 {
					v, _ := strconv.ParseUint(f[0], 10, 64)
					rss = v * 1024
				}
			}
		}
		if rss > 0 {
			ps = append(ps, pr{pid, name, rss})
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].rss > ps[j].rss })
	if len(ps) > n {
		ps = ps[:n]
	}
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, map[string]any{"pid": p.pid, "name": p.name, "rss": p.rss})
	}
	return out
}

func sysInfo() map[string]any {
	host, _ := os.Hostname()
	mi := meminfo()
	memTotal := mi["MemTotal"]
	memUsed := memTotal - mi["MemAvailable"]
	if t, u, ok := cgroupMem(memTotal); ok {
		memTotal, memUsed = t, u
	}
	up, _ := strconv.ParseFloat(strings.Fields(readFirst("/proc/uptime") + " 0")[0], 64)
	la := strings.Fields(readFirst("/proc/loadavg"))
	load := []string{"0", "0", "0"}
	if len(la) >= 3 {
		load = la[:3]
	}
	smp.mu.RLock()
	cpu, rxr, txr, rx, tx := smp.cpu, smp.rxRate, smp.txRate, smp.rx, smp.tx
	smp.mu.RUnlock()
	return map[string]any{
		"version":  Version,
		"hostname": host,
		"os":       osName(),
		"kernel":   readFirst("/proc/sys/kernel/osrelease"),
		"arch":     runtime.GOARCH,
		"uptime":   int64(up),
		"load":     load,
		"cpu":      map[string]any{"model": cpuModel(), "cores": runtime.NumCPU(), "usage": cpu},
		"mem": map[string]any{
			"total": memTotal, "used": memUsed,
			"swap_total": mi["SwapTotal"], "swap_used": mi["SwapTotal"] - mi["SwapFree"],
		},
		"disks": disks(),
		"net":   map[string]any{"rx_rate": rxr, "tx_rate": txr, "rx": rx, "tx": tx},
		"procs": topProcs(8),
	}
}

// ---------------------------------------------------------------- services (systemd)

func hasSystemd() bool {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	_, err := os.Stat("/run/systemd/system")
	return err == nil
}

func runCmd(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(out), err
}

type svcInfo struct {
	Unit    string `json:"unit"`
	Load    string `json:"load"`
	Active  string `json:"active"`
	Sub     string `json:"sub"`
	Desc    string `json:"desc"`
	Enabled string `json:"enabled"`
}

func listServices() ([]svcInfo, error) {
	out, err := runCmd(10*time.Second, "systemctl", "list-units", "--type=service", "--all", "--no-legend", "--plain", "--no-pager")
	if err != nil && out == "" {
		return nil, err
	}
	enabled := map[string]string{}
	if uf, err := runCmd(10*time.Second, "systemctl", "list-unit-files", "--type=service", "--no-legend", "--plain", "--no-pager"); err == nil || uf != "" {
		for _, l := range strings.Split(uf, "\n") {
			f := strings.Fields(l)
			if len(f) >= 2 {
				enabled[f[0]] = f[1]
			}
		}
	}
	list := []svcInfo{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) > 0 && (f[0] == "●" || f[0] == "*") {
			f = f[1:]
		}
		if len(f) < 4 || !strings.HasSuffix(f[0], ".service") || f[1] == "not-found" {
			continue
		}
		list = append(list, svcInfo{f[0], f[1], f[2], f[3], strings.Join(f[4:], " "), enabled[f[0]]})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Unit < list[j].Unit })
	return list, nil
}

// validUnit also refuses a leading "-", which systemctl would read as an option.
func validUnit(u string) bool { return unitRe.MatchString(u) && !strings.HasPrefix(u, "-") }

// serviceDo runs a systemctl action. Stopping or restarting the panel itself is delayed so the reply can be sent first.
func serviceDo(unit, action string) error {
	switch action {
	case "start", "stop", "restart", "enable", "disable":
	default:
		return errors.New("bad action")
	}
	if !validUnit(unit) || !hasSystemd() {
		return errors.New("bad unit")
	}
	if unit == serviceName+".service" && (action == "stop" || action == "restart") {
		go func() { time.Sleep(700 * time.Millisecond); runCmd(30*time.Second, "systemctl", action, "--", unit) }()
		return nil
	}
	if out, err := runCmd(30*time.Second, "systemctl", action, "--", unit); err != nil {
		return errors.New(strings.TrimSpace(out))
	}
	return nil
}

func (a *App) services(w http.ResponseWriter, r *http.Request) {
	if !hasSystemd() {
		writeJSON(w, 200, map[string]any{"available": false, "services": []any{}})
		return
	}
	list, err := listServices()
	if err != nil {
		writeErr(w, 500, "error", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"available": true, "services": list})
}

func (a *App) serviceAction(w http.ResponseWriter, r *http.Request) {
	var in struct{ Unit, Action string }
	if !decodeBody(w, r, &in) {
		return
	}
	if err := serviceDo(in.Unit, in.Action); err != nil {
		if err.Error() == "bad action" || err.Error() == "bad unit" {
			writeErr(w, 400, "bad_request")
		} else {
			writeErr(w, 500, "error", err.Error())
		}
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *App) serviceLogs(w http.ResponseWriter, r *http.Request) {
	unit := r.URL.Query().Get("unit")
	if !validUnit(unit) {
		writeErr(w, 400, "bad_request")
		return
	}
	out, _ := runCmd(10*time.Second, "journalctl", "-u", unit, "-n", "200", "--no-pager", "-o", "short-iso")
	writeJSON(w, 200, map[string]any{"log": out})
}
