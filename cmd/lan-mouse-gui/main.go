// Command lan-mouse-gui is the native MyGo desktop interface for Lan Mouse.
package main

import (
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/lan-mouse/lan-mouse/internal/autostart"
	"github.com/lan-mouse/lan-mouse/internal/gui"
	"github.com/lan-mouse/lan-mouse/internal/updater"
)

func main() {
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
