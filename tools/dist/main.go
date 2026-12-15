// Command dist packages the cross-compiled Lan Mouse binaries into a zip
// archive and records its SHA-256 checksum for GitHub Releases.
//
// Usage:
//
//	go run ./tools/dist -version 1.0.1 -goos windows -goarch amd64 \
//	  -bin bin/windows-amd64 -out dist
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

var binaries = []string{"lan-mouse-core", "lan-mouse-daemon", "lan-mouse-gui", "lan-mouse"}

// Pack creates lan-mouse-<version>-<goos>-<goarch>.zip in outDir from the
// binaries in binDir and appends its checksum line to outDir/checksums.txt.
// It returns the archive path and the checksum line.
func Pack(version, goos, goarch, binDir, outDir string) (string, string, error) {
	if version == "" || goos == "" || goarch == "" {
		return "", "", fmt.Errorf("version, goos and goarch are required")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", "", err
	}
	exe := ""
	if goos == "windows" {
		exe = ".exe"
	}
	name := fmt.Sprintf("lan-mouse-%s-%s-%s.zip", version, goos, goarch)
	archivePath := filepath.Join(outDir, name)

	tmp, err := os.CreateTemp(outDir, ".lan-mouse-zip-*")
	if err != nil {
		return "", "", err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	zw := zip.NewWriter(tmp)
	for _, bin := range binaries {
		src := filepath.Join(binDir, bin+exe)
		info, err := os.Stat(src)
		if err != nil {
			cleanup()
			return "", "", fmt.Errorf("missing binary %s: %w", src, err)
		}
		if info.IsDir() {
			cleanup()
			return "", "", fmt.Errorf("%s is a directory", src)
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			cleanup()
			return "", "", err
		}
		hdr.Name = bin + exe
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			cleanup()
			return "", "", err
		}
		f, err := os.Open(src)
		if err != nil {
			cleanup()
			return "", "", err
		}
		_, copyErr := io.Copy(w, f)
		f.Close()
		if copyErr != nil {
			cleanup()
			return "", "", copyErr
		}
	}
	if err := zw.Close(); err != nil {
		cleanup()
		return "", "", err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return "", "", err
	}
	if err := os.Rename(tmpName, archivePath); err != nil {
		os.Remove(tmpName)
		return "", "", err
	}
	sum, err := ChecksumFile(archivePath)
	if err != nil {
		return "", "", err
	}
	line := fmt.Sprintf("%s  %s", sum, name)
	if err := AppendChecksum(filepath.Join(outDir, "checksums.txt"), line); err != nil {
		return "", "", err
	}
	return archivePath, line, nil
}

// RecordAPK writes the APK's checksum line into outDir/checksums.txt using
// the APK's existing file name and returns the checksum line.
func RecordAPK(version, apkPath, outDir string) (string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	sum, err := ChecksumFile(apkPath)
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("lan-mouse-%s-android.apk", strings.TrimPrefix(version, "v"))
	line := fmt.Sprintf("%s  %s", sum, name)
	if err := AppendChecksum(filepath.Join(outDir, "checksums.txt"), line); err != nil {
		return "", err
	}
	return line, nil
}

// ChecksumFile returns the lowercase hex SHA-256 of a file.
func ChecksumFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// AppendChecksum replaces an existing line for the same filename or appends
// a new one, keeping the file sorted by filename.
func AppendChecksum(path, line string) error {
	fields := strings.Fields(line)
	if len(fields) != 2 {
		return fmt.Errorf("invalid checksum line %q", line)
	}
	name := fields[1]
	existing := map[string]string{}
	if data, err := os.ReadFile(path); err == nil {
		for _, raw := range strings.Split(string(data), "\n") {
			f := strings.Fields(raw)
			if len(f) == 2 {
				existing[f[1]] = f[0]
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	existing[name] = fields[0]
	names := make([]string, 0, len(existing))
	for n := range existing {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "%s  %s\n", existing[n], n)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func main() {
	version := flag.String("version", "", "release version without leading v")
	goos := flag.String("goos", runtime.GOOS, "target GOOS")
	goarch := flag.String("goarch", runtime.GOARCH, "target GOARCH")
	binDir := flag.String("bin", "", "directory containing built binaries (default bin/<goos>-<goarch>)")
	outDir := flag.String("out", "dist", "output directory")
	apk := flag.String("apk", "", "record the checksum of an Android APK instead of packing binaries")
	flag.Parse()

	if *version == "" {
		fmt.Fprintln(os.Stderr, "dist: -version is required")
		os.Exit(2)
	}
	if *apk != "" {
		line, err := RecordAPK(*version, *apk, *outDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dist: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(line)
		return
	}
	bins := *binDir
	if bins == "" {
		bins = filepath.Join("bin", *goos+"-"+*goarch)
	}
	path, line, err := Pack(strings.TrimPrefix(*version, "v"), *goos, *goarch, bins, *outDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dist: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("%s\n%s\n", path, line)
}
