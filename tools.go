package main

import (
	"net/http"
	"os/exec"
	"regexp"
	"sync"
	"time"
)

// Every action is a fixed script. User input only ever arrives as "$1", never as script text.
type tool struct {
	ID    string `json:"id"`
	Group string `json:"group"`
	En    string `json:"en"`
	Fa    string `json:"fa"`
	Need  string `json:"need"` // required program
	Arg   string `json:"arg"`  // what "$1" is, empty if none
	Write bool   `json:"write"`
	sh    string
}

var tools = []tool{
	{"units", "Services", "Enabled at boot", "فعال در بوت", "systemctl", "", false, "systemctl list-unit-files --type=service --no-pager"},
	{"timers", "Services", "Timers", "تایمرها", "systemctl", "", false, "systemctl list-timers --all --no-pager"},
	{"deps", "Services", "Dependencies", "وابستگی‌ها", "systemctl", "service", false, `systemctl list-dependencies --no-pager -- "$1"`},
	{"enable", "Services", "Enable", "فعال‌سازی در بوت", "systemctl", "service", true, `systemctl enable -- "$1"`},
	{"disable", "Services", "Disable", "غیرفعال در بوت", "systemctl", "service", true, `systemctl disable -- "$1"`},
	{"ps", "Containers", "Containers", "کانتینرها", "docker", "", false, "docker ps -a"},
	{"stats", "Containers", "Resource usage", "مصرف منابع", "docker", "", false, "docker stats --no-stream"},
	{"images", "Containers", "Images, volumes, networks", "ایمیج، والیوم، شبکه", "docker", "", false, "docker images; echo; docker volume ls; echo; docker network ls"},
	{"clog", "Containers", "Container log", "لاگ کانتینر", "docker", "container", false, `docker logs --tail 200 "$1"`},
	{"cstart", "Containers", "Start", "شروع", "docker", "container", true, `docker start "$1"`},
	{"cstop", "Containers", "Stop", "توقف", "docker", "container", true, `docker stop "$1"`},
	{"crestart", "Containers", "Restart", "راه‌اندازی مجدد", "docker", "container", true, `docker restart "$1"`},
	{"ports", "Network", "Listening and active connections", "پورت‌ها و اتصال‌ها", "ss", "", false, "ss -tunap"},
	{"route", "Network", "Interfaces, routes, DNS", "کارت شبکه، مسیرها، DNS", "ip", "", false, "ip -br addr; echo; ip route; echo; cat /etc/resolv.conf"},
	{"fw", "Network", "Firewall status", "وضعیت فایروال", "ufw", "", false, "ufw status verbose"},
	{"allow", "Network", "Open port", "باز کردن پورت", "ufw", "port", true, `ufw allow "$1"`},
	{"tls", "Network", "Check TLS certificate", "بررسی گواهی TLS", "openssl", "domain", false, `echo | timeout 15 openssl s_client -connect "$1:443" -servername "$1" 2>/dev/null | openssl x509 -noout -subject -issuer -dates`},
	{"blk", "Storage", "Disks and mounts", "دیسک‌ها و مانت‌ها", "lsblk", "", false, "lsblk -f; echo; df -h"},
	{"big", "Storage", "Files over 100 MB", "فایل‌های بالای ۱۰۰ مگ", "find", "", false, "find / -xdev -type f -size +100M -exec du -h {} + 2>/dev/null | sort -rh | head -30"},
	{"du", "Storage", "Folder sizes", "حجم پوشه‌ها", "du", "", false, "du -xh -d1 / 2>/dev/null | sort -rh | head -20"},
	{"raid", "Storage", "RAID and LVM", "RAID و LVM", "lvs", "", false, "cat /proc/mdstat 2>/dev/null; echo; pvs; vgs; lvs"},
	{"errors", "Logs", "Recent errors", "خطاهای اخیر", "journalctl", "", false, "journalctl -p err -n 200 --no-pager"},
	{"repeat", "Logs", "Repeated errors", "خطاهای تکراری", "journalctl", "", false, `journalctl -p err --since "-7 days" -o cat --no-pager | sed 's/[0-9]\+/N/g' | sort | uniq -c | sort -rn | head -25`},
	{"search", "Logs", "Search today", "جست‌وجو در امروز", "journalctl", "word", false, `journalctl --since today --no-pager | grep -iF -- "$1" | tail -200`},
	{"files", "Logs", "Log files (no journal)", "فایل لاگ (بدون journal)", "tail", "", false, "tail -n 100 /var/log/syslog /var/log/messages 2>/dev/null"},
}

