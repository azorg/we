// File: "runtime_provider_test.go"

package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

// runtimeTestConfig returns a zero-config-like config that carries only the
// runtime we/minillm provider and a default model pointing at it.
func runtimeTestConfig() config.Config {
	cfg := config.Default()
	cfg.Providers = nil
	cfg.DefaultModel = "we/minillm"
	cfg.RuntimeProviders = map[string]config.Provider{
		"we": {
			API:     llm.APIOpenAICompletions,
			BaseURL: "http://127.0.0.1:11435/v1",
			Models: map[string]config.Model{
				"minillm": {Name: "we-minillm", ContextWindow: 8192},
			},
		},
	}
	return cfg
}

// TestResolveRuntimeProvider checks resolution of we/minillm and its thinking
// suffix through RuntimeProviders.
func TestResolveRuntimeProvider(t *testing.T) {
	cfg := runtimeTestConfig()
	r, err := cfg.Resolve("we/minillm")
	if err != nil {
		t.Fatalf("Resolve(we/minillm) error: %v", err)
	}
	if r.Provider != "we" || r.Model != "minillm" {
		t.Errorf("resolved = %s/%s, want we/minillm", r.Provider, r.Model)
	}
	if r.API != llm.APIOpenAICompletions {
		t.Errorf("API = %q, want %q", r.API, llm.APIOpenAICompletions)
	}
	if r.BaseURL != "http://127.0.0.1:11435/v1" {
		t.Errorf("BaseURL = %q, want http://127.0.0.1:11435/v1", r.BaseURL)
	}
	if r.ContextWindow != 8192 {
		t.Errorf("ContextWindow = %d, want 8192", r.ContextWindow)
	}
	thinking, err := cfg.Resolve("we/minillm:high")
	if err != nil {
		t.Fatalf("Resolve(we/minillm:high) error: %v", err)
	}
	if thinking.Thinking != "high" || thinking.Ref != "we/minillm:high" {
		t.Errorf("thinking resolved = %+v, want high on we/minillm", thinking)
	}
	if !cfg.IsRuntimeProvider("we") {
		t.Error("IsRuntimeProvider(we) = false, want true")
	}
	if cfg.IsRuntimeProvider("local") {
		t.Error("IsRuntimeProvider(local) = true, want false")
	}
}

// TestResolveRuntimeProviderUnknownModel checks that a runtime provider with
// an explicit model list rejects unknown model ids like a configured provider.
func TestResolveRuntimeProviderUnknownModel(t *testing.T) {
	cfg := runtimeTestConfig()
	if _, err := cfg.Resolve("we/other"); err == nil || !strings.Contains(err.Error(), `unknown model "other"`) {
		t.Fatalf("Resolve(we/other) error = %v, want unknown model", err)
	}
}

// TestListModelsSkipsRuntimeProvider checks that runtime providers are never
// listed as configured models.
func TestListModelsSkipsRuntimeProvider(t *testing.T) {
	cfg := runtimeTestConfig()
	if entries := cfg.ListModels(); len(entries) != 0 {
		t.Fatalf("ListModels = %+v, want empty with only a runtime provider", entries)
	}
	// A default-model named after an API type still resolves as an implicit
	// provider, but never when the name belongs to a runtime provider.
	implicit := config.Default()
	implicit.Providers = nil
	implicit.RuntimeProviders = map[string]config.Provider{
		"openai-completions": {API: llm.APIOpenAICompletions, BaseURL: "http://127.0.0.1:11435/v1"},
	}
	implicit.DefaultModel = "openai-completions/m"
	for _, entry := range implicit.ListModels() {
		if entry.Provider == "openai-completions" {
			t.Errorf("ListModels = %+v, want no implicit provider shadowed by a runtime provider", entry)
		}
	}
}

