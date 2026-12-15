package gui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func joined(tt *ui.Tester) string { return strings.Join(tt.Texts(), " | ") }

func TestRoleTabSeparation(t *testing.T) {
	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 760)
	serverTexts := joined(tt)
	if !strings.Contains(serverTexts, "Core status") || !strings.Contains(serverTexts, "Start server") {
		t.Fatalf("default server view not shown: %s", serverTexts)
	}
	if strings.Contains(serverTexts, "Client options") || strings.Contains(serverTexts, "Client settings") {
		t.Fatalf("server view shows client content: %s", serverTexts)
	}
	if err := tt.Click("Client"); err != nil {
		t.Fatalf("click client tab: %v", err)
	}
	clientTexts := joined(tt)
	if !strings.Contains(clientTexts, "Connection status") || !strings.Contains(clientTexts, "Start client") {
		t.Fatalf("client view not shown: %s", clientTexts)
	}
	if strings.Contains(clientTexts, "Connected clients") || strings.Contains(clientTexts, "Server settings") || strings.Contains(clientTexts, "Server options") {
		t.Fatalf("client view shows server content: %s", clientTexts)
	}
	if err := tt.Click("Client settings"); err != nil {
		t.Fatalf("click client settings: %v", err)
	}
	cs := joined(tt)
	if !strings.Contains(cs, "Client options") || strings.Contains(cs, "Server options") {
		t.Fatalf("client settings content wrong: %s", cs)
	}
	if err := tt.Click("Server"); err != nil {
		t.Fatalf("click server tab: %v", err)
	}
	serverAgain := joined(tt)
	if !strings.Contains(serverAgain, "Core status") || !strings.Contains(serverAgain, "Start server") {
		t.Fatalf("server view not restored: %s", serverAgain)
	}
	if err := tt.Click("Server settings"); err != nil {
		t.Fatalf("click server settings: %v", err)
	}
	ss := joined(tt)
	if !strings.Contains(ss, "Server options") || strings.Contains(ss, "Client options") {
		t.Fatalf("server settings content wrong: %s", ss)
	}
}
