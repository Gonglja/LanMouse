//go:build linux

package input

// New returns the Linux synthetic-input backend.
func New() Backend { return newLinuxBackend() }
