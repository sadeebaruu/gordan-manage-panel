package main

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type point struct {
	CPU float64 `json:"cpu"`
	Mem float64 `json:"mem"`
	Rx  float64 `json:"rx"`
	Tx  float64 `json:"tx"`
}

var hist struct {
	mu sync.Mutex
	p  []point
}

// startHistory keeps one hour of samples (every 5s) in memory.
func startHistory() {
	go func() {
		for {
			time.Sleep(5 * time.Second)
			m := meminfo()
			total := m["MemTotal"]
			used := total - m["MemAvailable"]
			if t, u, ok := cgroupMem(total); ok {
				total, used = t, u
			}
			smp.mu.RLock()
			p := point{CPU: smp.cpu, Rx: smp.rxRate, Tx: smp.txRate}
			smp.mu.RUnlock()
			if total > 0 {
				p.Mem = 100 * float64(used) / float64(total)
			}
			hist.mu.Lock()
			hist.p = append(hist.p, p)
			if len(hist.p) > 720 {
				hist.p = hist.p[1:]
			}
			hist.mu.Unlock()
		}
	}()
}

// listening returns the TCP ports in LISTEN state and whether they are reachable from outside.
func listening() []map[string]any {
	open := map[int]bool{}
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, _ := os.ReadFile(f)
		for _, l := range strings.Split(string(b), "\n") {
			v := strings.Fields(l)
			if len(v) < 4 || v[3] != "0A" {
				continue
			}
			addr, port, ok := strings.Cut(v[1], ":")
			n, err := strconv.ParseUint(port, 16, 16)
			if !ok || err != nil {
				continue
			}
			local := strings.HasSuffix(addr, "7F") && len(addr) == 8 || addr == "00000000000000000000000001000000"
			open[int(n)] = open[int(n)] || !local
		}
	}
	ports := make([]int, 0, len(open))
	for p := range open {
		ports = append(ports, p)
	}
	sort.Ints(ports)
	out := []map[string]any{}
	for _, p := range ports {
		out = append(out, map[string]any{"port": p, "public": open[p]})
	}
	return out
}

func monitorInfo() map[string]any {
	hist.mu.Lock()
	h := append([]point{}, hist.p...)
	hist.mu.Unlock()
	return map[string]any{"history": h, "ports": listening(), "procs": topProcs(15), "disks": disks(),
		"load": readFirst("/proc/loadavg")}
}
