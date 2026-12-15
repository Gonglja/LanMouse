package gui

import "testing"

func TestTranslations(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })

	setUILang("zh-Hans")
	if got := tr("Start server"); got != "启动服务器" {
		t.Fatalf("zh translation = %q", got)
	}
	if got := tr("Screen layout"); got != "屏幕布局" {
		t.Fatalf("zh translation = %q", got)
	}
	if got := tr("unknown string"); got != "unknown string" {
		t.Fatalf("unknown string should pass through, got %q", got)
	}

	setUILang("en")
	if got := tr("Start server"); got != "Start server" {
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