// TestFirstAvailableModelRefSkipsRuntimeProvider checks that default-model auto
// ignores runtime providers.
func TestFirstAvailableModelRefSkipsRuntimeProvider(t *testing.T) {
	cfg := runtimeTestConfig()
	cfg.DefaultModel = "auto"
	if _, err := cfg.Resolve(""); err == nil {
		t.Fatal("Resolve(auto) error = nil, want no configured models")
	}
	cfg.Providers = map[string]config.Provider{
		"demo": {
			API:     llm.APIOpenAICompletions,
			BaseURL: "https://example.invalid/v1",
			Models:  map[string]config.Model{"m": {}},
		},
	}
	ref, err := cfg.DefaultModelRef()
	if err != nil {
		t.Fatalf("DefaultModelRef error: %v", err)
	}
	if ref != "demo/m" {
		t.Errorf("DefaultModelRef = %q, want demo/m", ref)
	}
}

// TestValidateRejectsReservedProviderName checks that a file provider named we
// is rejected as reserved for runtime models.
func TestValidateRejectsReservedProviderName(t *testing.T) {
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"we": {
			API:     llm.APIOpenAICompletions,
			BaseURL: "http://127.0.0.1:11435/v1",
			Models:  map[string]config.Model{"minillm": {}, "m": {}},
		},
	}
	cfg.DefaultModel = "we/minillm"
	cfg.Normalize()
	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate error = nil, want reserved provider error")
	}
	if err.Error() != `config: provider name "we" is reserved for runtime models (we/minillm)` {
		t.Errorf("Validate error = %q", err.Error())
	}
}

// TestValidateAcceptsRuntimeProvider checks that a runtime provider named we
// passes validation while the file providers stay clean.
func TestValidateAcceptsRuntimeProvider(t *testing.T) {
	cfg := runtimeTestConfig()
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate error: %v", err)
	}
}

// TestSaveOmitsRuntimeProviders checks that Save and SaveModels never persist
// runtime providers.
func TestSaveOmitsRuntimeProviders(t *testing.T) {
	for _, save := range []struct {
		name string
		fn   func(string, config.Config, bool) error
	}{
		{"Save", config.Save},
		{"SaveModels", config.SaveModels},
	} {
		t.Run(save.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			cfg := runtimeTestConfig()
			cfg.DefaultModel = ""
			cfg.Normalize()
			if err := save.fn(path, cfg, true); err != nil {
				t.Fatalf("%s error: %v", save.name, err)
			}
			raw, err := os.ReadFile(config.ModelsPathFor(path))
			if err != nil {
				t.Fatalf("read models file: %v", err)
			}
			text := string(raw)
			for _, forbidden := range []string{"providers:", "we", "runtime"} {
				if strings.Contains(text, forbidden) {
					t.Errorf("models file contains %q:\n%s", forbidden, text)
				}
			}
			mf, err := config.LoadFile(path)
			if err != nil {
				t.Fatalf("LoadFile error: %v", err)
			}
			if _, exists := mf.Providers["we"]; exists {
				t.Errorf("reloaded providers contain runtime provider: %+v", mf.Providers)
			}
			if len(mf.RuntimeProviders) != 0 {
				t.Errorf("reloaded runtime providers = %+v, want none", mf.RuntimeProviders)
			}
		})
	}
}

// TestMissingSetupRuntimeProvider checks that a default model served by a
// runtime provider satisfies setup without credentials.
func TestMissingSetupRuntimeProvider(t *testing.T) {
	dir := t.TempDir()
	cfg := runtimeTestConfig()
	cfg.Normalize()
	if issue := config.MissingSetup(cfg, dir); issue != nil {
		t.Fatalf("MissingSetup = %+v, want nil for we/minillm", issue)
	}
	// Empty configuration still reports the models issue.
	empty := config.Default()
	empty.Providers = nil
	empty.DefaultModel, empty.DefaultRef = "", ""
	empty.Normalize()
	if issue := config.MissingSetup(empty, dir); issue == nil || issue.Kind != "models" {
		t.Fatalf("MissingSetup(empty) = %+v, want models issue", issue)
	}
	// A non-runtime provider without models still reports the models issue.
	bad := config.Default()
	bad.Providers = map[string]config.Provider{
		"we": {API: llm.APIOpenAICompletions, BaseURL: "http://127.0.0.1:11435/v1"},
	}
	bad.DefaultModel = "we/minillm"
	bad.Normalize()
	if issue := config.MissingSetup(bad, dir); issue == nil || issue.Kind != "models" {
		t.Fatalf("MissingSetup(file provider we) = %+v, want models issue", issue)
	}
}

// EOF: "runtime_provider_test.go"
