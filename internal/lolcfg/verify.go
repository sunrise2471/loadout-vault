package lolcfg

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// VerifyApplied re-reads the settings files after an apply and checks that
// every key the plan wrote (update/add) is present on disk with exactly the
// value the plan promised. It is the post-write confirmation for the
// documented risk: the client (or anything else) can rewrite a file right
// after the write — a memory-cache write-back on exit, for example — and the
// apply would look successful while the value is gone.
//
// This is a point-in-time check: it confirms the files right after the write,
// not that the values survive a later client exit. The player confirms the
// in-game result by restarting the client.
//
// It returns the keys that could not be confirmed, labelled "file › section.key".
// An error is returned only when a file the plan actually wrote cannot be
// read or parsed at all: an untouched file's transient state (a locked or
// half-written file) must not turn a clean verification into "cannot verify".
func VerifyApplied(plan *Plan, configDir string) ([]string, error) {
	// Only the files the plan writes are read and parsed.
	needINI := map[string]bool{}
	needPersisted := false
	for _, c := range plan.Changes {
		if c.Action != ActionUpdate && c.Action != ActionAdd {
			continue
		}
		if strings.HasPrefix(c.File, FilePersisted+":") {
			needPersisted = true
		} else if c.File == FileGameCFG || c.File == FileInputINI {
			needINI[c.File] = true
		}
	}

	iniByName := map[string]*INIFile{}
	for name := range needINI {
		data, err := os.ReadFile(filepath.Join(configDir, name))
		if err != nil {
			return nil, fmt.Errorf("校验 %s 失败：%w", name, err)
		}
		ini, err := ParseINI(data)
		if err != nil {
			return nil, fmt.Errorf("校验 %s 失败：%w", name, err)
		}
		iniByName[name] = ini
	}

	var persisted *PersistedSettings
	if needPersisted {
		data, err := os.ReadFile(filepath.Join(configDir, FilePersisted))
		if err != nil {
			return nil, fmt.Errorf("校验 %s 失败：%w", FilePersisted, err)
		}
		persisted, err = ParsePersisted(data)
		if err != nil {
			return nil, fmt.Errorf("校验 %s 失败：%w", FilePersisted, err)
		}
	}

	// Group by (file, section, key) and compare only the last change per key:
	// ApplyPlan writes the changes in plan order, so a duplicate key's earlier
	// value is superseded and must not be reported as unverified.
	last := map[string]Change{}
	for _, c := range plan.Changes {
		if c.Action != ActionUpdate && c.Action != ActionAdd {
			continue
		}
		last[c.File+"\x00"+c.Section+"\x00"+c.Key] = c
	}

	var unverified []string
	for _, c := range last {
		if strings.HasPrefix(c.File, FilePersisted+":") {
			inner := strings.TrimPrefix(c.File, FilePersisted+":")
			if persisted == nil {
				unverified = append(unverified, label(c))
				continue
			}
			got, ok := persisted.Get(inner, c.Section, c.Key)
			if !ok || !persistedValueMatches(got, c.New) {
				unverified = append(unverified, label(c))
			}
			continue
		}
		ini, ok := iniByName[c.File]
		if !ok {
			unverified = append(unverified, label(c))
			continue
		}
		got, ok := ini.Get(c.Section, c.Key)
		if !ok || got != c.New {
			unverified = append(unverified, label(c))
		}
	}
	// The report is joined into a user-facing message; sort so the order is
	// stable across runs (map iteration is randomized).
	sort.Strings(unverified)
	return unverified, nil
}

// persistedValueMatches compares the value read back from PersistedSettings.json
// with the value the plan promised. Set stores booleans after TrimSpace, so a
// padded " true " in the snapshot is written as the canonical "true" and read
// back as "true"; the comparison must accept that normalization instead of
// reporting the write-back that never happened.
func persistedValueMatches(got, want string) bool {
	if got == want {
		return true
	}
	if got == "true" || got == "false" {
		return strings.TrimSpace(want) == got
	}
	return false
}

func label(c Change) string {
	return c.File + " › " + c.Section + "." + c.Key
}
