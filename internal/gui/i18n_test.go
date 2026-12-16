package gui

import "testing"

func TestTranslations(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })

	setUILang("zh-Hans")
	if got := tr("Start"); got != "启动" {
		t.Fatalf("zh translation = %q", got)
	}
	if got := tr("More info"); got != "更多信息" {
		t.Fatalf("zh translation = %q", got)
	}
	if got := tr("Screen layout"); got != "屏幕布局" {
		t.Fatalf("zh translation = %q", got)
	}
	if got := tr("unknown string"); got != "unknown string" {
		t.Fatalf("unknown string should pass through, got %q", got)
	}

	setUILang("en")
	if got := tr("Start"); got != "Start" {
		t.Fatalf("en translation = %q", got)
	}
}

func TestQUICTranslationExists(t *testing.T) {
	setUILang("zh-Hans")
	if tr("Enable QUIC transport") == "Enable QUIC transport" {
		t.Fatal("missing zh-Hans translation for QUIC toggle")
	}
	setUILang("en")
}

func TestServerOverviewExtendedTranslations(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })
	setUILang("zh-Hans")
	for _, key := range []string{
		"Local IP addresses",
		"Hostname",
		"Listen address",
		"All interfaces (0.0.0.0)",
		"Specified address only",
		"Copy address",
		"Copied address to the clipboard.",
		"No LAN IPv4 address found.",
	} {
		if tr(key) == key {
			t.Fatalf("missing zh-Hans translation for %q", key)
		}
	}
}
