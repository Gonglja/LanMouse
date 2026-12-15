// Package updater implements GitHub release checks, download verification and
// in-place binary replacement for Lan Mouse.
package updater

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultAPIBase is the GitHub REST API endpoint.
	DefaultAPIBase = "https://api.github.com"
	// DefaultRepo is the GitHub repository that hosts Lan Mouse releases.
	DefaultRepo = "Gonglja/LanMouse"
	// ChecksumsAsset is the release asset holding SHA-256 sums.
	ChecksumsAsset = "checksums.txt"
	// checkInterval is the automatic update check period.
	checkInterval = 24 * time.Hour
)

// Options configures update operations. Zero values select the defaults.
type Options struct {
	APIBase    string
	Repo       string
	GOOS       string
	GOARCH     string
	Now        func() time.Time
	HTTPClient *http.Client
}

func (o Options) withDefaults() Options {
	if o.APIBase == "" {
		o.APIBase = DefaultAPIBase
	}
	o.APIBase = strings.TrimRight(o.APIBase, "/")
	if o.Repo == "" {
		o.Repo = DefaultRepo
	}
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.GOARCH == "" {
		o.GOARCH = runtime.GOARCH
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.HTTPClient == nil {
		o.HTTPClient = &http.Client{Timeout: 2 * time.Minute}
	}
	return o
}

// Asset is a downloadable release file.
type Asset struct {
	Name string
	URL  string
}

// Release describes the latest published release.
type Release struct {
	Version     string
	Tag         string
	Notes       string
	PublishedAt time.Time
	Assets      []Asset
}

// Asset returns the asset with the given name, if present.
func (r *Release) Asset(name string) (Asset, bool) {
	if r == nil {
		return Asset{}, false
	}
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

type apiRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// Check fetches the latest stable release and reports whether it is newer
// than current.
func Check(ctx context.Context, current string, opts Options) (*Release, bool, error) {
	o := opts.withDefaults()
	url := fmt.Sprintf("%s/repos/%s/releases/latest", o.APIBase, o.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", "lan-mouse-updater")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := o.HTTPClient.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, false, fmt.Errorf("github releases: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var ar apiRelease
	if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
		return nil, false, fmt.Errorf("decode release: %w", err)
	}
	if ar.Draft || ar.Prerelease {
		return nil, false, errors.New("latest release is a draft or prerelease")
	}
	rel := &Release{
		Version: strings.TrimPrefix(strings.TrimSpace(ar.TagName), "v"),
		Tag:     strings.TrimSpace(ar.TagName),
		Notes:   ar.Body,
	}
	if t, err := time.Parse(time.RFC3339, ar.PublishedAt); err == nil {
		rel.PublishedAt = t
	}
	for _, a := range ar.Assets {
		rel.Assets = append(rel.Assets, Asset{Name: a.Name, URL: a.BrowserDownloadURL})
	}
	if rel.Version == "" {
		return nil, false, errors.New("release has no tag name")
	}
	return rel, CompareVersions(rel.Version, current) > 0, nil
}

// CompareVersions compares dotted numeric versions, returning -1, 0 or 1.
// A leading "v" and any pre-release or build suffix are ignored.
func CompareVersions(a, b string) int {
	as := parseVersion(a)
	bs := parseVersion(b)
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

func parseVersion(v string) []int {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	if v == "" {
		return []int{0}
	}
	parts := strings.Split(v, ".")
	out := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return []int{0}
		}
		out[i] = n
	}
	return out
}

// AssetName returns the release archive name for a platform.
func AssetName(version, goos, goarch string) string {
	return fmt.Sprintf("lan-mouse-%s-%s-%s.zip", strings.TrimPrefix(version, "v"), goos, goarch)
}

// Due reports whether an automatic check is due.
func Due(lastCheck, now time.Time) bool {
	if lastCheck.IsZero() {
		return true
	}
	return !now.Before(lastCheck.Add(checkInterval))
}

// ParseChecksums parses sha256sum-style lines into a filename -> hex map.
func ParseChecksums(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		name := strings.TrimPrefix(strings.Join(fields[1:], " "), "*")
		if len(sum) != 64 {
			continue
		}
		if _, err := hex.DecodeString(sum); err != nil {
			continue
		}
		out[name] = sum
	}
	return out
}

// Download fetches, verifies and extracts the release archive for the target
// platform under destRoot. It returns the directory containing the extracted
// binaries.
func Download(ctx context.Context, rel *Release, destRoot string, opts Options) (string, error) {
	o := opts.withDefaults()
	if rel == nil {
		return "", errors.New("nil release")
	}
	name := AssetName(rel.Version, o.GOOS, o.GOARCH)
	asset, ok := rel.Asset(name)
	if !ok {
		return "", fmt.Errorf("release %s has no asset %s", rel.Version, name)
	}
	sumsAsset, ok := rel.Asset(ChecksumsAsset)
	if !ok {
		return "", fmt.Errorf("release %s has no %s", rel.Version, ChecksumsAsset)
	}
	dir := filepath.Join(destRoot, "updates", rel.Version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	archivePath := filepath.Join(dir, name)
	if err := downloadFile(ctx, asset.URL, archivePath, o); err != nil {
		return "", err
	}
	sumsPath := filepath.Join(dir, ChecksumsAsset)
	if err := downloadFile(ctx, sumsAsset.URL, sumsPath, o); err != nil {
		return "", err
	}
	sumsData, err := os.ReadFile(sumsPath)
	if err != nil {
		return "", err
	}
	want, ok := ParseChecksums(string(sumsData))[name]
	if !ok {
		return "", fmt.Errorf("%s does not list %s", ChecksumsAsset, name)
	}
	got, err := fileChecksum(archivePath)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(got, want) {
		os.Remove(archivePath)
		return "", fmt.Errorf("checksum mismatch for %s: got %s, want %s", name, got, want)
	}
	binDir := filepath.Join(dir, "bin")
	if err := os.RemoveAll(binDir); err != nil {
		return "", err
	}
	if err := ExtractZip(archivePath, binDir); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(binDir)
	if err != nil {
		return binDir, nil
	}
	return abs, nil
}

func downloadFile(ctx context.Context, url, dest string, o Options) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "lan-mouse-updater")
	resp, err := o.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", url, resp.Status)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dest)
}

func fileChecksum(path string) (string, error) {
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

// ExtractZip extracts a zip archive into destDir, rejecting entries that
// would escape destDir.
func ExtractZip(zipPath, destDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	root, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		name := filepath.FromSlash(f.Name)
		if filepath.IsAbs(name) || strings.Contains(name, "..") {
			return fmt.Errorf("unsafe archive entry %q", f.Name)
		}
		target := filepath.Join(root, name)
		rel, err := filepath.Rel(root, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("unsafe archive entry %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !f.Mode().IsRegular() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		src, err := f.Open()
		if err != nil {
			return err
		}
		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0o755
		}
		dst, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			src.Close()
			return err
		}
		_, copyErr := io.Copy(dst, src)
		closeErr := dst.Close()
		src.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
