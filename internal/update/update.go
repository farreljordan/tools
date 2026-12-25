// Package update finds, downloads and installs new releases of tools.
//
// A release is a GitHub Release on farreljordan/tools whose tag is a semver
// version (vX.Y.Z), published by .github/workflows/release.yml with one asset
// per platform plus checksums.txt:
//
//	Tools-macos-arm64.zip   Tools-macos-amd64.zip
//	Tools-windows-amd64.exe Tools-windows-arm64.exe
//	Tools-linux-amd64.tar.gz Tools-linux-arm64.tar.gz
//
// The release also carries the files people install from by hand (a .dmg
// for macOS, a setup .exe for Windows); the updater does not use those.
//
// Check compares the latest release with the running version. Download
// fetches this platform's asset and verifies its sha256. Install swaps it in
// place of the running app and returns a function that starts the new one;
// the caller then quits.
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

// Repo is the GitHub repository releases come from.
const Repo = "farreljordan/tools"

const (
	checksumsName = "checksums.txt"
	maxAssetSize  = 512 << 20
	userAgent     = "tools-updater"
)

var (
	// ErrDevBuild means the running build has no release version to compare.
	ErrDevBuild = errors.New("this is a development build; updates are only checked for release builds")
	// ErrNoAsset means the release has no download for this OS/architecture.
	ErrNoAsset = errors.New("this release has no download for this computer")
	// ErrUnsupported means in-place install is not available here; open the
	// release page instead.
	ErrUnsupported = errors.New("installing updates from the app is not supported here")
)

// Release is the part of a GitHub release the updater uses.
type Release struct {
	Tag     string  `json:"tag_name"`
	Name    string  `json:"name"`
	URL     string  `json:"html_url"`
	Notes   string  `json:"body"`
	Draft   bool    `json:"draft"`
	Pre     bool    `json:"prerelease"`
	Assets  []Asset `json:"assets"`
	Created string  `json:"published_at"`
}

// Asset is one downloadable file of a release.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

var client = &http.Client{Timeout: 10 * time.Minute}

