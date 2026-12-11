// Package update checks GitHub Releases for a newer build.
//
// The check is best-effort: an offline or rate-limited machine must not look
// broken, so callers treat every error as "no update".
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// RepoReleases is the only release page this build may open. app.go and the
// update check share it so a username change has one place to touch.
const RepoReleases = "https://github.com/sunrise2471/loadout-vault/releases/"

// SiteSetupURL is the fixed-name installer the gallery serves. It is the first
// download source because the site is reachable from networks where github.com
// is not; the SHA-256 still comes from the GitHub release metadata.
const SiteSetupURL = "https://loadout-vault.pages.dev/dl/LoadoutVault-Setup.exe"

// IsReleaseURL reports whether raw points into this project's release pages.
func IsReleaseURL(raw string) bool {
	return strings.HasPrefix(raw, RepoReleases)
}

// latestURL is a variable so tests can point it at a local server.
var latestURL = "https://api.github.com/repos/sunrise2471/loadout-vault/releases/latest"

type Release struct {
	Version string
	URL     string
	// SetupURLs are tried in order; empty means this release has no installer
	// that can be verified, so the app must fall back to the release page.
	SetupURLs   []string
	SetupSHA256 string
}

type payload struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

// Check returns the latest release when it is newer than current, otherwise nil.
func Check(current string, client *http.Client) (*Release, error) {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, latestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LoadoutVault/"+current)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub 返回 %s", resp.Status)
	}
	var body payload
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return nil, err
	}
	version := strings.TrimPrefix(strings.TrimSpace(body.TagName), "v")
	if !newer(version, current) {
		return nil, nil
	}
	url := body.HTMLURL
	// The URL is opened in a browser, so only accept a link into this repo.
	if !IsReleaseURL(url) {
		url = RepoReleases + "latest"
	}
	release := &Release{Version: version, URL: url}
	wantAsset := strings.ToLower("LoadoutVault-" + version + "-Setup.exe")
	for _, asset := range body.Assets {
		if strings.ToLower(asset.Name) != wantAsset {
			continue
		}
		digest := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(asset.Digest)), "sha256:")
		if !validSHA256(digest) {
			continue
		}
		// The site copy is the primary source; the GitHub asset is the
		// fallback. Both are verified against this digest before execution.
		release.SetupURLs = []string{SiteSetupURL}
		if validAssetURL(asset.URL) {
			release.SetupURLs = append(release.SetupURLs, asset.URL)
		}
		release.SetupSHA256 = digest
		break
	}
	return release, nil
}

func validSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// validAssetURL accepts only a download under this repository's releases.
// The digest is the real guard; this keeps a malformed API response from
// pointing the downloader at an unrelated host.
func validAssetURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil {
		return false
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return strings.HasPrefix(u.Path, "/sunrise2471/loadout-vault/releases/download/")
}

// maxInstallerBytes is a variable so tests can exercise the cap without
// sending a 64 MB body. The real installer is about 10 MB.
var maxInstallerBytes int64 = 64 << 20

// installerSourceTimeout bounds one download source. A site that accepts the
// connection but stops sending must not hold the update for the client's full
// timeout before the GitHub fallback is tried.
var installerSourceTimeout = 2 * time.Minute

// downloadURLAllowed is the host allowlist for the installer and its
// redirects. The digest is the real integrity check; this keeps a malformed
// release from pointing the downloader at an unrelated host.
var downloadURLAllowed = func(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	if port := u.Port(); port != "" && port != "443" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "loadout-vault.pages.dev", "github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com":
		return true
	}
	return false
}

// DownloadInstaller fetches the installer from the first URL that serves a
// file matching release.SetupSHA256. The caller must not execute a path that
// this function did not verify.
func DownloadInstaller(ctx context.Context, release *Release, dir string, client *http.Client) (string, error) {
	if release == nil || len(release.SetupURLs) == 0 || !validSHA256(release.SetupSHA256) {
		return "", fmt.Errorf("这个版本没有可校验的安装包")
	}
	if client == nil {
		client = &http.Client{
			Timeout: 10 * time.Minute,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("重定向次数过多")
				}
				if req.URL.Scheme != "https" || !downloadURLAllowed(req.URL.String()) {
					return fmt.Errorf("重定向到不受信任的地址")
				}
				return nil
			},
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	var failures []string
	for _, raw := range release.SetupURLs {
		attemptCtx, cancel := context.WithTimeout(ctx, installerSourceTimeout)
		path, err := downloadOne(attemptCtx, raw, release.SetupSHA256, dir, client)
		cancel()
		if err == nil {
			return path, nil
		}
		source := raw
		if u, parseErr := url.Parse(raw); parseErr == nil {
			source = u.Host
		}
		failures = append(failures, source+": "+err.Error())
	}
	if len(failures) == 0 {
		return "", fmt.Errorf("没有下载地址")
	}
	return "", fmt.Errorf("%s", strings.Join(failures, "；"))
}

func downloadOne(ctx context.Context, raw, wantSHA256, dir string, client *http.Client) (string, error) {
	if !downloadURLAllowed(raw) {
		return "", fmt.Errorf("不受信任的下载地址")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "LoadoutVault")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %s", resp.Status)
	}
	if resp.ContentLength > maxInstallerBytes {
		return "", fmt.Errorf("安装包过大")
	}
	path := filepath.Join(dir, "LoadoutVault-Setup.exe")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(file, hasher), io.LimitReader(resp.Body, maxInstallerBytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.Remove(path)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(path)
		return "", closeErr
	}
	if written > maxInstallerBytes {
		_ = os.Remove(path)
		return "", fmt.Errorf("安装包过大")
	}
	got := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(got, wantSHA256) {
		_ = os.Remove(path)
		return "", fmt.Errorf("安装包校验失败")
	}
	return path, nil
}

// startProcess is a variable so tests can assert the installer flags without
// launching a real installer.
var startProcess = func(path string, args ...string) error {
	cmd := exec.Command(path, args...)
	return cmd.Start()
}

// RunInstaller starts the downloaded Setup with a progress window, closes the
// running app, and does not reboot. The installer's [Run] entry starts the new
// build when it finishes.
func RunInstaller(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("安装包路径为空")
	}
	return startProcess(path, "/SILENT", "/CLOSEAPPLICATIONS", "/NORESTART")
}

func newer(candidate, current string) bool {
	next, ok := parse(candidate)
	if !ok {
		return false
	}
	have, ok := parse(current)
	if !ok {
		return false
	}
	for i := range next {
		if next[i] != have[i] {
			return next[i] > have[i]
		}
	}
	return false
}

func parse(version string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimSpace(version), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, part := range parts {
		if idx := strings.IndexAny(part, "-+"); idx >= 0 {
			part = part[:idx]
		}
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return out, false
		}
		out[i] = value
	}
	return out, true
}
