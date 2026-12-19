// File: "config_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_DefaultAndLoadMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if cfg.Provider != "opencode-go" || cfg.Model != "deepseek-v4.1-flash" || cfg.MaxTokens != 2048 {
		t.Errorf("defaults = %+v", cfg)
	}
}

func Test_SaveLoadYAMLCommentsAndReset(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	path := filepath.Join(dir, "config.yaml")
	if err := Save(path, Default(), false); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved: %v", err)
	}
	if !strings.Contains(string(data), "LLM provider identifier") {
		t.Errorf("YAML comments missing:\n%s", data)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Provider != "opencode-go" {
		t.Fatalf("Load saved = %+v err=%v", cfg, err)
	}
	if err := Migrate(path, true, false); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	removed, err := Reset(dir)
	if err != nil || len(removed) == 0 {
		t.Fatalf("Reset removed=%v err=%v", removed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("config still exists after reset")
	}
}

func Test_EnvOverrides(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_MODEL", "custom-model")
	t.Setenv("WE_MAX_STEPS", "7")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Model != "custom-model" || cfg.MaxSteps != 7 {
		t.Errorf("env overrides = %+v", cfg)
	}
}

func Test_AuthRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := SaveAPIKey(dir, "opencode-go", "secret-key"); err != nil {
		t.Fatalf("SaveAPIKey: %v", err)
	}
	key, err := LoadAPIKey(dir, "opencode-go")
	if err != nil || key != "secret-key" {
		t.Fatalf("LoadAPIKey = %q err=%v", key, err)
	}
	info, err := os.Stat(AuthPath(dir))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("auth mode = %v err=%v", info.Mode().Perm(), err)
	}
	if err := DeleteAPIKey(dir, "opencode-go"); err != nil {
		t.Fatalf("DeleteAPIKey: %v", err)
	}
	if ok, err := HasAPIKey(dir, "opencode-go"); err != nil || ok {
		t.Errorf("HasAPIKey after delete = %v err=%v", ok, err)
	}
}

func Test_RenderJSON(t *testing.T) {
	data, err := Render(Default(), "json", true)
	if err != nil || !strings.Contains(string(data), "\"provider\"") {
		t.Errorf("Render JSON = %q err=%v", data, err)
	}
}

// EOF: "config_test.go"
