// Command lan-mouse is the interactive command line companion for the core.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/lan-mouse/lan-mouse/app"
	"github.com/lan-mouse/lan-mouse/internal/ipc"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/version"
)

func main() {
	mode := flag.String("mode", "", "server or client")
	host := flag.String("server", "", "client remote host")
	port := flag.Int("port", 0, "TCP port (default: core/port from settings, else 24800)")
	settings := flag.String("settings", "", "configuration file")
	versionFlag := flag.Bool("version", false, "show version")
	flag.Parse()
	if *versionFlag {
		fmt.Printf("%s\n", version.DisplayVersion)
		return
	}
	switch *mode {
	case "server", "client":
		runCore(*mode, *host, *port, *settings)
	case "":
		if c, err := ipc.Dial("lan-mouse-core", version.Version+"+go"); err == nil {
			defer c.Close()
			resp, _ := c.Send("status")
			fmt.Println(strings.TrimPrefix(resp, "status="))
			return
		}
		fmt.Println("Lan Mouse is not running")
	case "status":
		c, err := ipc.Dial("lan-mouse-core", version.Version+"+go")
		if err != nil {
			fmt.Println("not running")
			return
		}
		defer c.Close()
		resp, _ := c.Send("status")
		fmt.Println(strings.TrimPrefix(resp, "status="))
	default:
		fmt.Fprintf(os.Stderr, "unknown mode %q (use server or client)\n", *mode)
		os.Exit(2)
	}
}

// runCore starts the core in-process with optional host/port overrides.
func runCore(mode, host string, port int, settings string) {
	log := logging.New("info", "")
	core, err := app.Start(app.Options{
		Mode: app.Mode(mode), Port: port, Host: host, SettingsFile: settings, Log: log,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "core start failed:", err)
		os.Exit(1)
	}
	log.Info("core started", "mode", mode, "port", core.Manager.Values.GetDefaulted("core/port"))
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	core.Stop()
}
