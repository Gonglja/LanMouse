//go:build !windows

package winservice

import "errors"

// ServiceName is only meaningful on Windows.
const ServiceName = "LanMouseInput"

var errUnsupported = errors.New("Windows input helper service is only available on Windows")

// Install is unavailable outside Windows.
func Install() error { return errUnsupported }

// Uninstall is unavailable outside Windows.
func Uninstall() error { return errUnsupported }

// Start is unavailable outside Windows.
func Start() error { return errUnsupported }

// Stop is unavailable outside Windows.
func Stop() error { return errUnsupported }

// QueryStatus is unavailable outside Windows.
func QueryStatus() (bool, string, error) { return false, "", nil }

// Status is unavailable outside Windows.
func Status() (string, error) { return "", errUnsupported }

// RunElevatedServiceCommand is unavailable outside Windows.
func RunElevatedServiceCommand(string) error { return errUnsupported }

// RunService is unavailable outside Windows.
func RunService() error { return errUnsupported }
