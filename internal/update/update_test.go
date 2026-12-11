package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func serve(t *testing.T, status int, body string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got == "" {
			t.Error("request carried no User-Agent")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	previous := latestURL
	latestURL = server.URL
	t.Cleanup(func() { latestURL = previous })
}

func TestCheckReportsANewerRelease(t *testing.T) {
	serve(t, 200, `{"tag_name":"v0.1.1","html_url":"https://github.com/sunrise2471/loadout-vault/releases/tag/v0.1.1"}`)
	release, err := Check("0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if release == nil {
		t.Fatal("newer release was not reported")
	}
	if release.Version != "0.1.1" {
		t.Fatalf("version = %q", release.Version)
	}
	if release.URL != "https://github.com/sunrise2471/loadout-vault/releases/tag/v0.1.1" {
		t.Fatalf("url = %q", release.URL)
	}
}

func TestCheckIgnoresSameOrOlderReleases(t *testing.T) {
	for _, tag := range []string{"v0.1.0", "0.1.0", "v0.0.9"} {
		serve(t, 200, `{"tag_name":"`+tag+`","html_url":"https://github.com/sunrise2471/loadout-vault/releases/tag/x"}`)
		release, err := Check("0.1.0", nil)
		if err != nil {
			t.Fatal(err)
		}
		if release != nil {
			t.Fatalf("tag %s was treated as newer", tag)
		}
	}
}

func TestCheckIgnoresUnparsableTags(t *testing.T) {
	serve(t, 200, `{"tag_name":"nightly","html_url":"https://github.com/sunrise2471/loadout-vault/releases/tag/nightly"}`)
	release, err := Check("0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if release != nil {
		t.Fatal("a tag without x.y.z was treated as an update")
	}
}

func TestCheckRejectsALinkOutsideTheRepo(t *testing.T) {
	serve(t, 200, `{"tag_name":"v9.9.9","html_url":"https://evil.example/x.exe"}`)
	release, err := Check("0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if release == nil {
		t.Fatal("newer release was not reported")
	}
	if release.URL != RepoReleases+"latest" {
		t.Fatalf("foreign url was not replaced: %q", release.URL)
	}
}

func TestCheckFailsLoudlyOnlyToItsCaller(t *testing.T) {
	serve(t, 503, `{}`)
	if _, err := Check("0.1.0", nil); err == nil {
		t.Fatal("a failed request returned no error")
	}
	serve(t, 200, `not json`)
	if _, err := Check("0.1.0", nil); err == nil {
		t.Fatal("malformed json returned no error")
	}
}

func TestCheckFindsTheSetupAssetAndDigest(t *testing.T) {
	digest := strings.Repeat("a", 64)
	asset := "https://github.com/sunrise2471/loadout-vault/releases/download/v0.1.1/LoadoutVault-0.1.1-Setup.exe"
	serve(t, 200, `{"tag_name":"v0.1.1","html_url":"https://github.com/sunrise2471/loadout-vault/releases/tag/v0.1.1","assets":[{"name":"LoadoutVault-0.1.1-Setup.exe","browser_download_url":"`+asset+`","digest":"sha256:`+digest+`"}]}`)
	release, err := Check("0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if release == nil {
		t.Fatal("newer release was not reported")
	}
	if release.SetupSHA256 != digest {
		t.Fatalf("setup digest = %q; want %q", release.SetupSHA256, digest)
	}
	if len(release.SetupURLs) != 2 {
		t.Fatalf("setup urls = %v; want site and GitHub", release.SetupURLs)
	}
	if release.SetupURLs[0] != SiteSetupURL {
		t.Fatalf("first setup url = %q; want the site", release.SetupURLs[0])
	}
	if release.SetupURLs[1] != asset {
		t.Fatalf("second setup url = %q; want %q", release.SetupURLs[1], asset)
	}
}

func TestCheckWithoutASetupDigestOffersNoInstaller(t *testing.T) {
	serve(t, 200, `{"tag_name":"v0.1.1","html_url":"https://github.com/sunrise2471/loadout-vault/releases/tag/v0.1.1","assets":[{"name":"LoadoutVault-0.1.1-Setup.exe","browser_download_url":"https://github.com/sunrise2471/loadout-vault/releases/download/v0.1.1/LoadoutVault-0.1.1-Setup.exe"}]}`)
	release, err := Check("0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if release == nil {
		t.Fatal("newer release was not reported")
	}
	if len(release.SetupURLs) != 0 || release.SetupSHA256 != "" {
		t.Fatalf("release without a digest offered an installer: %+v", release)
	}
}

func TestCheckIgnoresAForeignSetupURLButKeepsTheSite(t *testing.T) {
	digest := strings.Repeat("b", 64)
	serve(t, 200, `{"tag_name":"v0.1.1","html_url":"https://github.com/sunrise2471/loadout-vault/releases/tag/v0.1.1","assets":[{"name":"LoadoutVault-0.1.1-Setup.exe","browser_download_url":"https://evil.example/Setup.exe","digest":"sha256:`+digest+`"}]}`)
	release, err := Check("0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if release == nil {
		t.Fatal("newer release was not reported")
	}
	if len(release.SetupURLs) != 1 || release.SetupURLs[0] != SiteSetupURL {
		t.Fatalf("foreign asset url was kept: %v", release.SetupURLs)
	}
	if release.SetupSHA256 != digest {
		t.Fatalf("setup digest = %q", release.SetupSHA256)
	}
}

func allowTestDownloads(t *testing.T) {
	t.Helper()
	previous := downloadURLAllowed
	downloadURLAllowed = func(string) bool { return true }
	t.Cleanup(func() { downloadURLAllowed = previous })
}

func TestDownloadInstallerVerifiesAndWritesTheFile(t *testing.T) {
	body := []byte("installer bytes")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	allowTestDownloads(t)

	sum := sha256.Sum256(body)
	release := &Release{
		SetupURLs:   []string{server.URL},
		SetupSHA256: hex.EncodeToString(sum[:]),
	}
	dir := t.TempDir()
	path, err := DownloadInstaller(context.Background(), release, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "LoadoutVault-Setup.exe" {
		t.Fatalf("installer path = %q", path)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("installer content = %q; want %q", got, body)
	}
}

func TestDownloadInstallerFallsBackToTheSecondURL(t *testing.T) {
	body := []byte("installer")
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	t.Cleanup(bad.Close)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(good.Close)
	allowTestDownloads(t)

	sum := sha256.Sum256(body)
	release := &Release{
		SetupURLs:   []string{bad.URL, good.URL},
		SetupSHA256: hex.EncodeToString(sum[:]),
	}
	path, err := DownloadInstaller(context.Background(), release, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("installer content = %q; want %q", got, body)
	}
}

func TestDownloadInstallerRejectsAMismatchedHash(t *testing.T) {
	body := []byte("tampered")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	allowTestDownloads(t)

	release := &Release{
		SetupURLs:   []string{server.URL},
		SetupSHA256: strings.Repeat("0", 64),
	}
	dir := t.TempDir()
	if _, err := DownloadInstaller(context.Background(), release, dir, nil); err == nil {
		t.Fatal("a mismatched hash was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "LoadoutVault-Setup.exe")); !os.IsNotExist(err) {
		t.Fatalf("the unverified file was left behind: %v", err)
	}
}

func TestDownloadInstallerRejectsAnOversizedFile(t *testing.T) {
	body := bytes.Repeat([]byte("x"), 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	allowTestDownloads(t)
	previous := maxInstallerBytes
	maxInstallerBytes = 16
	t.Cleanup(func() { maxInstallerBytes = previous })

	sum := sha256.Sum256(body)
	release := &Release{
		SetupURLs:   []string{server.URL},
		SetupSHA256: hex.EncodeToString(sum[:]),
	}
	dir := t.TempDir()
	if _, err := DownloadInstaller(context.Background(), release, dir, nil); err == nil {
		t.Fatal("an oversized installer was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "LoadoutVault-Setup.exe")); !os.IsNotExist(err) {
		t.Fatalf("the oversized file was left behind: %v", err)
	}
}

func TestRunInstallerStartsASilentUpdate(t *testing.T) {
	previous := startProcess
	t.Cleanup(func() { startProcess = previous })
	var gotPath string
	var gotArgs []string
	startProcess = func(path string, args ...string) error {
		gotPath = path
		gotArgs = args
		return nil
	}
	installer := filepath.Join(t.TempDir(), "LoadoutVault-Setup.exe")
	if err := RunInstaller(installer); err != nil {
		t.Fatal(err)
	}
	if gotPath != installer {
		t.Fatalf("installer path = %q; want %q", gotPath, installer)
	}
	want := []string{"/SILENT", "/CLOSEAPPLICATIONS", "/NORESTART"}
	if !slices.Equal(gotArgs, want) {
		t.Fatalf("installer args = %v; want %v", gotArgs, want)
	}
}

func TestRunInstallerPropagatesAStartFailure(t *testing.T) {
	previous := startProcess
	t.Cleanup(func() { startProcess = previous })
	startProcess = func(string, ...string) error { return errors.New("boom") }
	if err := RunInstaller("Setup.exe"); err == nil {
		t.Fatal("a failed installer start returned no error")
	}
}

func TestDownloadInstallerReportsEveryFailedSource(t *testing.T) {
	bad := func() *httptest.Server {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		}))
		t.Cleanup(server.Close)
		return server
	}
	first := bad()
	second := bad()
	allowTestDownloads(t)
	release := &Release{
		SetupURLs:   []string{first.URL, second.URL},
		SetupSHA256: strings.Repeat("a", 64),
	}
	_, err := DownloadInstaller(context.Background(), release, t.TempDir(), nil)
	if err == nil {
		t.Fatal("both sources failed but no error was returned")
	}
	for _, server := range []*httptest.Server{first, second} {
		host := strings.TrimPrefix(server.URL, "http://")
		if !strings.Contains(err.Error(), host) {
			t.Fatalf("error %q does not mention %s", err, host)
		}
	}
}

func TestCheckIgnoresASetupAssetForAnotherVersion(t *testing.T) {
	digest := strings.Repeat("c", 64)
	serve(t, 200, `{"tag_name":"v0.1.1","html_url":"https://github.com/sunrise2471/loadout-vault/releases/tag/v0.1.1","assets":[{"name":"LoadoutVault-0.1.0-Setup.exe","browser_download_url":"https://github.com/sunrise2471/loadout-vault/releases/download/v0.1.1/LoadoutVault-0.1.0-Setup.exe","digest":"sha256:`+digest+`"}]}`)
	release, err := Check("0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if release == nil {
		t.Fatal("newer release was not reported")
	}
	if len(release.SetupURLs) != 0 || release.SetupSHA256 != "" {
		t.Fatalf("a stale setup asset was accepted: %+v", release)
	}
}

func TestIsReleaseURL(t *testing.T) {
	if !IsReleaseURL(RepoReleases + "tag/v1.0.0") {
		t.Fatal("project release URL was rejected")
	}
	for _, raw := range []string{
		"https://evil.example/loadout-vault/releases/",
		"https://github.com/sunrise2471/loadout-vault",
		"javascript:alert(1)",
		"",
	} {
		if IsReleaseURL(raw) {
			t.Fatalf("IsReleaseURL(%q) = true", raw)
		}
	}
}
