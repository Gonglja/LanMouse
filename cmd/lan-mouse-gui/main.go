// Command lan-mouse-gui is the native MyGo desktop interface for Lan Mouse.
package main

import (
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/lan-mouse/lan-mouse/internal/autostart"
	"github.com/lan-mouse/lan-mouse/internal/gui"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/updater"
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
	autoStart := false
	applyUpdate := ""
	fromVersion := ""
	installDir := ""
	waitPID := 0
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch args[i] {
		case autostart.ArgAutoStart:
			autoStart = true
		case updater.ApplyUpdateFlag:
			applyUpdate = next()
		case updater.FromVersionFlag:
			fromVersion = next()
		case updater.InstallDirFlag:
			installDir = next()
		case updater.WaitPIDFlag:
			waitPID, _ = strconv.Atoi(next())
		}
	}
	if applyUpdate != "" {
		if installDir == "" {
			installDir, _ = updater.InstallDir()
		}
		if err := updater.RunApplyUpdate(applyUpdate, waitPID, installDir, fromVersion); err != nil {
			fmt.Fprintf(os.Stderr, "lan-mouse-gui: update failed: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if err := gui.Run(autoStart); err != nil {
		log.Fatal(err)
	}
}

func runServiceCommand(args []string) {
	if len(args) == 0 {
		os.Exit(2)
	}
	var err error
	switch args[0] {
	case "install":
		err = winservice.Install()
	case "uninstall":
		err = winservice.Uninstall()
	case "start":
		err = winservice.Start()
	case "stop":
		err = winservice.Stop()
	case "status":
		_, err = winservice.Status()
	default:
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