// package name per manager: apt, dnf/yum, apk, pacman, zypper
var packages = map[string][5]string{
	"docker":  {"docker.io", "docker", "docker", "docker", "docker"},
	"ufw":     {"ufw", "ufw", "ufw", "ufw", "ufw"},
	"ss":      {"iproute2", "iproute", "iproute2", "iproute2", "iproute2"},
	"ip":      {"iproute2", "iproute", "iproute2", "iproute2", "iproute2"},
	"openssl": {"openssl", "openssl", "openssl", "openssl", "openssl"},
	"lsblk":   {"util-linux", "util-linux", "lsblk", "util-linux", "util-linux"},
	"lvs":     {"lvm2", "lvm2", "lvm2", "lvm2", "lvm2"},
}

var managers = []struct{ bin, cmd string }{
	{"apt-get", "apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y "},
	{"dnf", "dnf install -y "}, {"apk", "apk add "}, {"pacman", "pacman -S --noconfirm --needed "},
	{"zypper", "zypper -n install "}, {"yum", "yum install -y "},
}

func installScript(need string) string {
	p, ok := packages[need]
	if !ok {
		return ""
	}
	for i, m := range managers {
		if _, err := exec.LookPath(m.bin); err != nil {
			continue
		}
		if i == 5 {
			i = 1 // yum uses the dnf names
		}
		s := m.cmd + p[i]
		if need == "docker" && hasSystemd() {
			s += " && systemctl enable --now docker"
		}
		return s
	}
	return ""
}

var job struct {
	sync.Mutex
	running   bool
	need, out string
}

var argRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@:/-]{0,127}$`)

func init() { postOnly["tool/run"], postOnly["tool/install"] = true, true }

func toolList(w http.ResponseWriter) {
	have := map[string]bool{}
	can := map[string]bool{}
	for _, t := range tools {
		_, err := exec.LookPath(t.Need)
		have[t.Need] = err == nil
		can[t.Need] = installScript(t.Need) != ""
	}
	job.Lock()
	defer job.Unlock()
	writeJSON(w, 200, map[string]any{"tools": tools, "have": have, "can": can,
		"job": map[string]any{"running": job.running, "need": job.need, "out": job.out}})
}

func toolRun(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Arg string }
	if !decodeBody(w, r, &in) {
		return
	}
	for _, t := range tools {
		if t.ID != in.ID {
			continue
		}
		if t.Arg != "" && !argRe.MatchString(in.Arg) {
			break
		}
		out, err := runCmd(90*time.Second, "sh", "-c", t.sh, "sh", in.Arg)
		if err != nil {
			out += "\n" + err.Error()
		}
		if len(out) > 200000 {
			out = out[len(out)-200000:]
		}
		writeJSON(w, 200, map[string]any{"out": out})
		return
	}
	writeErr(w, 400, "bad_request")
}

func toolInstall(w http.ResponseWriter, r *http.Request) {
	var in struct{ Need string }
	if !decodeBody(w, r, &in) {
		return
	}
	s := installScript(in.Need)
	job.Lock()
	defer job.Unlock()
	if s == "" || job.running {
		writeErr(w, 400, "bad_request")
		return
	}
	job.running, job.need, job.out = true, in.Need, ""
	go func() {
		out, err := runCmd(10*time.Minute, "sh", "-c", s)
		if err != nil {
			out += "\n" + err.Error()
		}
		job.Lock()
		job.running, job.out = false, out
		job.Unlock()
	}()
	writeJSON(w, 200, map[string]any{"ok": true})
}
