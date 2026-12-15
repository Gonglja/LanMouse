// Package version contains product and protocol version information.
package version

import "runtime"

const (
	Name = "Lan Mouse"
	AppID = "lan-mouse"
	Version = "1.0.0"
	ProtocolMajor = 1
	ProtocolMinor = 8
	DefaultPort = 24800
	MaxPacketSize = 4 * 1024 * 1024
	MaxClipboardChunk = 512 * 1024
	DisplayVersion = Version + " (" + runtime.GOOS + "/" + runtime.GOARCH + ")"
)

const Copyright = "Copyright (c) 2026 Lan Mouse contributors"
