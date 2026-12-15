//go:build windows

package autostart

import (
	"errors"
	"strings"
	"testing"
)

func TestWindowsEnableDisableEnabled(t *testing.T) {
	oldExe, oldRun := executable, runCommand
	defer func() { executable, runCommand = oldExe, oldRun }()

	executable = func() (string, error) { return `C:\Apps\lan-mouse-gui.exe`, nil }
	var calls [][]string
	runCommand = func(name string, args ...string) (string, error) {
		calls = append(calls, append([]string{name}, args...))
		if len(args) > 0 && args[0] == "query" {
			return "ERROR: The system was unable to find the specified registry key or value.", errors.New("exit status 1")
		}
		return "ok", nil
	}
	if on, err := Enabled(); err != nil || on {
		t.Fatalf("Enabled = %v, %v; want false, nil", on, err)
	}
	runCommand = func(name string, args ...string) (string, error) {
		calls = append(calls, append([]string{name}, args...))
		return entryName + "    REG_SZ    " + CommandLine(`C:\Apps\lan-mouse-gui.exe`), nil
	}
	if err := Enable(); err != nil {
		t.Fatal(err)
	}
	if on, err := Enabled(); err != nil || !on {
		t.Fatalf("Enabled = %v, %v; want true, nil", on, err)
	}
	if err := Disable(); err != nil {
		t.Fatal(err)
	}
	foundAdd := false
	for _, call := range calls {
		joined := strings.Join(call, " ")
		if strings.Contains(joined, "reg.exe add") && strings.Contains(joined, runKey) && strings.Contains(joined, entryName) && strings.Contains(joined, "--autostart") {
			foundAdd = true
		}
	}
	if !foundAdd {
		t.Fatalf("registry add not invoked with expected arguments: %v", calls)
	}
}

func TestWindowsDisableIgnoresMissingValue(t *testing.T) {
	oldRun := runCommand
	defer func() { runCommand = oldRun }()
	runCommand = func(name string, args ...string) (string, error) {
		return "ERROR: The system was unable to find the specified registry key or value.", errors.New("exit status 1")
	}
	if err := Disable(); err != nil {
		t.Fatalf("Disable on missing value returned %v", err)
	}
}
