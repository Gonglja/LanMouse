package updater

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"v1.0.1", "1.0.0", 1},
		{"1.0.0", "1.0.1", -1},
		{"1.10.0", "1.9.9", 1},
		{"1.0", "1.0.0", 0},
		{"2.0.0-beta.1", "1.9.9", 1},
		{"", "0.0.1", -1},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	if got := AssetName("v1.2.3", "windows", "amd64"); got != "lan-mouse-1.2.3-windows-amd64.zip" {
		t.Fatalf("AssetName = %s", got)
	}
}

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	if !Due(time.Time{}, now) {
		t.Error("zero last check should be due")
	}
	if Due(now.Add(-23*time.Hour), now) {
		t.Error("23h should not be due")
	}
	if !Due(now.Add(-24*time.Hour), now) {
		t.Error("24h should be due")
	}
}

func TestParseChecksums(t *testing.T) {
	sum := strings.Repeat("a", 64)
	other := strings.Repeat("b", 64)
	got := ParseChecksums(sum + "  a.zip\n" + other + " *b.zip\nnoise\n")
	if got["a.zip"] != sum || got["b.zip"] != other {
		t.Fatalf("ParseChecksums = %v", got)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d", len(got))
	}
}

func TestCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/latest" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v1.2.0",
			"body":         "notes",
			"published_at": "2026-12-15T00:00:00Z",
			"assets": []map[string]string{
				{"name": "lan-mouse-1.2.0-windows-amd64.zip", "browser_download_url": "http://example/x.zip"},
			},
		})
	}))
	defer srv.Close()
	opts := Options{APIBase: srv.URL, Repo: "o/r"}
	rel, avail, err := Check(context.Background(), "1.0.0", opts)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !avail || rel.Version != "1.2.0" || rel.Notes != "notes" {
		t.Fatalf("rel=%+v avail=%v", rel, avail)
	}
	if _, ok := rel.Asset("lan-mouse-1.2.0-windows-amd64.zip"); !ok {
		t.Error("asset missing")
	}
	_, avail, err = Check(context.Background(), "1.2.0", opts)
	if err != nil || avail {
		t.Fatalf("same version: avail=%v err=%v", avail, err)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer bad.Close()
	if _, _, err := Check(context.Background(), "1.0.0", Options{APIBase: bad.URL, Repo: "o/r"}); err == nil {
		t.Error("expected error on 404")
	}
}

func buildTestZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	p := filepath.Join(t.TempDir(), "a.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDownloadAndVerify(t *testing.T) {
	zipData := buildTestZip(t, map[string]string{"lan-mouse-gui.exe": "gui", "lan-mouse-core.exe": "core"})
	sum := sha256.Sum256(zipData)
	assetName := AssetName("2.0.0", "windows", "amd64")
	checksums := hex.EncodeToString(sum[:]) + "  " + assetName + "\n"

	var tamper bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + assetName:
			if tamper {
				w.Write([]byte("tampered"))
				return
			}
			w.Write(zipData)
		case "/checksums.txt":
			w.Write([]byte(checksums))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	rel := &Release{Version: "2.0.0", Assets: []Asset{
		{Name: assetName, URL: srv.URL + "/" + assetName},
		{Name: ChecksumsAsset, URL: srv.URL + "/checksums.txt"},
	}}
	opts := Options{GOOS: "windows", GOARCH: "amd64"}
	binDir, err := Download(context.Background(), rel, t.TempDir(), opts)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(binDir, "lan-mouse-gui.exe")); err != nil || string(data) != "gui" {
		t.Fatalf("extracted gui: %q %v", data, err)
	}

	tamper = true
	if _, err := Download(context.Background(), rel, t.TempDir(), opts); err == nil {
		t.Fatal("expected checksum mismatch error")
	}
}

func TestExtractZipRejectsTraversal(t *testing.T) {
	p := filepath.Join(t.TempDir(), "evil.zip")
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../evil.txt")
	w.Write([]byte("x"))
	zw.Close()
	f.Close()
	if err := ExtractZip(p, t.TempDir()); err == nil {
		t.Fatal("expected traversal error")
	}
}

func TestDownloadMissingAsset(t *testing.T) {
	rel := &Release{Version: "9.9.9"}
	if _, err := Download(context.Background(), rel, t.TempDir(), Options{GOOS: "linux", GOARCH: "amd64"}); err == nil {
		t.Fatal("expected missing asset error")
	}
}
