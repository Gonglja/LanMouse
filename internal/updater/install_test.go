package updater

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestReplaceBinariesBacksUpOldFiles(t *testing.T) {
	exe := exeSuffix(runtime.GOOS)
	installDir := t.TempDir()
	stagingDir := t.TempDir()
	for _, name := range Binaries {
		if err := os.WriteFile(filepath.Join(installDir, name+exe), []byte("old:"+name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stagingDir, name+exe), []byte("new:"+name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := ReplaceBinaries(stagingDir, installDir, "1.0.0"); err != nil {
		t.Fatalf("ReplaceBinaries: %v", err)
	}
	for _, name := range Binaries {
		got, err := os.ReadFile(filepath.Join(installDir, name+exe))
		if err != nil || string(got) != "new:"+name {
			t.Errorf("installed %s = %q, %v", name, got, err)
		}
		bak, err := os.ReadFile(filepath.Join(installDir, "backup-1.0.0", name+exe))
		if err != nil || string(bak) != "old:"+name {
			t.Errorf("backup %s = %q, %v", name, bak, err)
		}
	}
}

func TestReplaceBinariesMissingStagedLeavesInstallUntouched(t *testing.T) {
	exe := exeSuffix(runtime.GOOS)
	installDir := t.TempDir()
	stagingDir := t.TempDir()
	for _, name := range Binaries {
		if err := os.WriteFile(filepath.Join(installDir, name+exe), []byte("old:"+name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Only provide one binary in staging; replacement must fail before touching anything.
	if err := os.WriteFile(filepath.Join(stagingDir, Binaries[0]+exe), []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceBinaries(stagingDir, installDir, "1.0.0"); err == nil {
		t.Fatal("expected error for missing staged binaries")
	}
	for _, name := range Binaries {
		got, _ := os.ReadFile(filepath.Join(installDir, name+exe))
		if string(got) != "old:"+name {
			t.Errorf("%s was modified: %q", name, got)
		}
	}
	if _, err := os.Stat(filepath.Join(installDir, "backup-1.0.0")); err == nil {
		t.Error("backup directory should not exist after failed validation")
	}
}

func TestInstallDirUsesExecutable(t *testing.T) {
	dir := t.TempDir()
	old := executablePath
	executablePath = func() (string, error) { return filepath.Join(dir, "lan-mouse-gui"), nil }
	t.Cleanup(func() { executablePath = old })
	got, err := InstallDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != dir {
		t.Fatalf("InstallDir = %s, want %s", got, dir)
	}
}
