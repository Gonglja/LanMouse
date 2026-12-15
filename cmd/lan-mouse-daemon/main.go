// Command lan-mouse-daemon supervises the core process using the local IPC protocol.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/ipc"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/version"
)

type daemon struct {
	mu sync.Mutex
	cmd *exec.Cmd
	configFile string
	logFile string
	log *logging.Logger
}

func main() {
	foreground := flag.Bool("f", false, "run in the foreground")
	flag.BoolVar(foreground, "foreground", false, "run in the foreground")
	showVersion := flag.Bool("version", false, "display version information")
	flag.Parse()
	if *showVersion { fmt.Printf("%s daemon v%s\n", version.Name, version.Version); return }
	m, err := config.Open(""); if err != nil { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
	logPath := m.Values.GetDefaulted(config.KeyDaemonLogFile)
	log := logging.New(m.Values.GetDefaulted(config.KeyDaemonLogLevel), logPath)
	defer log.Close()
	d := &daemon{configFile: m.Values.Get(config.KeyDaemonConfigFile), logFile: logPath, log: log}
	srv := ipc.NewServer("lan-mouse-daemon", func(command, args string) string {
		switch command {
		case "logLevel": log.SetLevel(args); return "ok"
		case "configFile": d.mu.Lock(); d.configFile = args; d.mu.Unlock(); return "ok"
		case "start": if err := d.start(); err != nil { return "error=" + err.Error() }; return "ok"
		case "stop": d.stop(); return "ok"
		case "logPath": return "logPath=" + d.logFile
		case "clearSettings":
			_ = m.Values.Save()
			return "ok"
		}
		return "error=unknown command"
	})
	if err := srv.Listen(); err != nil { log.Error("daemon ipc listen failed", "error", err); os.Exit(1) }
	log.Info("daemon is running", "log", logPath)
	if d.configFile != "" { _ = d.start() }
	if !*foreground { log.Debug("running under a service manager; use -f for foreground output") }
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	d.stop()
	log.Info("daemon stopping")
}

func (d *daemon) start() error {
	d.mu.Lock(); defer d.mu.Unlock()
	if d.cmd != nil && d.cmd.Process != nil { return nil }
	if d.configFile == "" { return fmt.Errorf("no config file set") }
	m, err := config.Open(d.configFile); if err != nil { return err }
	mode := "client"; if m.Values.IntDefaulted(config.KeyCoreMode) == 2 { mode = "server" }
	exe, err := os.Executable(); if err != nil { return err }
	core := filepath.Join(filepath.Dir(exe), "lan-mouse-core")
	cmd := exec.Command(core, mode, "--settings", d.configFile)
	cmd.Stdout = os.Stdout; cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil { return err }
	d.cmd = cmd
	d.log.Info("core process started", "pid", cmd.Process.Pid, "mode", mode)
	go func(){ _ = cmd.Wait(); d.mu.Lock(); if d.cmd == cmd { d.cmd = nil }; d.mu.Unlock() }()
	return nil
}

func (d *daemon) stop() {
	d.mu.Lock(); defer d.mu.Unlock()
	if d.cmd == nil || d.cmd.Process == nil { return }
	if c, err := ipc.Dial("lan-mouse-core", version.Version+"+go"); err == nil { _, _ = c.Send("stop"); c.Close() }
	_ = d.cmd.Process.Kill()
	d.cmd = nil
}

var _ = strings.TrimSpace
var _ = time.Second
