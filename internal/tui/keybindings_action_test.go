// File: "keybindings_action_test.go"

package tui

import (
	"strings"
	"testing"
)

// TestKeyActionRespectsRemapAndDisable pins that an explicitly configured
// keybinding map is authoritative: a remapped action no longer responds to
// its old default combination, a disabled action (empty key list) responds to
// no key, unrelated defaults keep working, and sessions without a bindings
// map still fall back to the built-in defaults (REQ-TUI-002, SPEC-T §3).
func TestKeyActionRespectsRemapAndDisable(t *testing.T) {
	s := newSubagentTestSession(t)
	if got := s.keyAction("alt+w"); got != "app.subagent.close" {
		t.Fatalf("default alt+w action = %q, want app.subagent.close", got)
	}

	// Remap app.subagent.close to Alt+Q: the old Alt+W must stop acting,
	// while the new combination and other defaults still work.
	s.bindings.Bindings["app.subagent.close"] = []string{"alt+q"}
	if got := s.keyAction("alt+w"); got != "" {
		t.Errorf("old default alt+w after remap = %q, want empty", got)
	}
	if got := s.keyAction("alt+q"); got != "app.subagent.close" {
		t.Errorf("remapped alt+q action = %q, want app.subagent.close", got)
	}
	if got := s.keyAction("ctrl+o"); got != "app.tool.toggle" {
		t.Errorf("unrelated default ctrl+o action = %q, want app.tool.toggle", got)
	}

	// Multiple explicit combinations all resolve to the action.
	s.bindings.Bindings["app.subagent.close"] = []string{"alt+q", "ctrl+alt+w"}
	for _, key := range []string{"alt+q", "ctrl+alt+w"} {
		if got := s.keyAction(key); got != "app.subagent.close" {
			t.Errorf("%s action = %q, want app.subagent.close", key, got)
		}
	}
	if got := s.keyAction("alt+w"); got != "" {
		t.Errorf("old default alt+w with multiple remap = %q, want empty", got)
	}

	// Disabling the action (empty list) removes every combination, including
	// the built-in default.
	s.bindings.Bindings["app.subagent.close"] = []string{}
	for _, key := range []string{"alt+w", "alt+q", "ctrl+alt+w"} {
		if got := s.keyAction(key); got != "" {
			t.Errorf("disabled action still resolves %s to %q", key, got)
		}
	}

	// Sessions without a loaded bindings map (or with a nil map) keep the
	// built-in defaults.
	for name, sess := range map[string]*session{
		"nil bindings":        {},
		"nil bindings map":    {bindings: &Keybindings{}},
		"unrelated key remap": {bindings: &Keybindings{Bindings: map[string][]string{"app.subagent.close": {"alt+q"}}}},
	} {
		want := "app.subagent.close"
		key := "alt+w"
		if name == "unrelated key remap" {
			key = "alt+q"
			sess.bindings.Bindings["app.tool.toggle"] = []string{"alt+o"}
		}
		if got := sess.keyAction(key); got != want {
			t.Errorf("%s: %s action = %q, want %q", name, key, got, want)
		}
	}
	if got := (&session{}).keyAction("alt+unknown"); got != "" {
		t.Errorf("unknown key without bindings = %q, want empty", got)
	}
}

// TestKeybindingWrappers exercises the TUI keybinding facade so the action
// list, descriptions, defaults, parsing and path helpers stay aligned with
// internal/config (REQ-TUI-002).
func TestKeybindingWrappers(t *testing.T) {
	actions := KeyActions()
	if len(actions) == 0 {
		t.Fatal("KeyActions returned no actions")
	}
	if !IsKeyAction("app.subagent.close") || IsKeyAction("app.unknown") {
		t.Errorf("IsKeyAction mismatch for known/unknown actions")
	}
	if desc := KeyActionDesc("app.subagent.close"); desc == "" || desc == KeyActionDesc("app.unknown") {
		t.Errorf("KeyActionDesc(app.subagent.close) = %q", desc)
	}
	defaults := DefaultKeybindings()
	if got := defaults["app.subagent.close"]; len(got) != 1 || got[0] != "alt+w" {
		t.Errorf("DefaultKeybindings app.subagent.close = %v, want [alt+w]", got)
	}
	keys, err := ParseKeybindingList("app.subagent.close", "Alt+Q, ctrl+alt+w, alt+q")
	if err != nil {
		t.Fatalf("ParseKeybindingList valid: %v", err)
	}
	if strings.Join(keys, ",") != "alt+q,ctrl+alt+w" {
		t.Errorf("ParseKeybindingList = %v, want [alt+q ctrl+alt+w]", keys)
	}
	if keys, err := ParseKeybindingList("app.subagent.close", "disable"); err != nil || len(keys) != 0 {
		t.Errorf("ParseKeybindingList disable = %v, %v; want empty, nil", keys, err)
	}
	if _, err := ParseKeybindingList("app.unknown", "alt+q"); err == nil {
		t.Errorf("ParseKeybindingList accepted unknown action")
	}
	if _, err := ParseKeybindingList("app.subagent.close", "alt+notakey"); err == nil {
		t.Errorf("ParseKeybindingList accepted invalid key")
	}
	if got := normalizeKeyName("Shift+Ctrl+P"); got != "ctrl+shift+p" {
		t.Errorf("normalizeKeyName = %q, want ctrl+shift+p", got)
	}
	if !isKnownAction("app.subagent.close") || isKnownAction("app.unknown") {
		t.Errorf("isKnownAction mismatch")
	}
	if err := validateSetupKeyCombo("alt+q"); err != nil {
		t.Errorf("validateSetupKeyCombo valid: %v", err)
	}
	if err := validateSetupKeyCombo("alt+notakey"); err == nil {
		t.Errorf("validateSetupKeyCombo accepted invalid key")
	}
	if got := keybindingsPath(); !strings.HasSuffix(got, "keybindings.yaml") {
		t.Errorf("keybindingsPath = %q, want keybindings.yaml suffix", got)
	}
	if got := KeybindingsPath(); !strings.HasSuffix(got, "keybindings.yaml") {
		t.Errorf("KeybindingsPath = %q, want keybindings.yaml suffix", got)
	}
}

// EOF: "keybindings_action_test.go"
