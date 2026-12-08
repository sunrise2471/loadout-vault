package lolcfg

import "strings"

// Champion quickbinds are the per-champion cast-mode overrides the client keeps
// in PersistedSettings.json under Input.ini. The game writes a sparse section
// named Quickbinds.<Champion> containing only the abilities the player changed
// from the global [Quickbinds] section. input.ini on disk does not carry these
// sections; the server-side cache does.
//
// This is cast mode only (quick cast on/off). Full per-champion key layouts are
// not stored here; the global [GameEvents] bindings stay account-wide.
const championQuickbindPrefix = "Quickbinds."

// championQuickbindKeys is the set of cast-mode switches the global
// [Quickbinds] section defines. A champion section may override any subset.
var championQuickbindKeys = map[string]bool{
	"evtCastSpell1smart":       true,
	"evtCastSpell2smart":       true,
	"evtCastSpell3smart":       true,
	"evtCastSpell4smart":       true,
	"evtCastAvatarSpell1smart": true,
	"evtCastAvatarSpell2smart": true,
	"evtCastRoleBoundsmart":    true,
	"evtUseItem1smart":         true,
	"evtUseItem2smart":         true,
	"evtUseItem3smart":         true,
	"evtUseItem4smart":         true,
	"evtUseItem5smart":         true,
	"evtUseItem6smart":         true,
	"evtUseVisionItemsmart":    true,
}

// championQuickbindSection returns the champion suffix when section has the
// shape the game writes. Only letters and digits are accepted: the section
// name comes from an untrusted snapshot and is written back into JSON, so a
// punctuation or control character is skipped rather than guessed at.
func championQuickbindSection(section string) (string, bool) {
	if !strings.HasPrefix(section, championQuickbindPrefix) {
		return "", false
	}
	name := strings.TrimPrefix(section, championQuickbindPrefix)
	if name == "" || len(name) > 32 {
		return "", false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			continue
		}
		if i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return "", false
	}
	return name, true
}

func championQuickbindValue(value string) bool {
	return value == "0" || value == "1"
}

// isChampionQuickbindEntry reports whether a persisted entry is one of the
// sparse cast-mode overrides that may be created in a target that does not
// have the champion's section yet.
func isChampionQuickbindEntry(e PersistedEntry) bool {
	if e.File != "Input.ini" {
		return false
	}
	if _, ok := championQuickbindSection(e.Section); !ok {
		return false
	}
	return championQuickbindKeys[e.Key] && championQuickbindValue(e.Value)
}

// isChampionQuickbindWrite is the apply-time counterpart of
// isChampionQuickbindEntry, using the plan's already-resolved values.
func isChampionQuickbindWrite(section, key, value string) bool {
	if _, ok := championQuickbindSection(section); !ok {
		return false
	}
	return championQuickbindKeys[key] && championQuickbindValue(value)
}
