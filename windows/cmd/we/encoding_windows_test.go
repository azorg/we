// File: "encoding_windows_test.go"

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestWindowsSettingsUTF8CRLF(t *testing.T) {
	const initial = "Мои сессии"
	const updated = "Архив отчётов"
	for _, tc := range []struct {
		name string
		data string
	}{
		{"config.yaml", "session-dir: \"" + initial + "\"\r\n"},
		{"config.json", "{\r\n  \"session-dir\": \"" + initial + "\"\r\n}\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.name)
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.LoadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.SessionDir != initial {
				t.Fatalf("loaded session-dir = %q, want %q", cfg.SessionDir, initial)
			}
			cfg.SessionDir = updated
			if err := config.SaveSettings(path, cfg, true); err != nil {
				t.Fatal(err)
			}
			got, err := config.LoadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got.SessionDir != updated {
				t.Fatalf("saved session-dir = %q, want %q", got.SessionDir, updated)
			}
		})
	}
}

// EOF: "encoding_windows_test.go"
