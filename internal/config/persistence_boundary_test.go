// File: "persistence_boundary_test.go"

package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeBoundaryFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateSplitsLegacyModelsAndPreservesSettings(t *testing.T) {
	for _, tc := range []struct{ name, original string }{
		{ConfigFileName, "# Local model selection\n# DefaultModel selects the default model\ndefault-model: local/base\n# Provider catalog\nproviders:\n  local:\n    api: ollama\n    models:\n      base: {}\n# Display preference\ntheme: dark\nfuture-setting: keep\n"},
		{ConfigJSONName, `{"default-model":"local/base","providers":{"local":{"api":"ollama","models":{"base":{}}}},"theme":"dark","future-setting":"keep"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.name)
			writeBoundaryFixture(t, path, tc.original)
			if err := Migrate(path, true, true); err != nil {
				t.Fatal(err)
			}
			if got := readTestFile(t, path+".bak"); got != tc.original {
				t.Fatalf("backup = %q; want original bytes", got)
			}
			settings := readTestFile(t, path)
			for _, absent := range []string{"default-model", "providers", "DefaultModel selects"} {
				if strings.Contains(settings, absent) {
					t.Errorf("migrated settings retained %q", absent)
				}
			}
			for _, want := range []string{"future-setting", "keep", "theme", "dark", "permission-mode"} {
				if !strings.Contains(settings, want) {
					t.Errorf("migrated settings missing %q", want)
				}
			}
			if tc.name == ConfigFileName {
				for _, comment := range []string{"# Local model selection", "# Provider catalog", "# Display preference"} {
					if !strings.Contains(settings, comment) {
						t.Errorf("lost user comment %q", comment)
					}
				}
			}
			cfg, err := LoadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Theme != "dark" || cfg.DefaultModel != "local/base" || cfg.Providers["local"].API != "ollama" {
				t.Fatalf("migration changed effective values: theme=%q default=%q", cfg.Theme, cfg.DefaultModel)
			}
			if _, exists := cfg.Providers["local"].Models["base"]; !exists {
				t.Fatal("migration lost the configured model")
			}
		})
	}
}

func TestRemoveKeyPathsJSONLeavesUnaddressedData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	const original = `{"options":{"remove":1,"keep":2},"scalar":true,"literal.key":"unchanged"}`
	writeBoundaryFixture(t, path, original)
	if err := removeKeyPaths(path, "scalar.child", "missing.child", "options.unknown"); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, path); got != original {
		t.Fatalf("removing absent paths rewrote file: %q", got)
	}
	if err := removeKeyPaths(path, "options.remove", "missing"); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(readTestFile(t, path)), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"options": map[string]any{"keep": float64(2)}, "scalar": true, "literal.key": "unchanged"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("after removing a nested key: got %v, want %v", got, want)
	}

	const malformed = `{"options":`
	writeBoundaryFixture(t, path, malformed)
	if err := removeKeyPaths(path, "options.remove"); err == nil {
		t.Fatal("expected malformed JSON to be rejected")
	}
	if got := readTestFile(t, path); got != malformed {
		t.Fatalf("failed cleanup rewrote malformed JSON: %q", got)
	}
}

func TestStoreUsesDefaultsThenPersistsExistingSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_THEME", "light")
	store := NewStore("")
	if store.Dir != dir || NewStore("explicit").Dir != "explicit" {
		t.Fatal("store directory did not honor default or explicit selection")
	}
	cfg, err := store.Load("")
	if err != nil || cfg.Theme != "light" {
		t.Fatalf("empty store load: theme=%q, %v", cfg.Theme, err)
	}
	input := filepath.Join(dir, ConfigAltYAMLName)
	const original = "theme: dark\nmax-steps: 12\n"
	writeBoundaryFixture(t, input, original)
	t.Setenv("WE_THEME", "")
	t.Setenv("WE_MAX_STEPS", "")
	for _, path := range []string{"", input} {
		cfg, err := store.Load(path)
		if err != nil || cfg.Theme != "dark" || cfg.MaxSteps != 12 {
			t.Fatalf("store load %q: theme=%q, max steps=%d, %v", path, cfg.Theme, cfg.MaxSteps, err)
		}
	}
	output := filepath.Join(t.TempDir(), ConfigJSONName)
	if err := store.Save(output, true); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadFile(output)
	if err != nil || cfg.Theme != "dark" || cfg.MaxSteps != 12 {
		t.Fatalf("saved store: theme=%q, max steps=%d, %v", cfg.Theme, cfg.MaxSteps, err)
	}
	if got := readTestFile(t, input); got != original {
		t.Fatalf("store save rewrote the source: %q", got)
	}
}

// EOF: "persistence_boundary_test.go"
