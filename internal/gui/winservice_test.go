package gui

import (
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/winservice"
)

func stubWinService(t *testing.T) (*sync.Mutex, *bool, *string, *[]string) {
	t.Helper()
	prevQuery, prevRun := winServiceQuery, winServiceRunElevated
	t.Cleanup(func() {
		winServiceQuery = prevQuery
		winServiceRunElevated = prevRun
	})
	var mu sync.Mutex
	installed := false
	state := "stopped"
	actions := []string{}
	winServiceQuery = func() (bool, string, error) {
		mu.Lock()
		defer mu.Unlock()
		return installed, state, nil
	}
	winServiceRunElevated = func(action string) error {
		mu.Lock()
		defer mu.Unlock()
		actions = append(actions, action)
		switch action {
		case "install", "start":
			installed, state = true, "running"
		case "uninstall":
			installed, state = false, "stopped"
		}
		return nil
	}
	return &mu, &installed, &state, &actions
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached before timeout")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWinHelperStatusAndInstallFlow(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows service UI test")
	}
	prevLang := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prevLang) })

	mu, installed, state, actions := stubWinService(t)
	mu.Lock()
	installedFlag := *installed
	stateVal := *state
	mu.Unlock()
	_ = installedFlag
	_ = stateVal

	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if a.winHelperInstalled.Peek() || a.winHelperStatus.Peek() != "Not installed" {
		t.Fatalf("initial status = %q installed=%v, want Not installed/false", a.winHelperStatus.Peek(), a.winHelperInstalled.Peek())
	}
	a.installWinHelper()
	waitFor(t, func() bool { return !a.winHelperBusy.Peek() && a.winHelperInstalled.Peek() })
	if got := a.winHelperStatus.Peek(); got != "Installed · Running" {
		t.Fatalf("status after install = %q", got)
	}
	if !a.winHelperRunning.Peek() {
		t.Fatal("running flag should be set after install")
	}
	if got := a.notice.Peek(); got != "Lock screen input service installed and started." {
		t.Fatalf("notice after install = %q", got)
	}
	mu.Lock()
	gotActions := append([]string(nil), (*actions)...)
	mu.Unlock()
	if len(gotActions) != 1 || gotActions[0] != "install" {
		t.Fatalf("actions = %v, want [install]", gotActions)
	}

	a.uninstallWinHelper()
	waitFor(t, func() bool { return !a.winHelperBusy.Peek() && !a.winHelperInstalled.Peek() })
	if got := a.winHelperStatus.Peek(); got != "Not installed" {
		t.Fatalf("status after uninstall = %q", got)
	}
	if got := a.notice.Peek(); got != "Lock screen input service uninstalled." {
		t.Fatalf("notice after uninstall = %q", got)
	}
}

func TestWinHelperInstallShowsCancelledElevation(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows service UI test")
	}
	prevLang := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prevLang) })

	prevQuery, prevRun := winServiceQuery, winServiceRunElevated
	t.Cleanup(func() {
		winServiceQuery = prevQuery
		winServiceRunElevated = prevRun
	})
	winServiceQuery = func() (bool, string, error) { return false, "", nil }
	winServiceRunElevated = func(string) error { return winservice.ErrElevationCancelled }

	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	a.installWinHelper()
	waitFor(t, func() bool { return !a.winHelperBusy.Peek() && a.notice.Peek() != "" })
	if got := a.notice.Peek(); got != "Administrator permission is required." {
		t.Fatalf("notice = %q, want administrator permission message", got)
	}
	if a.winHelperInstalled.Peek() {
		t.Fatal("service should remain not installed after cancelled UAC")
	}
}
