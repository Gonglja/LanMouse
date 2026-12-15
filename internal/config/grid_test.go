package config

import (
	"fmt"
	"strings"
	"testing"
)

func TestInternalGridConversion(t *testing.T) {
	v := New()
	v.Set(KeyCoreComputerName, "server")
	v.Set(KeyServerGridWidth, "3")
	v.Set(KeyServerGridHeight, "2")
	v.EnsureInternalGrid()
	cells, width, height := v.ReadInternalGrid()
	if width != 3 || height != 2 || len(cells) != 6 {
		t.Fatalf("grid = %d x %d, cells %d", width, height, len(cells))
	}
	if cells[1].Name != "server" {
		t.Fatalf("server cell = %q", cells[7%len(cells)].Name)
	}
	// place a client to the right of the server
	v.Set("internalConfig/screens/"+itoa(3)+"/name", "client")
	links := v.InternalGridToLinks()
	if len(links) == 0 {
		t.Fatal("no links generated")
	}
	cfg := v.FormatInternalServerConfig()
	if !containsText(cfg, "computers:") || !containsText(cfg, "client") || !containsText(cfg, "links:") {
		t.Fatalf("bad config: %s", cfg)
	}
}

func itoa(n int) string            { return fmt.Sprint(n) }
func containsText(s, part string) bool { return strings.Contains(s, part) }
