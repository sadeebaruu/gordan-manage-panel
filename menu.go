package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	cGreen  = "\033[32m"
	cRed    = "\033[31m"
	cYellow = "\033[33m"
	cBold   = "\033[1m"
	cReset  = "\033[0m"
)

var stdin = bufio.NewReader(os.Stdin)

func ask(prompt string) string {
	fmt.Print(prompt)
	s, _ := stdin.ReadString('\n')
	return strings.TrimSpace(s)
}

func confirm(prompt string) bool {
	a := strings.ToLower(ask(prompt + " [y/N]: "))
	return a == "y" || a == "yes"
}

func sysctl(args ...string) error {
	c := exec.Command("systemctl", args...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	return c.Run()
}

func isActive() bool {
	return exec.Command("systemctl", "is-active", "--quiet", serviceName).Run() == nil
}

func restartIfActive() {
	if isActive() {
		sysctl("restart", serviceName)
	}
}

func runSystemctl(cmd string) {
	if cmd == "status" {
		c := exec.Command("systemctl", "status", serviceName, "--no-pager", "-l")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		c.Run()
		return
	}
	if err := sysctl(cmd, serviceName); err != nil {
		fmt.Println(cRed+"failed:"+cReset, err)
		return
	}
	fmt.Println(cGreen + "done: " + cmd + cReset)
}

func showLogs() {
	c := exec.Command("journalctl", "-u", serviceName, "-n", "100", "--no-pager")
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	c.Run()
}

func publicIP() string {
	cl := &http.Client{Timeout: 4 * time.Second}
	if r, err := cl.Get("https://api.ipify.org"); err == nil {
		defer r.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(r.Body, 64))
		if ip := net.ParseIP(strings.TrimSpace(string(b))); ip != nil {
			return ip.String()
		}
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil {
				return ipn.IP.String()
			}
		}
	}
	return "YOUR-SERVER-IP"
}

func accessURL(c *Config) string {
	scheme := "http"
	if c.TLS {
		scheme = "https"
	}
	p := ""
	if c.BasePath != "" {
		p = c.BasePath + "/"
	}
	return fmt.Sprintf("%s://%s:%d/%s", scheme, publicIP(), c.Port, p)
}

func printCreds(c *Config, pass string) {
	line := strings.Repeat("=", 54)
	fmt.Println(cGreen + line + cReset)
	fmt.Println(cBold + "   Gordan Manage Panel" + cReset)
	fmt.Println(cGreen + line + cReset)
	fmt.Println("Username:   ", c.Username)
	if pass != "" {
		fmt.Println("Password:   ", pass)
	}
	fmt.Println("Port:       ", c.Port)
	fmt.Println("Base path:  ", c.BasePath)
	fmt.Println("Access URL: ", accessURL(c))
	if c.TLS && c.CertFile == "" {
		fmt.Println(cYellow + "Note: HTTPS uses a self-signed certificate, so your browser will show a warning. That's expected." + cReset)
	}
	if pass != "" {
		fmt.Println(cYellow + "IMPORTANT: save these credentials now. The password is not stored in readable form." + cReset)
	}
	fmt.Println(cGreen + line + cReset)
}

func mustLoad() *Config {
	c, err := loadConfig()
	if err != nil {
		fmt.Println(cRed+"Panel is not configured yet:"+cReset, err)
		os.Exit(1)
	}
	return c
}

func cmdPort() {
	if c, err := loadConfig(); err == nil {
		fmt.Println(c.Port)
	}
}

func cmdInit(force bool) {
	if c, err := loadConfig(); err == nil && !force {
		fmt.Println("Already configured. Existing credentials were kept.")
		printCreds(c, "")
		return
	}
	c, pass := newConfig()
	if err := saveConfig(c); err != nil {
		fmt.Println(cRed+"cannot save config:"+cReset, err)
		os.Exit(1)
	}
	printCreds(c, pass)
}

func cmdInfo() {
	c := mustLoad()
	st := cRed + "stopped" + cReset
	if isActive() {
		st = cGreen + "running" + cReset
	}
	fmt.Println("Status:", st)
	printCreds(c, "")
	fmt.Println("(Forgot the password? choose \"Reset username & password\" in the menu.)")
}

