package gui

import _ "embed"

// The icon assets are rendered by tools/icon (go run ./tools/icon); edit the
// geometry there and regenerate rather than changing these PNGs by hand.

//go:embed assets/icon.png
var appIconPNG []byte

//go:embed assets/tray.png
var trayIconPNGData []byte

// trayIconPNG returns the tray icon as PNG bytes.
func trayIconPNG() []byte { return trayIconPNGData }