// pageClient reads the release page redirect without following it.
var pageClient = &http.Client{
	Timeout: 20 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// latestURL is the GitHub API endpoint for the newest non-prerelease.
// TOOLS_UPDATE_URL overrides it, for testing against a local server.
func latestURL() string {
	if u := os.Getenv("TOOLS_UPDATE_URL"); u != "" {
		return u
	}
	return "https://api.github.com/repos/" + Repo + "/releases/latest"
}

// latestPageURL is the release page that redirects to the newest release.
// It is the fallback when the API is rate-limited or answers a gateway error
// (503/504), which shared networks can get from anonymous API requests.
// TOOLS_UPDATE_PAGE_URL overrides it, for testing.
func latestPageURL() string {
	if u := os.Getenv("TOOLS_UPDATE_PAGE_URL"); u != "" {
		return u
	}
	return ReleasesPage()
}

// ReleasesPage is where to send people when the app cannot install itself.
func ReleasesPage() string { return "https://github.com/" + Repo + "/releases/latest" }

// Check returns the latest release and whether it is newer than current.
func Check(ctx context.Context, current string) (Release, bool, error) {
	if !semver.IsValid(current) {
		return Release{}, false, ErrDevBuild
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	rel, fallback, err := checkAPI(ctx)
	if err != nil {
		if !fallback {
			return Release{}, false, err
		}
		webRel, werr := checkPage(ctx)
		if werr != nil {
			return Release{}, false, fmt.Errorf("%w (release page: %v)", err, werr)
		}
		rel = webRel
	}
	if !semver.IsValid(rel.Tag) || rel.Draft || rel.Pre {
		return rel, false, nil
	}
	return rel, semver.Compare(rel.Tag, current) > 0, nil
}

// checkAPI asks GitHub's releases/latest API. fallback reports whether a
// failure is worth retrying through the release page.
func checkAPI(ctx context.Context) (rel Release, fallback bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL(), nil)
	if err != nil {
		return Release{}, false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, true, fmt.Errorf("could not reach GitHub: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return Release{}, false, errors.New("no releases published yet")
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return Release{}, true, errors.New("GitHub rate limit reached; try again later")
	case resp.StatusCode != http.StatusOK:
		return Release{}, resp.StatusCode >= 500, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return Release{}, true, fmt.Errorf("unexpected reply from GitHub: %w", err)
	}
	return rel, false, nil
}

// checkPage finds the latest tag from the release page's redirect and builds
// the release with GitHub's predictable asset and checksums URLs.
func checkPage(ctx context.Context) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestPageURL(), nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := pageClient.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("could not reach GitHub: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Release{}, errors.New("no releases published yet")
	}
	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return Release{}, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	tag := tagFromReleaseLocation(resp.Header.Get("Location"))
	if tag == "" && resp.Request != nil && resp.Request.URL != nil {
		tag = tagFromReleaseLocation(resp.Request.URL.String())
	}
	if !semver.IsValid(tag) {
		return Release{}, errors.New("could not find the latest release tag")
	}
	return releaseForTag(tag), nil
}

func tagFromReleaseLocation(loc string) string {
	u, err := url.Parse(loc)
	if err != nil {
		return ""
	}
	const marker = "/releases/tag/"
	i := strings.Index(u.Path, marker)
	if i < 0 {
		return ""
	}
	return strings.TrimSuffix(u.Path[i+len(marker):], "/")
}

func releaseForTag(tag string) Release {
	download := "https://github.com/" + Repo + "/releases/download/" + url.PathEscape(tag) + "/"
	names := []string{
		"Tools-macos-arm64.zip", "Tools-macos-amd64.zip",
		"Tools-windows-amd64.exe", "Tools-windows-arm64.exe",
		"Tools-linux-amd64.tar.gz", "Tools-linux-arm64.tar.gz",
		checksumsName,
	}
	assets := make([]Asset, 0, len(names))
	for _, name := range names {
		assets = append(assets, Asset{Name: name, URL: download + name})
	}
	if name := AssetName(); name != "" {
		found := false
		for _, a := range assets {
			if a.Name == name {
				found = true
				break
			}
		}
		if !found {
			assets = append(assets, Asset{Name: name, URL: download + name})
		}
	}
	return Release{
		Tag:    tag,
		URL:    "https://github.com/" + Repo + "/releases/tag/" + url.PathEscape(tag),
		Pre:    semver.Prerelease(tag) != "",
		Assets: assets,
	}
}

// AssetName is the release file for this OS and architecture.
func AssetName() string {
	switch runtime.GOOS {
	case "darwin":
		return "Tools-macos-" + runtime.GOARCH + ".zip"
	case "windows":
		return "Tools-windows-" + runtime.GOARCH + ".exe"
	case "linux":
		return "Tools-linux-" + runtime.GOARCH + ".tar.gz"
	}
	return ""
}

func (r Release) asset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

// HasAsset reports whether r can be installed on this computer.
func (r Release) HasAsset() bool {
	n := AssetName()
	if n == "" {
		return false
	}
	_, ok := r.asset(n)
	return ok
}

// Download fetches this platform's asset into a new temporary folder and
// verifies it against the release's checksums.txt. progress, if set, is
// called with bytes received so far and the total (0 if unknown). The caller
// removes filepath.Dir of the returned path when done.
func Download(ctx context.Context, r Release, progress func(done, total int64)) (string, error) {
	name := AssetName()
	a, ok := r.asset(name)
	if name == "" || !ok {
		return "", ErrNoAsset
	}
	sums, ok := r.asset(checksumsName)
	if !ok {
		return "", errors.New("release has no checksums.txt; refusing to install an unverified download")
	}
	want, err := fetchChecksum(ctx, sums.URL, name)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "tools-update-")
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, name)
	if err := fetchFile(ctx, a.URL, dst, want, progress); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return dst, nil
}

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("download failed: %s", resp.Status)
	}
	return resp, nil
}

func fetchChecksum(ctx context.Context, url, name string) (string, error) {
	resp, err := get(ctx, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for sc.Scan() {
		// sha256sum format: "<hex>  <name>" (a "*" marks binary mode).
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("checksums.txt has no entry for %s", name)
}

func fetchFile(ctx context.Context, url, dst, wantSHA string, progress func(done, total int64)) error {
	resp, err := get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxAssetSize {
		return errors.New("download is unexpectedly large")
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	h := sha256.New()
	var done int64
	buf := make([]byte, 256<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return err
			}
			h.Write(buf[:n])
			done += int64(n)
			if done > maxAssetSize {
				f.Close()
				return errors.New("download is unexpectedly large")
			}
			if progress != nil {
				progress(done, max(resp.ContentLength, 0))
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != wantSHA {
		return errors.New("download is corrupt (checksum mismatch); nothing was changed")
	}
	return nil
}

// Install replaces the running app with the downloaded asset. On success it
// returns a function that launches the new version; call it, then quit.
// On failure the installed app is left as it was.
func Install(asset string) (relaunch func() error, err error) {
	return install(asset)
}

// Installed records tag as the installed version where the system keeps its
// own record (the Windows "Installed apps" list). Call it after Install
// succeeds; it is a no-op elsewhere.
func Installed(tag string) { recordVersion(tag) }

// CanInstall reports whether Install can work for this copy of the app (for
// example, a macOS build that is not inside a .app bundle cannot).
func CanInstall() error { return canInstall() }

// Cleanup removes leftovers of a previous update. Call it once at startup.
func Cleanup() { cleanup() }

// OpenURL opens a web page in the default browser.
func OpenURL(url string) error {
	if !strings.HasPrefix(url, "https://") {
		return errors.New("refusing to open a non-https link")
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