func cmdReset(user, pass string) {
	c := mustLoad()
	if user == "" {
		user = randStr(10)
	}
	if pass == "" {
		pass = randStr(14)
	}
	c.Username = user
	c.setPassword(pass)
	if err := saveConfig(c); err != nil {
		fmt.Println(cRed+"cannot save config:"+cReset, err)
		return
	}
	restartIfActive()
	fmt.Println(cGreen + "Username and password were reset." + cReset)
	printCreds(c, pass)
}

func openFirewall(port int) {
	if _, err := exec.LookPath("ufw"); err != nil {
		return
	}
	if out, _ := exec.Command("ufw", "status").Output(); strings.Contains(string(out), "Status: active") {
		exec.Command("ufw", "allow", fmt.Sprintf("%d/tcp", port)).Run()
		fmt.Printf("ufw: allowed %d/tcp\n", port)
	}
}

var pathRe = regexp.MustCompile(`^[A-Za-z0-9_-]{6,64}$`)

func menuResetUser() {
	u := ask("New username (empty = random): ")
	if u != "" && !userRe.MatchString(u) {
		fmt.Println(cRed + "Username must be 3-32 characters: letters, digits, . _ -" + cReset)
		return
	}
	p := ask("New password (empty = random, min 8): ")
	if p != "" && len(p) < 8 {
		fmt.Println(cRed + "Password is too short." + cReset)
		return
	}
	cmdReset(u, p)
}

func menuBasePath() {
	c := mustLoad()
	v := ask("New base path (empty = random): ")
	if v == "" {
		v = randFrom(lowerNum, 16)
	}
	if !pathRe.MatchString(v) {
		fmt.Println(cRed + "Use 6-64 characters: letters, digits, - _" + cReset)
		return
	}
	c.BasePath = v
	saveConfig(c)
	restartIfActive()
	fmt.Println(cGreen + "Base path updated." + cReset)
	printCreds(c, "")
}

func menuPort() {
	c := mustLoad()
	v := ask(fmt.Sprintf("New port (1024-65535, current %d): ", c.Port))
	p, err := strconv.Atoi(v)
	if err != nil || p < 1024 || p > 65535 {
		fmt.Println(cRed + "Invalid port." + cReset)
		return
	}
	if p != c.Port && !portFree(p) {
		fmt.Println(cRed + "That port is already in use." + cReset)
		return
	}
	c.Port = p
	saveConfig(c)
	openFirewall(p)
	restartIfActive()
	fmt.Println(cGreen + "Port updated." + cReset)
	printCreds(c, "")
}

func menuSSL() {
	c := mustLoad()
	fmt.Println("  1. HTTPS with a self-signed certificate (default)")
	fmt.Println("  2. HTTPS with my own certificate files")
	fmt.Println("  3. Plain HTTP (not recommended: passwords travel unencrypted)")
	switch ask("Choose [1-3]: ") {
	case "1":
		c.TLS, c.CertFile, c.KeyFile = true, "", ""
	case "2":
		crt, key := ask("Path to certificate (fullchain.pem): "), ask("Path to private key: ")
		if !fileExists(crt) || !fileExists(key) {
			fmt.Println(cRed + "File not found." + cReset)
			return
		}
		c.TLS, c.CertFile, c.KeyFile = true, crt, key
	case "3":
		if !confirm("Really disable HTTPS?") {
			return
		}
		c.TLS = false
	default:
		return
	}
	saveConfig(c)
	restartIfActive()
	fmt.Println(cGreen + "SSL settings updated." + cReset)
	printCreds(c, "")
}

func menuTerminal() {
	c := mustLoad()
	c.NoTerminal = !c.NoTerminal
	saveConfig(c)
	restartIfActive()
	if c.NoTerminal {
		fmt.Println(cYellow + "Web terminal is now OFF." + cReset)
	} else {
		fmt.Println(cGreen + "Web terminal is now ON." + cReset)
	}
}

