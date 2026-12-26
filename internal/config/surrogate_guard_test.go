// File: "surrogate_guard_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactionSurrogateGuardValidation(t *testing.T) {
	for _, value := range []string{"", "auto", "off", "warn", "reject"} {
		cfg := Default()
		cfg.Redaction.SurrogateGuard = value
		if err := cfg.Validate(); err != nil {
			t.Errorf("surrogate-guard %q rejected: %v", value, err)
		}
	}
	cfg := Default()
	cfg.Redaction.SurrogateGuard = "bogus"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "redaction.surrogate-guard") {
		t.Errorf("bogus surrogate-guard accepted: %v", err)
	}
}

func TestStrictConfigAcceptsRedactionLibrariesDictionariesGuard(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	data := "strict-config: true\nredaction:\n  surrogate-guard: reject\n  libraries: [lib.yaml]\n  dictionaries:\n    names: [Ivan]\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatalf("strict config rejected redaction fields: %v", err)
	}
}

func TestEffectiveRedactionLibrariesSettingsFile(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.Redaction.Libraries = []string{"extra.yaml"}
	useEmbedded, libs := EffectiveRedactionLibraries(cfg, dir)
	if !useEmbedded || len(libs) != 1 || libs[0] != "extra.yaml" {
		t.Fatalf("absent settings file: embedded=%v libs=%v", useEmbedded, libs)
	}
	path := RedactionTemplatesPath(dir)
	if err := os.WriteFile(path, []byte("version: 1\ntemplates: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	useEmbedded, libs = EffectiveRedactionLibraries(cfg, dir)
	if useEmbedded || len(libs) != 2 || libs[0] != path || libs[1] != "extra.yaml" {
		t.Fatalf("existing settings file: embedded=%v libs=%v", useEmbedded, libs)
	}
}

// EOF: "surrogate_guard_test.go"
