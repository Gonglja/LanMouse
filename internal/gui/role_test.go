package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreapp "github.com/Gonglja/LanMouse/app"
	"github.com/Gonglja/LanMouse/internal/config"
	"github.com/egoist/mygo/ui"
)

func joined(tt *ui.Tester) string { return strings.Join(tt.Texts(), " | ") }

// TestRoleTabsFitInsideFrame keeps the segmented control's segments inside
// its frame and equal in width, whatever the language or label length.
func TestRoleTabsFitInsideFrame(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 760)
	frame, ok := tt.Find("Role")
	if !ok {
		t.Fatal("role switch frame not found")
	}
	server, ok := tt.Find("Server")
	if !ok {
		t.Fatal("server tab not found")
	}
	client, ok := tt.Find("Client")
	if !ok {
		t.Fatal("client tab not found")
	}
	for name, r := range map[string]ui.Rect{"Server": server, "Client": client} {
		if r.X < frame.X-0.5 || r.Y < frame.Y-0.5 || r.X+r.W > frame.X+frame.W+0.5 || r.Y+r.H > frame.Y+frame.H+0.5 {
			t.Errorf("%s tab %+v escapes role switch frame %+v", name, r, frame)
		}
	}
	if d := server.W - client.W; d > 1 || d < -1 {
		t.Errorf("tabs not equal width: server %.1f, client %.1f", server.W, client.W)
	}
	if server.X+server.W > client.X {
		t.Errorf("tabs overlap: server %+v, client %+v", server, client)
	}
}

func TestRoleTabSeparation(t *testing.T) {
	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 760)
	serverTexts := joined(tt)
	if !strings.Contains(serverTexts, "Core status") || !strings.Contains(serverTexts, "Start") {
		t.Fatalf("default server view not shown: %s", serverTexts)
	}
	if strings.Contains(serverTexts, "Client & network") || strings.Contains(serverTexts, "Client settings") {
		t.Fatalf("server view shows client content: %s", serverTexts)
	}
	if err := tt.Click("Client"); err != nil {
		t.Fatalf("click client tab: %v", err)
	}
	clientTexts := joined(tt)
	if !strings.Contains(clientTexts, "Connection status") || !strings.Contains(clientTexts, "Start") {
		t.Fatalf("client view not shown: %s", clientTexts)
	}
	if strings.Contains(clientTexts, "Connected clients") || strings.Contains(clientTexts, "Server settings") || strings.Contains(clientTexts, "Server & network") {
		t.Fatalf("client view shows server content: %s", clientTexts)
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click client settings: %v", err)
	}
	cs := joined(tt)
	if !strings.Contains(cs, "Client & network") || strings.Contains(cs, "Server & network") {
		t.Fatalf("client settings content wrong: %s", cs)
	}
	if !strings.Contains(cs, "Horizontal scroll scale") || strings.Contains(cs, "Protocol") {
		t.Fatalf("client settings content wrong: %s", cs)
	}
	if strings.Contains(cs, "Advanced settings") {
		t.Fatalf("client settings should show all settings directly: %s", cs)
	}
	if err := tt.Click("Server"); err != nil {
		t.Fatalf("click server tab: %v", err)
	}
	serverAgain := joined(tt)
	if !strings.Contains(serverAgain, "Core status") || !strings.Contains(serverAgain, "Start") {
		t.Fatalf("server view not restored: %s", serverAgain)
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click server settings: %v", err)
	}
	ss := joined(tt)
	if !strings.Contains(ss, "Server & network") || strings.Contains(ss, "Client & network") {
		t.Fatalf("server settings content wrong: %s", ss)
	}
	if !strings.Contains(ss, "Protocol") || strings.Contains(ss, "Horizontal scroll scale") {
		t.Fatalf("server settings content wrong: %s", ss)
	}
	if strings.Contains(ss, "Advanced settings") {
		t.Fatalf("server settings should show all settings directly: %s", ss)
	}
}

func TestServerOverviewShowsPathsDirectly(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 760)
	texts := joined(tt)
	if !strings.Contains(texts, "Core status") || !strings.Contains(texts, "Network") {
		t.Fatalf("server overview cards missing: %s", texts)
	}
	// The redesigned overview shows the file paths directly, each with an
	// Open shortcut, instead of hiding them behind a collapsible section.
	if !strings.Contains(texts, "Settings file") || !strings.Contains(texts, "Server config") {
		t.Fatalf("overview should show file paths directly: %s", texts)
	}
	if !strings.Contains(texts, "Open") {
		t.Fatalf("overview paths should offer an Open shortcut: %s", texts)
	}
	if strings.Contains(texts, "More info") {
		t.Fatalf("overview should no longer use a More info collapsible: %s", texts)
	}
}

