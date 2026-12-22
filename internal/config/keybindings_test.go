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

func TestDefaultPasteBinding(t *testing.T) {
	if !IsKeyAction("app.input.paste") {
		t.Fatal("app.input.paste is not a known keybinding action")
	}
	kb := LoadKeybindings(filepath.Join(t.TempDir(), "keybindings.yaml"))
	keys := kb.Bindings["app.input.paste"]
	want := DefaultKeybindings()["app.input.paste"]
	if len(keys) != len(want) {
		t.Fatalf("app.input.paste defaults = %v, want %v", keys, want)
	}
	for i, k := range want {
		if keys[i] != k {
			t.Errorf("app.input.paste[%d] = %q, want %q", i, keys[i], k)
		}
	}
	if len(keys) == 0 || keys[0] != "ctrl+v" {
		t.Errorf("app.input.paste defaults = %v, want ctrl+v first", keys)
	}
	if got := kb.Action("ctrl+v"); got != "app.input.paste" {
		t.Errorf("Action(ctrl+v) = %q, want app.input.paste", got)
	}
	if desc := KeyActionDesc("app.input.paste"); desc != "paste files on macOS, images, or text from clipboard" {
		t.Errorf("app.input.paste description = %q", desc)
	}
}

// noEnv is an empty environment lookup for platform default tests.
func noEnv(string) string { return "" }

// noProcVersion reports a Linux kernel outside WSL.
func noProcVersion() ([]byte, error) { return []byte("Linux version 6.8.0-generic"), nil }

func TestDefaultPasteBindingWindowsAndWSL(t *testing.T) {
	envWith := func(pairs map[string]string) func(string) string {
		return func(key string) string { return pairs[key] }
	}
	wslRelease := func() ([]byte, error) { return []byte("Linux version 5.15.153.1-microsoft-standard-WSL2"), nil }
	cases := []struct {
		name    string
		goos    string
		env     func(string) string
		proc    func() ([]byte, error)
		want    []string
		windows bool
	}{
		{"linux x11", "linux", noEnv, noProcVersion, []string{"ctrl+v"}, false},
		{"darwin", "darwin", noEnv, noProcVersion, []string{"ctrl+v"}, false},
		{"windows", "windows", noEnv, noProcVersion, []string{"ctrl+v", "alt+v"}, true},
		{"wsl distro env", "linux", envWith(map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}), noProcVersion, []string{"ctrl+v", "alt+v"}, true},
		{"wsl interop env", "linux", envWith(map[string]string{"WSL_INTEROP": "/run/WSL/1_interop"}), noProcVersion, []string{"ctrl+v", "alt+v"}, true},
		{"wsl env var", "linux", envWith(map[string]string{"WSLENV": "PATH/l"}), noProcVersion, []string{"ctrl+v", "alt+v"}, true},
		{"wsl kernel release", "linux", noEnv, wslRelease, []string{"ctrl+v", "alt+v"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := UseWindowsKeybindings(tc.goos, tc.env, tc.proc); got != tc.windows {
				t.Errorf("UseWindowsKeybindings = %v, want %v", got, tc.windows)
			}
			got := defaultKeybindingsFor(tc.goos, tc.env, tc.proc)["app.input.paste"]
			if len(got) != len(tc.want) {
				t.Fatalf("app.input.paste defaults = %v, want %v", got, tc.want)
			}
			for i, k := range tc.want {
				if got[i] != k {
					t.Errorf("app.input.paste[%d] = %q, want %q", i, got[i], k)
				}
			}
		})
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
