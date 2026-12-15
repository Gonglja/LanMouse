// Command lan-mouse-gui is the native MyGo desktop interface for Lan Mouse.
package main

import (
	"log"
	"os"

	"github.com/lan-mouse/lan-mouse/internal/autostart"
	"github.com/lan-mouse/lan-mouse/internal/gui"
)

func main() {
	autoStart := false
	for _, arg := range os.Args[1:] {
		if arg == autostart.ArgAutoStart {
			autoStart = true
			break
		}
	}
	if err := gui.Run(autoStart); err != nil {
		log.Fatal(err)
	}
}
