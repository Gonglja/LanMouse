package gui

import (
	"strings"
	"testing"

	"github.com/Gonglja/LanMouse/internal/filetransfer"
)

func TestFileTransferFormatting(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })
	setUILang("en")

	if got := formatBytes(512); got != "512 B" {
		t.Fatalf("formatBytes(512) = %q", got)
	}
	if got := formatBytes(1536); got != "1.5 KB" {
		t.Fatalf("formatBytes(1536) = %q", got)
	}
	if got := formatBytes(3 * 1024 * 1024); got != "3.0 MB" {
		t.Fatalf("formatBytes(3MB) = %q", got)
	}
	if got := formatRate(2048); got != "2.0 KB/s" {
		t.Fatalf("formatRate = %q", got)
	}
	p := filetransfer.Progress{Total: 100, Done: 50}
	if got := transferPercent(p); got != 0.5 {
		t.Fatalf("percent = %v", got)
	}
	if got := transferPercent(filetransfer.Progress{Total: 0, State: filetransfer.TransferDone}); got != 1 {
		t.Fatalf("done percent with zero total = %v", got)
	}
	if got := transferPercent(filetransfer.Progress{Total: 0, State: filetransfer.TransferActive}); got != 0 {
		t.Fatalf("active percent with zero total = %v", got)
	}
	p.Direction = filetransfer.DirectionSend
	p.Peer = "laptop"
	if got := transferDirectionLabel(p); got != "Sending to laptop" {
		t.Fatalf("direction label = %q", got)
	}
	if got := transferDetailLabel(p); !strings.Contains(got, "50%") || !strings.Contains(got, "100 B") {
		t.Fatalf("detail label = %q", got)
	}
	p.Direction = filetransfer.DirectionReceive
	if got := transferDirectionLabel(p); got != "Receiving from laptop" {
		t.Fatalf("receive label = %q", got)
	}
	if got := transferDetailLabel(filetransfer.Progress{State: filetransfer.TransferFailed, Error: "disk full"}); got != "Transfer failed: disk full" {
		t.Fatalf("failed label = %q", got)
	}
}

func TestFileTransferTranslations(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })
	setUILang("zh-Hans")
	for _, key := range []string{"File transfers", "Sending to %s", "Receiving from %s", "Cancel", "Transfer completed", "Transfer canceled", "Transfer failed"} {
		if tr(key) == key {
			t.Fatalf("missing zh-Hans translation for %q", key)
		}
	}
	setUILang("en")
}
