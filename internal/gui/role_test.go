package gui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	coreapp "github.com/Gonglja/LanMouse/app"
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
	if err := tt.Click("Client settings"); err != nil {
		t.Fatalf("click client settings: %v", err)
	}
	cs := joined(tt)
	if !strings.Contains(cs, "Client & network") || strings.Contains(cs, "Server & network") {
		t.Fatalf("client settings content wrong: %s", cs)
	}
	if strings.Contains(cs, "Horizontal scroll scale") {
		t.Fatalf("client advanced settings should start collapsed: %s", cs)
	}
	if err := tt.Click("Advanced settings"); err != nil {
		t.Fatalf("expand client advanced settings: %v", err)
	}
	cs = joined(tt)
	if !strings.Contains(cs, "Horizontal scroll scale") || strings.Contains(cs, "Protocol") {
		t.Fatalf("client advanced settings content wrong: %s", cs)
	}
	if err := tt.Click("Server"); err != nil {
		t.Fatalf("click server tab: %v", err)
	}
	serverAgain := joined(tt)
	if !strings.Contains(serverAgain, "Core status") || !strings.Contains(serverAgain, "Start") {
		t.Fatalf("server view not restored: %s", serverAgain)
	}
	if err := tt.Click("Server settings"); err != nil {
		t.Fatalf("click server settings: %v", err)
	}
	ss := joined(tt)
	if !strings.Contains(ss, "Server & network") || strings.Contains(ss, "Client & network") {
		t.Fatalf("server settings content wrong: %s", ss)
	}
	ss = joined(tt)
	if !strings.Contains(ss, "Protocol") || strings.Contains(ss, "Horizontal scroll scale") {
		t.Fatalf("server advanced settings content wrong: %s", ss)
	}
}

func TestServerOverviewHidesDetailPathsByDefault(t *testing.T) {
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
	if strings.Contains(texts, "Settings file") {
		t.Fatalf("overview should hide settings file by default: %s", texts)
	}
	if !strings.Contains(texts, "More info") {
		t.Fatalf("overview more info trigger missing: %s", texts)
	}
	if err := tt.Click("More info"); err != nil {
		t.Fatalf("expand more info: %v", err)
	}
	if !strings.Contains(joined(tt), "Settings file") {
		t.Fatalf("expanded overview missing settings file: %s", joined(tt))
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

func TestConfigPagesShareSaveButton(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 1200)
	check := func(page string) {
		t.Helper()
		texts := joined(tt)
		if !strings.Contains(texts, "Save settings") {
			t.Fatalf("%s missing unified save button: %s", page, texts)
		}
		for _, old := range []string{"Apply layout", "Apply language", "Save hotkey"} {
			if strings.Contains(texts, old) {
				t.Fatalf("%s still shows old button %q: %s", page, old, texts)
			}
		}
	}
	for _, page := range []string{"Computers", "Screen layout", "Hotkeys", "Server settings"} {
		if err := tt.Click(page); err != nil {
			t.Fatalf("click %s: %v", page, err)
		}
		check(page)
	}
	if err := tt.Click("Client"); err != nil {
		t.Fatalf("click Client tab: %v", err)
	}
	if err := tt.Click("Client settings"); err != nil {
		t.Fatalf("click Client settings: %v", err)
	}
	check("Client settings")
}
