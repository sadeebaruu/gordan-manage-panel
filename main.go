package main

import (
	"fmt"
	"os"
)

// repoSlug is where "gordan-manage update" downloads install.sh from.
// install.sh overrides it at build time with -ldflags "-X main.repoSlug=OWNER/REPO".
var repoSlug = "sadeebaruu/gordan-manage-panel"

const serviceName = "gordan-manage"

func usage() {
	fmt.Print(`Gordan Manage Panel ` + Version + `

Usage: gordan-manage [command]

  (no command)   open the interactive menu
  info           show panel address and settings
  reset          generate a new random username and password
  start|stop|restart|status
  log            show recent panel logs
  update         update to the latest version
  uninstall      remove the panel
  version        print version
`)
}

func main() {
	cmd := "menu"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve":
		serve()
	case "menu":
		requireRoot()
		runMenu()
	case "init":
		cmdInit(len(os.Args) > 2 && os.Args[2] == "--force")
	case "port":
		cmdPort()
	case "info":
		requireRoot()
		cmdInfo()
	case "reset":
		requireRoot()
		cmdReset("", "")
	case "start", "stop", "restart", "status":
		requireRoot()
		runSystemctl(cmd)
	case "log", "logs":
		requireRoot()
		showLogs()
	case "update":
		requireRoot()
		doUpdate()
	case "uninstall":
		requireRoot()
		doUninstall()
	case "version", "-v", "--version":
		fmt.Println("Gordan Manage Panel", Version)
	default:
		usage()
	}
}

func requireRoot() {
	if os.Geteuid() != 0 && os.Getenv("GORDAN_DIR") == "" {
		fmt.Println("Please run as root:  sudo gordan-manage")
		os.Exit(1)
	}
}
