//go:build darwin

package input

// New returns the macOS input backend.
func New() Backend { return newDarwinBackend() }
