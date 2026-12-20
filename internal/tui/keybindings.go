// File: "keybindings.go"

package tui

import (
	"fmt"
	"sort"
	"strings"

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

func (s *session) keybindingsMenuText() string {
	var b strings.Builder
	b.WriteString("Keybindings (edit action -> keys):\n")
	for i, action := range keyActions {
		fmt.Fprintf(&b, "  %2d  %-34s %-34s %s\n", i+1, action, s.bindings.KeysText(action), keyActionDesc[action])
	}
	b.WriteString("Type a number to edit, `defaults` to reset all, 0 to go back:\n")
	return b.String()
}

func (s *session) handleKeybindingsMenu(line string) string {
	line = strings.TrimSpace(line)
	if s.menuStage == "keyedit" {
		action := s.pendingKeyAction
		s.menuStage = ""
		s.pendingKeyAction = ""
		if strings.EqualFold(line, "default") || strings.EqualFold(line, "defaults") || line == "" {
			keys := append([]string(nil), defaultKeybindings[action]...)
			if err := s.bindings.Set(action, keys); err != nil {
				return "error: " + err.Error()
			}
			return "applied: " + action + " = " + s.bindings.KeysText(action)
		}
		if strings.EqualFold(line, "disable") || line == "-" {
			if err := s.bindings.Set(action, nil); err != nil {
				return "error: " + err.Error()
			}
			return "applied: " + action + " = (disabled)"
		}
		var keys []string
		for _, p := range strings.Split(line, ",") {
			if norm := normalizeKeyName(p); norm != "" {
				keys = append(keys, norm)
			}
		}
		if len(keys) == 0 {
			return "error: empty key list (use `default`, `disable` or keys like ctrl+l, alt+x)"
		}
		if err := s.bindings.Set(action, keys); err != nil {
			return "error: " + err.Error()
		}
		return "applied: " + action + " = " + s.bindings.KeysText(action)
	}
	if s.menuStage == "keyaction" {
		s.menuStage = ""
		if strings.EqualFold(line, "defaults") || strings.EqualFold(line, "reset") {
			s.bindings = LoadKeybindings("")
			s.bindings.Bindings = map[string][]string{}
			for a, k := range defaultKeybindings {
				s.bindings.Bindings[a] = append([]string(nil), k...)
			}
			if err := s.bindings.Save(); err != nil {
				return "error: " + err.Error()
			}
			return "keybindings reset to defaults"
		}
		idx := 0
		if _, err := fmt.Sscanf(line, "%d", &idx); err != nil || idx < 1 || idx > len(keyActions) {
			return "error: choose action number 1-" + fmt.Sprint(len(keyActions))
		}
		action := keyActions[idx-1]
		s.pendingKeyAction = action
		s.menuStage = "keyedit"
		return fmt.Sprintf("edit %s [%s]; enter keys (comma-separated e.g. ctrl+l, alt+x), `default`, `disable`, or empty to cancel:", action, s.bindings.KeysText(action))
	}
	if strings.EqualFold(line, "defaults") || strings.EqualFold(line, "reset") {
		s.menuStage = "keyaction"
		return "reset all keybindings to defaults? type `defaults` to confirm, 0 to cancel:"
	}
	if line == "0" || line == "q" {
		s.menu = false
		s.menuStage = ""
		return ""
	}
	if _, err := fmt.Sscanf(line, "%d", new(int)); err != nil {
		return "error: choose action number or 0"
	}
	s.menuStage = "keyaction"
	return s.handleKeybindingsMenu(line)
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