func menuTelegram() {
	c := mustLoad()
	state := "not set"
	if c.TgToken != "" {
		state = "token " + tokenHint(c.TgToken)
	}
	admin := "not set"
	if c.TgAdmin != 0 {
		admin = strconv.FormatInt(c.TgAdmin, 10)
	}
	fmt.Println("Telegram bot:", state, "| admin chat id:", admin)
	fmt.Println("  1. Set bot token")
	fmt.Println("  2. Set admin chat id")
	fmt.Println("  3. Remove token and admin (disable the bot)")
	switch ask("Choose [1-3]: ") {
	case "1":
		v := ask("Bot token from @BotFather: ")
		if !tokenRe.MatchString(v) {
			fmt.Println(cRed + "That doesn't look like a bot token." + cReset)
			return
		}
		c.TgToken = v
	case "2":
		v, err := strconv.ParseInt(ask("Admin chat id (a number): "), 10, 64)
		if err != nil {
			fmt.Println(cRed + "Chat id must be a number." + cReset)
			return
		}
		c.TgAdmin = v
	case "3":
		c.TgToken, c.TgAdmin = "", 0
	default:
		return
	}
	saveConfig(c)
	restartIfActive()
	fmt.Println(cGreen + "Telegram settings saved and the panel restarted." + cReset)
}

func doUpdate() {
	fmt.Println("Updating from github.com/" + repoSlug + " ...")
	c := exec.Command("bash", "-c", fmt.Sprintf("curl -fsSL https://raw.githubusercontent.com/%s/main/install.sh | bash", repoSlug))
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		fmt.Println(cRed+"Update failed:"+cReset, err)
	}
}

func doUninstall() {
	if !confirm("Remove Gordan Manage Panel from this server?") {
		return
	}
	removeData := confirm("Also delete settings and share links (" + configDir() + ")?")
	sysctl("stop", serviceName)
	sysctl("disable", serviceName)
	os.Remove("/etc/systemd/system/" + serviceName + ".service")
	sysctl("daemon-reload")
	if removeData {
		os.RemoveAll(configDir())
	}
	os.RemoveAll("/opt/gordan-manage")
	if exe, err := os.Executable(); err == nil {
		os.Remove(exe)
	}
	fmt.Println(cGreen + "Gordan Manage Panel was removed." + cReset)
	os.Exit(0)
}

func runMenu() {
	for {
		status := cRed + "stopped" + cReset
		if isActive() {
			status = cGreen + "running" + cReset
		}
		port := "-"
		if c, err := loadConfig(); err == nil {
			port = strconv.Itoa(c.Port)
		}
		fmt.Println()
		fmt.Println(cGreen + "Gordan Manage Panel " + Version + cReset + "   status: " + status + "   port: " + port)
		fmt.Println(strings.Repeat("-", 60))
		fmt.Println("  0. Exit")
		fmt.Println("  1. Show panel info (address, port)")
		fmt.Println("  2. Reset username & password")
		fmt.Println("  3. Reset web base path")
		fmt.Println("  4. Change port")
		fmt.Println("  5. SSL / HTTPS settings")
		fmt.Println("  6. Web terminal on/off")
		fmt.Println("  7. Telegram bot (token, admin id, disable)")
		fmt.Println(strings.Repeat("-", 60))
		fmt.Println("  8. Start        9. Stop       10. Restart")
		fmt.Println(" 11. Service status             12. Logs")
		fmt.Println(" 13. Enable autostart           14. Disable autostart")
		fmt.Println(strings.Repeat("-", 60))
		fmt.Println(" 15. Update panel               16. Uninstall panel")
		fmt.Println()
		switch ask("Choose [0-16]: ") {
		case "0", "q", "exit":
			return
		case "1":
			cmdInfo()
		case "2":
			menuResetUser()
		case "3":
			menuBasePath()
		case "4":
			menuPort()
		case "5":
			menuSSL()
		case "6":
			menuTerminal()
		case "7":
			menuTelegram()
		case "8":
			runSystemctl("start")
		case "9":
			runSystemctl("stop")
		case "10":
			runSystemctl("restart")
		case "11":
			runSystemctl("status")
		case "12":
			showLogs()
		case "13":
			sysctl("enable", serviceName)
		case "14":
			sysctl("disable", serviceName)
		case "15":
			doUpdate()
		case "16":
			doUninstall()
		default:
			fmt.Println(cYellow + "Please choose a number from the menu." + cReset)
		}
	}
}
