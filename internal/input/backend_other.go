//go:build !windows && !linux && !darwin

package input

// New returns the best available input backend for the current platform.
func New() Backend { return NewNoop() }
