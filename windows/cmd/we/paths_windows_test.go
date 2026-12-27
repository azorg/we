// File: "paths_windows_test.go"

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestWindowsAgentPaths(t *testing.T) {
	// Resolve the UNC form lexically; never contact a network share.
	t.Setenv("USERPROFILE", `D:\Мой профиль`)
	for _, tc := range []struct{ dir, want string }{
		{`C:\Мой проект\агент`, `C:\Мой проект\агент\ext`},
		{`d:/Work Dir/agent/`, `d:\Work Dir\agent\ext`},
		{`//server/share/Мой проект`, filepath.FromSlash(`//server/share/Мой проект/ext`)},
		{`~/Мои данные`, `D:\Мой профиль\Мои данные\ext`},
	} {
		t.Setenv("WE_AGENT_DIR", tc.dir)
		if got := (config.Config{}).EffectiveExtensionDir(); got != tc.want {
			t.Errorf("extension directory for %q = %q, want %q", tc.dir, got, tc.want)
		}
	}
}

func TestWindowsModelsFileCase(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "MODELS.JSON")
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := config.ModelsPathFor(filepath.Join(dir, "config.yaml"))
	lower := filepath.Join(dir, "models.json")
	want := lower
	if _, err := os.Stat(lower); os.IsNotExist(err) {
		// A case-sensitive directory has no matching lowercase file.
		want = filepath.Join(dir, "models.yaml")
	} else if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("models path = %q, want %q", got, want)
	}
}

// EOF: "paths_windows_test.go"
