package lolcfg

import (
	"os"
	"path/filepath"
	"testing"
)

// TestVerifyAppliedConfirmsWrittenValues is the tracer bullet: after an
// apply, re-reading the target must confirm every written key landed on disk
// exactly as the plan promised.
func TestVerifyAppliedConfirmsWrittenValues(t *testing.T) {
	dir := t.TempDir()
	writeFileSet(t, dir, FileSet{
		GameCFG:   []byte(targetGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(targetPersisted),
	})

	source := FileSet{
		GameCFG:   []byte(sourceGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[F1]\nevtUseItem7=[b]\n"),
		Persisted: []byte(sourcePersisted),
	}
	plan, err := BuildPlan(source, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}

	unverified, err := VerifyApplied(plan, dir)
	if err != nil {
		t.Fatalf("VerifyApplied returned an unexpected error: %v", err)
	}
	if len(unverified) != 0 {
		t.Fatalf("expected all written keys to verify, got %v", unverified)
	}
}

// TestVerifyAppliedDetectsMissingValues simulates the known risk: the client
// (or anything else) rewrites a file right after the apply, so the written
// value is no longer on disk. Verify must report exactly the affected keys.
func TestVerifyAppliedDetectsMissingValues(t *testing.T) {
	dir := t.TempDir()
	writeFileSet(t, dir, FileSet{
		GameCFG:   []byte(targetGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(targetPersisted),
	})

	source := FileSet{
		GameCFG:   []byte(sourceGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[F1]\n"),
		Persisted: []byte(sourcePersisted),
	}
	plan, err := BuildPlan(source, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}

	// The client's memory-cache write-back: revert one written key after the
	// apply, exactly as the documented failure mode would.
	gamePath := filepath.Join(dir, FileGameCFG)
	written, err := os.ReadFile(gamePath)
	if err != nil {
		t.Fatal(err)
	}
	ini, _ := ParseINI(written)
	ini.Set("General", "GameMouseSpeed", "11") // back to the target's old value
	if err := os.WriteFile(gamePath, ini.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	unverified, err := VerifyApplied(plan, dir)
	if err != nil {
		t.Fatalf("VerifyApplied returned an unexpected error: %v", err)
	}
	if len(unverified) != 1 || unverified[0] != "game.cfg › General.GameMouseSpeed" {
		t.Fatalf("expected the reverted key to be reported, got %v", unverified)
	}
}

// TestVerifyAppliedReportsUnparsableFile covers the case where the target file
// cannot be parsed after the apply (the client may be writing it right now):
// the check must say it could not verify instead of silently passing or
// misreporting.
func TestVerifyAppliedReportsUnparsableFile(t *testing.T) {
	dir := t.TempDir()
	writeFileSet(t, dir, FileSet{
		GameCFG:   []byte(targetGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(targetPersisted),
	})

	source := FileSet{
		GameCFG:   []byte(sourceGameCFG),
		Persisted: []byte(sourcePersisted),
	}
	plan, err := BuildPlan(source, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}

	if err := os.WriteFile(filepath.Join(dir, FilePersisted), []byte("{ half-written"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := VerifyApplied(plan, dir); err == nil {
		t.Fatal("VerifyApplied silently accepted an unparsable target file")
	}
}

// TestVerifyAppliedIgnoresUntouchedFiles covers a supported path (allowRunning)
// where the plan writes only some files while another file is momentarily
// locked or partially written by the client: the untouched file's transient
// state must not turn a clean verification into "cannot verify".
func TestVerifyAppliedIgnoresUntouchedFiles(t *testing.T) {
	dir := t.TempDir()
	writeFileSet(t, dir, FileSet{
		GameCFG:   []byte(targetGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(targetPersisted),
	})

	// A plan that only writes game.cfg, while PersistedSettings.json is
	// half-written right now.
	source := FileSet{GameCFG: []byte(sourceGameCFG)}
	plan, err := BuildPlan(source, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}
	// The client is mid-write on a file this plan never touched.
	if err := os.WriteFile(filepath.Join(dir, FilePersisted), []byte("{ half-written"), 0o644); err != nil {
		t.Fatal(err)
	}

	unverified, err := VerifyApplied(plan, dir)
	if err != nil {
		t.Fatalf("an untouched broken file broke verification: %v", err)
	}
	if len(unverified) != 0 {
		t.Fatalf("expected the written keys to verify, got %v", unverified)
	}
}

// TestVerifyAppliedHandlesDuplicateKeys: a source config may repeat a
// section/key (the schema builder deduplicates such files), so the plan can
// carry two update/add changes for the same key. ApplyPlan writes them in
// order, so only the last survives; verification must compare the last one and
// not report the superseded value as a write-back.
func TestVerifyAppliedHandlesDuplicateKeys(t *testing.T) {
	dir := t.TempDir()
	writeFileSet(t, dir, FileSet{
		GameCFG:   []byte(targetGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(targetPersisted),
	})

	dupSource := "[General]\nCfgVersion=16.23.840.6595\nGameMouseSpeed=7\nGameMouseSpeed=9\nThemeMusic=1\n"
	plan, err := BuildPlan(FileSet{GameCFG: []byte(dupSource)}, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}

	unverified, err := VerifyApplied(plan, dir)
	if err != nil {
		t.Fatalf("VerifyApplied: %v", err)
	}
	if len(unverified) != 0 {
		t.Fatalf("duplicate source keys produced a false write-back report: %v", unverified)
	}
}

// TestVerifyAppliedNormalizesBoolValues: PersistedSettings.Set trims the text
// before storing a bool, so a padded " true " in the snapshot writes as the
// canonical "true" and reads back as "true". The comparison must accept that
// normalization instead of reporting a write-back that never happened.
func TestVerifyAppliedNormalizesBoolValues(t *testing.T) {
	dir := t.TempDir()
	writeFileSet(t, dir, FileSet{
		GameCFG:   []byte(targetGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(`{
    "files": [
        {"name": "Game.cfg", "sections": [
            {"name": "General", "settings": [
                {"name": "BoolKey", "value": true}
            ]}
        ]}
    ]
}`),
	})

	source := FileSet{
		GameCFG:   []byte(sourceGameCFG),
		Persisted: []byte(`{
    "files": [
        {"name": "Game.cfg", "sections": [
            {"name": "General", "settings": [
                {"name": "BoolKey", "value": " true "}
            ]}
        ]}
    ]
}`),
	}
	plan, err := BuildPlan(source, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}

	unverified, err := VerifyApplied(plan, dir)
	if err != nil {
		t.Fatalf("VerifyApplied: %v", err)
	}
	if len(unverified) != 0 {
		t.Fatalf("padded bool value produced a false write-back report: %v", unverified)
	}
}

// TestVerifyAppliedReturnsSortedKeys: the report joins into a user-facing
// message, so the order must be stable across runs even though the
// comparison iterates a map.
func TestVerifyAppliedReturnsSortedKeys(t *testing.T) {
	dir := t.TempDir()
	writeFileSet(t, dir, FileSet{
		GameCFG:   []byte(targetGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(targetPersisted),
	})

	// Two written keys are reverted after the apply, in an order that sorts
	// in reverse of the source order.
	source := FileSet{GameCFG: []byte(sourceGameCFG)}
	plan, err := BuildPlan(source, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}
	gamePath := filepath.Join(dir, FileGameCFG)
	written, err := os.ReadFile(gamePath)
	if err != nil {
		t.Fatal(err)
	}
	ini, _ := ParseINI(written)
	ini.Set("General", "GameMouseSpeed", "11")
	ini.Set("General", "ThemeMusic", "0")
	if err := os.WriteFile(gamePath, ini.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 20; i++ {
		unverified, err := VerifyApplied(plan, dir)
		if err != nil {
			t.Fatalf("VerifyApplied: %v", err)
		}
		if len(unverified) != 2 {
			t.Fatalf("expected 2 unverified keys, got %v", unverified)
		}
		if unverified[0] > unverified[1] {
			t.Fatalf("unverified keys are not sorted: %v", unverified)
		}
	}
}
