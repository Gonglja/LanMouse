// Package version contains product and protocol version information.
package version

import "runtime"

// Version is the product version. Release builds override it at link time
// with -ldflags "-X github.com/lan-mouse/lan-mouse/internal/version.Version=<v>".
var Version = "1.0.0"

// DisplayVersion is the version banner shown by the CLI tools.
var DisplayVersion = Version + " (" + runtime.GOOS + "/" + runtime.GOARCH + ")"

const (
	Name              = "Lan Mouse"
	AppID             = "lan-mouse"
	ProtocolMajor     = 1
	ProtocolMinor     = 8
	DefaultPort       = 24800
	MaxPacketSize     = 4 * 1024 * 1024
	MaxClipboardChunk = 512 * 1024
)

const Copyright = "Copyright (c) 2026 Lan Mouse contributors"
