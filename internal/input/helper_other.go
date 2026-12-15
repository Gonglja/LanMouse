//go:build !windows

package input

// RunWindowsInputHelper is only implemented on Windows.
func RunWindowsInputHelper() error { return ErrUnsupported }
