// Command lan-mouse-core is the protocol-compatible server/client core.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/lan-mouse/lan-mouse/app"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/version"
)

func main() {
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
