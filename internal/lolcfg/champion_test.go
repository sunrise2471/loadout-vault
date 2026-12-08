package lolcfg

import (
	"os"
	"path/filepath"
	"testing"
)

const championSourcePersisted = `{
    "description": "generated",
    "files": [
        {"name": "Input.ini", "sections": [
            {"name": "Quickbinds", "settings": [
                {"name": "evtCastSpell4smart", "value": "1"}
            ]},
            {"name": "Quickbinds.Rumble", "settings": [
                {"name": "evtCastSpell4smart", "value": "0"}
            ]}
        ]}
    ]
}`

const championTargetPersisted = `{
    "description": "generated",
    "files": [
        {"name": "Input.ini", "sections": [
            {"name": "Quickbinds", "settings": [
                {"name": "evtCastSpell4smart", "value": "1"}
            ]}
        ]}
    ]
}`

func findChampionChange(t *testing.T, plan *Plan, section, key string) Change {
	t.Helper()
	for _, c := range plan.Changes {
		if c.File == FilePersisted+":Input.ini" && c.Section == section && c.Key == key {
			return c
		}
	}
	t.Fatalf("no change for %s/%s; changes: %+v", section, key, plan.Changes)
	return Change{}
}

func TestBuildPlanAddsMissingChampionQuickbindSection(t *testing.T) {
	plan, err := BuildPlan(
		FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(championSourcePersisted)},
		FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(championTargetPersisted)},
		Options{},
	)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	change := findChampionChange(t, plan, "Quickbinds.Rumble", "evtCastSpell4smart")
	if change.Action != ActionAdd || change.New != "0" {
		t.Fatalf("champion quickbind = %+v; want add 0", change)
	}
}

func TestBuildPlanUpdatesExistingChampionQuickbindSection(t *testing.T) {
	target := `{
        "files": [
            {"name": "Input.ini", "sections": [
                {"name": "Quickbinds.Rumble", "settings": [
                    {"name": "evtCastSpell4smart", "value": "1"}
                ]}
            ]}
        ]
    }`
	plan, err := BuildPlan(
		FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(championSourcePersisted)},
		FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(target)},
		Options{},
	)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	change := findChampionChange(t, plan, "Quickbinds.Rumble", "evtCastSpell4smart")
	if change.Action != ActionUpdate || change.New != "0" {
		t.Fatalf("champion quickbind = %+v; want update 0", change)
	}
}

func TestBuildPlanSkipsInvalidChampionQuickbind(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{
			name:   "unknown key",
			source: `{"files":[{"name":"Input.ini","sections":[{"name":"Quickbinds.Rumble","settings":[{"name":"evtCastSpell4","value":"0"}]}]}]}`,
		},
		{
			name:   "non-binary value",
			source: `{"files":[{"name":"Input.ini","sections":[{"name":"Quickbinds.Rumble","settings":[{"name":"evtCastSpell4smart","value":"2"}]}]}]}`,
		},
		{
			name:   "unsafe section name",
			source: `{"files":[{"name":"Input.ini","sections":[{"name":"Quickbinds.Rumble;evil","settings":[{"name":"evtCastSpell4smart","value":"0"}]}]}]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := BuildPlan(
				FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(tc.source)},
				FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(championTargetPersisted)},
				Options{},
			)
			if err != nil {
				t.Fatalf("BuildPlan: %v", err)
			}
			for _, c := range plan.Changes {
				if c.Action == ActionAdd {
					t.Fatalf("invalid champion quickbind was added: %+v", c)
				}
			}
		})
	}
}

func TestBuildPlanSkipsChampionQuickbindWithoutTargetFile(t *testing.T) {
	plan, err := BuildPlan(
		FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(championSourcePersisted)},
		FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(`{"files":[]}`)},
		Options{},
	)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	change := findChampionChange(t, plan, "Quickbinds.Rumble", "evtCastSpell4smart")
	if change.Action != ActionSkipSection {
		t.Fatalf("champion quickbind = %+v; want skip-section when target has no Input.ini entry", change)
	}
}

func TestBuildPlanBlocksChampionQuickbindAcrossVersions(t *testing.T) {
	targetGame := []byte("[General]\nCfgVersion=16.22.1\nHeight=1080\n")
	plan, err := BuildPlan(
		FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(championSourcePersisted)},
		FileSet{GameCFG: targetGame, Persisted: []byte(championTargetPersisted)},
		Options{},
	)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if plan.AdditionsAllowed {
		t.Fatal("additions must be blocked when CfgVersion differs")
	}
	change := findChampionChange(t, plan, "Quickbinds.Rumble", "evtCastSpell4smart")
	if change.Action != ActionSkipVersion {
		t.Fatalf("champion quickbind = %+v; want skip-version", change)
	}
}

func TestApplyPlanCreatesChampionQuickbindSection(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(targetGameCFG))
	writeTestFile(t, dir, FileInputINI, []byte("[GameEvents]\nevtSysMenu=[Esc]\n"))
	writeTestFile(t, dir, FilePersisted, []byte(championTargetPersisted))

	plan, err := BuildPlan(
		FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(championSourcePersisted)},
		readFileSet(t, dir),
		Options{},
	)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, FilePersisted))
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParsePersisted(data)
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := p.Get("Input.ini", "Quickbinds.Rumble", "evtCastSpell4smart"); !ok || value != "0" {
		t.Fatalf("created champion quickbind = %q/%v; want 0/true", value, ok)
	}
	if value, ok := p.Get("Input.ini", "Quickbinds", "evtCastSpell4smart"); !ok || value != "1" {
		t.Fatalf("global quickbind = %q/%v; want 1/true", value, ok)
	}
}

func TestPersistedEnsureSectionRefusesDuplicateOrMissingFile(t *testing.T) {
	p, err := ParsePersisted([]byte(championTargetPersisted))
	if err != nil {
		t.Fatal(err)
	}
	if p.EnsureSection("Input.ini", "Quickbinds") {
		t.Fatal("EnsureSection duplicated an existing section")
	}
	if p.EnsureSection("Missing.ini", "Quickbinds.Rumble") {
		t.Fatal("EnsureSection created a section in a missing file")
	}
}
