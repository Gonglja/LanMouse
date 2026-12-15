//go:build windows

package input

// New returns the native Windows input backend.
func New() Backend { return newWindowsBackend() }
