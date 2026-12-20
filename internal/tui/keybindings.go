// File: "keybindings.go"

package tui

import (
	"sort"

	"github.com/azorg/we/internal/config"
)

// Keybindings maps action ids to key combinations.
type Keybindings = config.Keybindings

var keyActions = config.KeyActions()

var keyActionDesc = config.KeyActionDescriptions()

var defaultKeybindings = config.DefaultKeybindings()

func keybindingsPath() string { return config.KeybindingsPath() }

func normalizeKeyName(key string) string { return config.NormalizeKeyName(key) }

func isKnownAction(action string) bool { return config.IsKeyAction(action) }

func parseSetupKeyList(action, raw string) ([]string, error) {
	return config.ParseKeybindingList(action, raw)
}

func validateSetupKeyCombo(norm string) error {
	return config.ValidateKeybindingCombo(norm)
}

// LoadKeybindings loads keybindings.yaml (JSON keybindings.json accepted as the
// second format) merged over defaults.
func LoadKeybindings(path string) *Keybindings {
	return config.LoadKeybindings(path)
}

func sortedKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// KeyActions returns the ordered configurable keybinding actions.
func KeyActions() []string {
	return config.KeyActions()
}

// KeyActionDesc returns the human description of a keybinding action.
func KeyActionDesc(action string) string {
	return config.KeyActionDesc(action)
}

// IsKeyAction reports whether action is a known configurable action id.
func IsKeyAction(action string) bool {
	return config.IsKeyAction(action)
}

// DefaultKeybindings returns a copy of the built-in default key bindings.
func DefaultKeybindings() map[string][]string {
	return config.DefaultKeybindings()
}

// ParseKeybindingList parses and normalizes a keybinding list for an action.
func ParseKeybindingList(action, raw string) ([]string, error) {
	return config.ParseKeybindingList(action, raw)
}

// KeybindingsPath returns the effective keybindings file path.
func KeybindingsPath() string {
	return config.KeybindingsPath()
}

// EOF: "keybindings.go"
