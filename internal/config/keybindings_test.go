// File: "keybindings_test.go"

package config

import (
	"path/filepath"
	"testing"
)

func TestDefaultNewLineBindingIncludesCtrlEnter(t *testing.T) {
	kb := LoadKeybindings(filepath.Join(t.TempDir(), "keybindings.yaml"))
	keys := kb.Bindings["tui.input.newLine"]
	want := []string{"shift+enter", "ctrl+j", "ctrl+enter"}
	if len(keys) != len(want) {
		t.Fatalf("tui.input.newLine defaults = %v, want %v", keys, want)
	}
	for i, k := range want {
		if keys[i] != k {
			t.Errorf("tui.input.newLine[%d] = %q, want %q", i, keys[i], k)
		}
	}
}

func TestNormalizeKeyNameCtrlEnter(t *testing.T) {
	for _, in := range []string{"ctrl+enter", "Ctrl+Enter", "control+return"} {
		if got := NormalizeKeyName(in); got != "ctrl+enter" {
			t.Errorf("NormalizeKeyName(%q) = %q, want %q", in, got, "ctrl+enter")
		}
	}
}

// EOF: "keybindings_test.go"
