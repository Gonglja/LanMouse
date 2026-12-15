package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFakeBinaries(t *testing.T, dir string, exe string) {
	t.Helper()
	for _, bin := range binaries {
		p := filepath.Join(dir, bin+exe)
		if err := os.WriteFile(p, []byte("binary:"+bin), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPackWindows(t *testing.T) {
	binDir := t.TempDir()
	outDir := t.TempDir()
	writeFakeBinaries(t, binDir, ".exe")

	path, line, err := Pack("1.2.3", "windows", "amd64", binDir, outDir)
	if err != nil {
		t.Fatalf("Pack: %v", err)
	}
	wantName := "lan-mouse-1.2.3-windows-amd64.zip"
	if filepath.Base(path) != wantName {
		t.Fatalf("archive name = %s, want %s", filepath.Base(path), wantName)
	}
	if !strings.HasSuffix(line, "  "+wantName) {
		t.Fatalf("checksum line = %q", line)
	}

	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer zr.Close()
	got := map[string]bool{}
	for _, f := range zr.File {
		got[f.Name] = true
	}
	for _, bin := range binaries {
		if !got[bin+".exe"] {
			t.Errorf("missing %s.exe in archive", bin)
		}
	}
	if len(got) != len(binaries) {
		t.Errorf("archive has %d entries, want %d", len(got), len(binaries))
	}

	sum, err := ChecksumFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "checksums.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), sum+"  "+wantName) {
		t.Errorf("checksums.txt = %q, want line with %s", data, sum)
	}
}

func TestPackNonWindowsAndAppend(t *testing.T) {
	binDir := t.TempDir()
	outDir := t.TempDir()
	writeFakeBinaries(t, binDir, "")

	_, _, err := Pack("1.0.0", "linux", "amd64", binDir, outDir)
	if err != nil {
		t.Fatalf("Pack linux: %v", err)
	}
	binDir2 := t.TempDir()
	writeFakeBinaries(t, binDir2, "")
	_, _, err = Pack("1.0.0", "darwin", "arm64", binDir2, outDir)
	if err != nil {
		t.Fatalf("Pack darwin: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "checksums.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("checksums.txt has %d lines, want 2:\n%s", len(lines), data)
	}

	zr, err := zip.OpenReader(filepath.Join(outDir, "lan-mouse-1.0.0-linux-amd64.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".exe") {
			t.Errorf("unexpected .exe in linux archive: %s", f.Name)
		}
	}
}

func TestPackMissingBinary(t *testing.T) {
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "lan-mouse"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Pack("1.0.0", "linux", "amd64", binDir, t.TempDir()); err == nil {
		t.Fatal("expected error for missing binaries")
	}
}

func TestRecordAPK(t *testing.T) {
	apk := filepath.Join(t.TempDir(), "app-release.apk")
	if err := os.WriteFile(apk, []byte("apk-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	line, err := RecordAPK("v0.1", apk, outDir)
	if err != nil {
		t.Fatalf("RecordAPK: %v", err)
	}
	if !strings.HasSuffix(line, "  lan-mouse-0.1-android.apk") {
		t.Fatalf("line = %q", line)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "checksums.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), line) {
		t.Fatalf("checksums.txt = %q", data)
	}
}
