// File: "unknown_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnknownKeysWarnAndStrictFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	data := "theme: dark\nunknown-section:\n  keep: me\nredaction:\n  disable: false\n  bogus: 1\nui:\n  lang: en\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("non-strict Load: %v", err)
	}
	if len(cfg.Warnings) != 2 {
		t.Fatalf("warnings = %v, want 2", cfg.Warnings)
	}
	joined := strings.Join(cfg.Warnings, "\n")
	for _, want := range []string{"unknown-section", "redaction.bogus"} {
		if !strings.Contains(joined, want) {
			t.Errorf("warning missing %q: %s", want, joined)
		}
	}

	// strict-config in the file turns unknown keys into errors.
	if err := os.WriteFile(path, []byte("strict-config: true\n"+data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("strict file Load err = %v", err)
	}

	// WE_STRICT_CONFIG enables strict mode without a config field.
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_STRICT_CONFIG", "true")
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "strict mode") {
		t.Fatalf("strict env Load err = %v", err)
	}
}

func TestUnknownKeysModelsAndKnownOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("theme: dark\nredaction:\n  disable: false\n  tags:\n    x: CUSTOM\ncompaction:\n  enabled: true\nui:\n  lang: auto\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || len(cfg.Warnings) != 0 {
		t.Fatalf("known config Load warnings=%v err=%v", cfg.Warnings, err)
	}
	mp := filepath.Join(dir, "models.yaml")
	if err := os.WriteFile(mp, []byte("default-model: mock/m1\nbogus-model-key: 1\nproviders:\n  mock:\n    api: openai-completions\n    arbitrary-provider-field: ok\n    models:\n      m1: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(path)
	if err != nil {
		t.Fatalf("models Load: %v", err)
	}
	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], "bogus-model-key") {
		t.Fatalf("models warnings = %v", cfg.Warnings)
	}
}

// EOF: "unknown_test.go"
