// Command lan-mouse-gui is the native MyGo desktop interface for Lan Mouse.
package main

import (
	"log"

	"github.com/lan-mouse/lan-mouse/internal/gui"
)

func main() {
	if err := gui.Run(); err != nil {
		log.Fatal(err)
	}
}
