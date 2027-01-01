// File: "ext_voice_busy_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/internal/tui"
	"github.com/azorg/we/pkg/ext"
)

func TestInstalledVoiceReadShortcut(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "extensions", "voice"))
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, key := range []string{"alt+r", "alt+j"} {
		home, ws := t.TempDir(), t.TempDir()
		t.Setenv("WE_AGENT_DIR", home)
		script := read("main.lua")
		if key == "alt+r" {
			// Exercise an existing installation without action metadata.
			script = strings.Replace(script, `action = "say-read", `, "", 1)
		} else {
			// A new installation must not depend on the display text.
			script = strings.Replace(script, "Toggle spoken answers", "Read aloud", 1)
		}
		dir := writeExtFiles(t, filepath.Join(home, "ext"), "voice", read("manifest.yaml"), script)
		if key != "alt+r" {
			cfg := filepath.Join(home, "ext-config")
			if err := os.MkdirAll(cfg, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(cfg, "voice.yaml"), []byte("read_shortcut: "+key+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		host := newExtHost(ws, false, time.Second, tui.NewUIHost())
		res, err := registerExtensionToolsFullHost(tools.NewRegistry(), ws, false, []string{dir}, true, 2*time.Second, host)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(res.cleanup)
		if res.voiceReadShortcut != key || res.shortcuts[key] == nil {
			t.Fatalf("voice read shortcut = %q, want %q; warnings: %v", res.voiceReadShortcut, key, res.warnings)
		}
		t.Chdir(ws)
		for _, want := range []string{"on", "off"} {
			if _, err := res.shortcuts[key](t.Context(), ext.ShortcutEditor{}); err != nil {
				t.Fatal(err)
			}
			if mode, err := voiceReadMode(); err != nil || mode != want {
				t.Fatalf("%s: mode=%q err=%v, want %q", key, mode, err, want)
			}
		}
	}
}

// EOF: "ext_voice_busy_test.go"
