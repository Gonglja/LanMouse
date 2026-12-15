package updater

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/version"
)

// Binaries lists the executables shipped in every release archive.
var Binaries = []string{"lan-mouse-core", "lan-mouse-daemon", "lan-mouse-gui", "lan-mouse"}

// HelperFlagArgs are the CLI flags used by the update helper process.
const (
	ApplyUpdateFlag = "--apply-update"
	WaitPIDFlag     = "--wait-pid"
	FromVersionFlag = "--from-version"
	InstallDirFlag  = "--install-dir"
)

// executablePath and processWait are seams for tests.
var (
	executablePath = os.Executable
	processWait    = waitForProcessExit
	startDetached  = startDetachedCommand
)

func exeSuffix(goos string) string {
	if goos == "windows" {
		return ".exe"
	}
	return ""
}

// InstallDir returns the directory holding the running executable.
func InstallDir() (string, error) {
	exe, err := executablePath()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe), nil
}

// BackupBinaries copies the currently installed binaries into
// <installDir>/backup-<version>/. Missing binaries are skipped.
func BackupBinaries(installDir, version string) (string, error) {
	if version == "" {
		version = "unknown"
	}
	backupDir := filepath.Join(installDir, "backup-"+version)
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", err
	}
	exe := exeSuffix(runtime.GOOS)
	for _, name := range Binaries {
		file := name + exe
		src := filepath.Join(installDir, file)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := copyFile(src, filepath.Join(backupDir, file)); err != nil {
			return "", err
		}
	}
	return backupDir, nil
}

// ReplaceBinaries backs up the installed binaries and copies every binary
// from stagingBinDir over the installation. All required staging binaries are
// validated before anything is touched.
func ReplaceBinaries(stagingBinDir, installDir, fromVersion string) error {
	exe := exeSuffix(runtime.GOOS)
	for _, name := range Binaries {
		p := filepath.Join(stagingBinDir, name+exe)
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			if err == nil {
				err = fmt.Errorf("is a directory")
			}
			return fmt.Errorf("staged binary %s: %w", name+exe, err)
		}
	}
	if _, err := BackupBinaries(installDir, fromVersion); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	for _, name := range Binaries {
		file := name + exe
		src := filepath.Join(stagingBinDir, file)
		dst := filepath.Join(installDir, file)
		if err := copyFileAtomic(src, dst); err != nil {
			return fmt.Errorf("replace %s: %w", file, err)
		}
	}
	return nil
}

// LaunchHelper copies the new GUI binary to a temporary directory and starts
// it as the update helper, waiting for oldPID to exit before replacing files.
// The helper runs the new binary, so the old version is passed explicitly.
func LaunchHelper(stagingBinDir, installDir string, oldPID int) error {
	exe := exeSuffix(runtime.GOOS)
	helperName := "lan-mouse-gui" + exe
	src := filepath.Join(stagingBinDir, helperName)
	helperDir := filepath.Join(os.TempDir(), "lan-mouse-updater-"+strconv.Itoa(oldPID))
	if err := os.MkdirAll(helperDir, 0o755); err != nil {
		return err
	}
	helperPath := filepath.Join(helperDir, helperName)
	if err := copyFileAtomic(src, helperPath); err != nil {
		return err
	}
	cmd := exec.Command(helperPath,
		ApplyUpdateFlag, stagingBinDir,
		WaitPIDFlag, strconv.Itoa(oldPID),
		FromVersionFlag, version.Version,
		InstallDirFlag, installDir,
	)
	return startDetached(cmd)
}

// RunApplyUpdate is the helper entry point: it waits for the old process to
// exit, replaces the installed binaries, and relaunches the GUI.
func RunApplyUpdate(stagingBinDir string, waitPID int, installDir, fromVersion string) error {
	if waitPID > 0 {
		if err := processWait(waitPID, 60*time.Second); err != nil {
			return err
		}
	}
	if err := ReplaceBinaries(stagingBinDir, installDir, fromVersion); err != nil {
		return err
	}
	exe := exeSuffix(runtime.GOOS)
	gui := filepath.Join(installDir, "lan-mouse-gui"+exe)
	return startDetached(exec.Command(gui))
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func copyFileAtomic(src, dst string) error {
	tmp := dst + ".new"
	if err := copyFile(src, tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
