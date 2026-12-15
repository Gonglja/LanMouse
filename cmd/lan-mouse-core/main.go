// Command lan-mouse-core is the protocol-compatible server/client core.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/lan-mouse/lan-mouse/app"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/version"
	"github.com/lan-mouse/lan-mouse/internal/winservice"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--service":
			if err := winservice.RunService(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "--input-helper":
			if err := input.RunWindowsInputHelper(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "service":
			runServiceCommand(os.Args[2:])
			return
		}
	}
	fs := flag.NewFlagSet("lan-mouse-core", flag.ContinueOnError)
	settings := fs.String("settings", "", "override configuration file")
	fs.StringVar(settings, "s", "", "override configuration file")
	showVersion := fs.Bool("version", false, "display version information")
	fs.BoolVar(showVersion, "v", false, "display version information")
	multi := fs.Bool("new-instance", false, "skip the single-instance check")
	port := fs.Int("port", 0, "override TCP port (default: core/port from settings, else 24800)")
	host := fs.String("server", "", "override client remote host")
	fs.Usage = func() { fmt.Fprintf(os.Stderr, "%s: %s\nusage: lan-mouse-core [server|client] [options]\n", version.Name, version.DisplayVersion); fs.PrintDefaults() }
	if len(os.Args) == 1 { fs.Usage(); return }
	args := os.Args[1:]
	modeArg := ""
	if len(args) > 0 && (args[0] == "server" || args[0] == "client") { modeArg = args[0]; args = args[1:] }
	if err := fs.Parse(args); err != nil { os.Exit(2) }
	if *showVersion { fmt.Printf("%s v%s protocol v%d.%d\n%s\n", version.Name, version.Version, version.ProtocolMajor, version.ProtocolMinor, version.Copyright); return }
	if modeArg == "" { fs.Usage(); return }
	log := logging.New("info", "")
	core, err := app.Start(app.Options{Mode: app.Mode(modeArg), Port: *port, Host: *host, SettingsFile: *settings, MultiInstance: *multi, Log: log})
	if err != nil { log.Error("core start failed", "error", err); os.Exit(1) }
	defer core.Stop()
	ch := make(chan os.Signal, 1); signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	log.Info("shutting down")
}

func runServiceCommand(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: lan-mouse-core service [install|uninstall|start|stop|status]")
		os.Exit(2)
	}
	switch args[0] {
	case "install":
		if err := winservice.Install(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("input helper service installed and started")
	case "uninstall":
		if err := winservice.Uninstall(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("input helper service removed")
	case "start":
		if err := winservice.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("input helper service started")
	case "stop":
		if err := winservice.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("input helper service stopped")
	case "status":
		st, err := winservice.Status()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(st)
	default:
		fmt.Fprintf(os.Stderr, "unknown service command %q\nusage: lan-mouse-core service [install|uninstall|start|stop|status]\n", args[0])
		os.Exit(2)
	}
}