func TestRoleSwitchKeepsRunningCore(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a running server core without opening sockets.
	a.mu.Lock()
	a.core = &coreapp.Core{}
	a.runMode = "server"
	a.mu.Unlock()
	a.role.Set("server")

	a.setRole("client")
	if !a.coreRunning() {
		t.Fatal("switching the role tab stopped the running core")
	}
	if a.busy.Load() {
		t.Fatal("switching the role tab triggered a stop")
	}
	if a.role.Peek() != "client" {
		t.Fatalf("role = %q, want client", a.role.Peek())
	}
	a.mu.Lock()
	rm := a.runMode
	a.mu.Unlock()
	if rm != "server" {
		t.Fatalf("running mode = %q, want server", rm)
	}
	a.stopCore()
}

func TestOverviewFollowsSelectedRole(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.core = &coreapp.Core{Mode: coreapp.ModeServer}
	a.runMode = "server"
	a.mu.Unlock()
	a.role.Set("server")
	a.applySnapshot(a.computeSnapshot())

	tt := ui.NewTester(a.view, 1100, 760)
	if texts := joined(tt); !strings.Contains(texts, "Server running") {
		t.Fatalf("server overview missing running status: %s", texts)
	}
	if err := tt.Click("Client"); err != nil {
		t.Fatalf("click client tab: %v", err)
	}
	a.refreshSnapshot()
	a.snapMu.Lock()
	snap := a.snap
	a.snapMu.Unlock()
	a.applySnapshot(snap)
	texts := joined(tt)
	if !strings.Contains(texts, "Connection status") || strings.Contains(texts, "Server running") {
		t.Fatalf("client overview shows wrong role state: %s", texts)
	}
	if !strings.Contains(texts, "Stopped") {
		t.Fatalf("client overview should show stopped state: %s", texts)
	}
	if !a.coreActive.Get() {
		t.Fatal("background server core should keep Stop available from the client tab")
	}
	a.stopCore()
}

func TestClientScrollScaleAutoSave(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	file := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	a.xScale.Set("1.5")
	a.yScale.Set("2")
	a.autoSave()
	a.autoSave()
	m, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Values.GetDefaulted(config.KeyClientXScrollScale); got != "1.5" {
		t.Fatalf("saved horizontal scroll scale = %q, want 1.5", got)
	}
	if got := m.Values.GetDefaulted(config.KeyClientYScrollScale); got != "2" {
		t.Fatalf("saved vertical scroll scale = %q, want 2", got)
	}
}

func TestAutoSaveFailureKeepsUnsavedState(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	file := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	baseline := a.savedSettingsFP
	a.port.Set("not-a-port")
	a.autoSave()
	a.autoSave()
	if a.savedSettingsFP != baseline {
		t.Fatal("failed auto-save marked the invalid settings as saved")
	}
	if a.failedSettingsFP == "" {
		t.Fatal("failed auto-save did not record the rejected state")
	}
	a.port.Set("25002")
	a.autoSave()
	a.autoSave()
	m, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Values.Get(config.KeyCorePort); got != "25002" {
		t.Fatalf("saved port after fixing the value = %q, want 25002", got)
	}
	if a.failedSettingsFP != "" || a.savedSettingsFP == baseline {
		t.Fatal("successful auto-save did not advance the saved fingerprint")
	}
}

func TestSettingsAutoSaveOnChange(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	settingsFile := t.TempDir() + "/settings.yaml"
	a, err := New(settingsFile)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 1200)
	// The unified save button is gone: changes save themselves.
	if strings.Contains(joined(tt), "Save settings") {
		t.Fatalf("config pages should not show a save button anymore: %s", joined(tt))
	}
	// The hotkey editor keeps an explicit submit of its own.
	if err := tt.Click("Hotkeys"); err != nil {
		t.Fatalf("click Hotkeys: %v", err)
	}
	if !strings.Contains(joined(tt), "Save hotkey") {
		t.Fatalf("hotkey editor should keep its own submit button: %s", joined(tt))
	}
	// Change a signal and let the poll-driven auto-save persist it without
	// pressing anything.
	a.computerName.Set("renamed-box")
	a.autoSave()
	a.autoSave()
	deadline := time.Now().Add(3 * time.Second)
	for {
		data, err := os.ReadFile(settingsFile)
		if err == nil && strings.Contains(string(data), "renamed-box") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("edited computer name was never saved: %s", string(data))
		}
		time.Sleep(50 * time.Millisecond)
	}
}
