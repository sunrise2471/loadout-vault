package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"loadout-vault/internal/update"
)

func testRelease() *update.Release {
	return &update.Release{
		Version:     "0.5.6",
		URL:         "https://github.com/sunrise2471/loadout-vault/releases/tag/v0.5.6",
		SetupURLs:   []string{update.SiteSetupURL},
		SetupSHA256: strings.Repeat("a", 64),
	}
}

func TestCheckUpdateOffersAutoInstallOnlyForInstalledCopy(t *testing.T) {
	app := NewApp()
	app.updateCheck = func(string) (*update.Release, error) { return testRelease(), nil }
	app.installedCopy = func() bool { return true }
	info := app.CheckUpdate()
	if !info.Available || !info.AutoInstall {
		t.Fatalf("installed copy did not get auto-install: %+v", info)
	}

	app.installedCopy = func() bool { return false }
	info = app.CheckUpdate()
	if !info.Available || info.AutoInstall {
		t.Fatalf("portable copy got auto-install: %+v", info)
	}
}

func TestCheckUpdateWithoutASetupAssetDoesNotOfferAutoInstall(t *testing.T) {
	app := NewApp()
	app.updateCheck = func(string) (*update.Release, error) {
		release := testRelease()
		release.SetupURLs = nil
		release.SetupSHA256 = ""
		return release, nil
	}
	app.installedCopy = func() bool { return true }
	if info := app.CheckUpdate(); info.AutoInstall {
		t.Fatalf("release without an installer offered auto-install: %+v", info)
	}
}

func TestInstallUpdateRefusesWhileWriting(t *testing.T) {
	app := NewApp()
	app.installedCopy = func() bool { return true }
	app.updateCheck = func(string) (*update.Release, error) { return testRelease(), nil }
	app.writing.Add(1)
	defer app.writing.Add(-1)

	result := app.InstallUpdate()
	if !result.Failed || !strings.Contains(result.Message, "正在写入") {
		t.Fatalf("write in flight was not refused: %+v", result)
	}
}

func TestInstallUpdateRefusesForPortableCopy(t *testing.T) {
	app := NewApp()
	app.installedCopy = func() bool { return false }
	result := app.InstallUpdate()
	if !result.Failed || !strings.Contains(result.Message, "便携版") {
		t.Fatalf("portable copy was not refused: %+v", result)
	}
}

func TestInstallUpdateReportsADownloadFailure(t *testing.T) {
	app := NewApp()
	app.installedCopy = func() bool { return true }
	app.updateCheck = func(string) (*update.Release, error) { return testRelease(), nil }
	app.updateDownload = func(context.Context, *update.Release, string) (string, error) {
		return "", errors.New("offline")
	}
	app.updateRun = func(string) error {
		t.Fatal("installer ran after a failed download")
		return nil
	}
	result := app.InstallUpdate()
	if !result.Failed || !strings.Contains(result.Message, "下载更新失败") {
		t.Fatalf("download failure was not reported: %+v", result)
	}
}

func TestInstallUpdateStartsTheInstallerAndQuits(t *testing.T) {
	app := NewApp()
	app.installedCopy = func() bool { return true }
	app.updateCheck = func(string) (*update.Release, error) { return testRelease(), nil }
	installer := filepath.Join(t.TempDir(), "LoadoutVault-Setup.exe")
	app.updateDownload = func(context.Context, *update.Release, string) (string, error) {
		return installer, nil
	}
	var ran string
	app.updateRun = func(path string) error {
		ran = path
		return nil
	}
	quit := make(chan struct{})
	app.updateQuit = func() { close(quit) }
	previousDelay := quitAfterUpdateDelay
	quitAfterUpdateDelay = 0
	t.Cleanup(func() { quitAfterUpdateDelay = previousDelay })

	result := app.InstallUpdate()
	if result.Failed {
		t.Fatalf("install failed: %+v", result)
	}
	select {
	case <-quit:
	case <-time.After(time.Second):
		t.Fatal("the app did not schedule a quit")
	}
	if ran != installer {
		t.Fatalf("installer path = %q; want %q", ran, installer)
	}
}
