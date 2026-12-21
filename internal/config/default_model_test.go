// File: "default_model_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func specialTestConfig() Config {
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"p1": {API: llm.APIOllama, Models: map[string]Model{
			"m2": {}, "m1": {},
		}},
		"p2": {API: llm.APIOpenAICompletions, Models: map[string]Model{
			"b": {}, "a": {},
		}},
	}
	if err := cfg.SetDefaultModel("p1/m2"); err != nil {
		panic(err)
	}
	return cfg
}

func TestDefaultModelSpecialSelectors(t *testing.T) {
	cfg := specialTestConfig()
	if cfg.DefaultModel != "p1/m2" || cfg.DefaultRef != "" {
		t.Fatalf("explicit default = %+v", cfg)
	}
	if err := cfg.SetDefaultModel("last"); err != nil {
		t.Fatalf("set last: %v", err)
	}
	if cfg.DefaultModel != "last" || cfg.DefaultRef != "p1/m2" {
		t.Errorf("last selector lost fallback: %+v", cfg)
	}
	if r, err := cfg.Resolve(""); err != nil || r.Ref != "p1/m2" {
		t.Errorf("last initial resolve = %+v err=%v", r, err)
	}
	cfg.LastModel = "p2/a"
	if r, err := cfg.Resolve(""); err != nil || r.Ref != "p2/a" {
		t.Errorf("last recorded resolve = %+v err=%v", r, err)
	}
	// Unavailable last falls back to the explicit default model.
	cfg.LastModel = "p2/missing"
	if r, err := cfg.Resolve(""); err != nil || r.Ref != "p1/m2" {
		t.Errorf("last fallback resolve = %+v err=%v", r, err)
	}

	if err := cfg.SetDefaultModel("default"); err != nil {
		t.Fatalf("set default: %v", err)
	}
	if r, err := cfg.Resolve(""); err != nil || r.Ref != "p1/m2" {
		t.Errorf("default selector resolve = %+v err=%v", r, err)
	}
	if err := cfg.SetDefaultModel("auto"); err != nil {
		t.Fatalf("set auto: %v", err)
	}
	if r, err := cfg.Resolve(""); err != nil || r.Ref != "p1/m1" {
		t.Errorf("auto selector resolve = %+v err=%v", r, err)
	}

	// Empty configuration has no implicit provider/model defaults.
	empty := Config{}
	if _, err := empty.Resolve(""); err == nil || !strings.Contains(err.Error(), "no model configured") {
		t.Errorf("empty resolve err = %v", err)
	}
	if _, err := (Config{DefaultModel: "default"}).Resolve(""); err == nil || !strings.Contains(err.Error(), "no default model") {
		t.Errorf("empty default selector err = %v", err)
	}

	// Unknown values are rejected with a clear error listing valid forms.
	if err := cfg.SetDefaultModel("bogus"); err == nil || !strings.Contains(err.Error(), "last, default, or auto") {
		t.Errorf("SetDefaultModel(bogus) err = %v", err)
	}
	cfg.DefaultModel = "bogus"
	if _, err := cfg.Resolve(""); err == nil || !strings.Contains(err.Error(), "last, default, or auto") {
		t.Errorf("Resolve(bogus) err = %v", err)
	}
}

func TestExplicitDefaultModelClearsPersistedDefaultRef(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	cfg := specialTestConfig()
	if err := cfg.SetDefaultModel("last"); err != nil {
		t.Fatalf("set last: %v", err)
	}
	if err := Save(path, cfg, false); err != nil {
		t.Fatalf("Save selector: %v", err)
	}
	rawModels, err := os.ReadFile(ModelsPathFor(path))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawModels), "default-ref: p1/m2") {
		t.Fatalf("selector did not persist default-ref:\n%s", rawModels)
	}
	svc := &Service{Dir: dir, Path: path}
	if _, err := svc.Update(func(c *Config) error { return c.SetDefaultModel("p1/m1") }); err != nil {
		t.Fatalf("explicit default update: %v", err)
	}
	rawModels, err = os.ReadFile(ModelsPathFor(path))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawModels), "default-ref:") {
		t.Errorf("explicit default-model kept stale default-ref:\n%s", rawModels)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.DefaultModel != "p1/m1" || loaded.DefaultRef != "" {
		t.Errorf("loaded explicit default = %q / ref %q", loaded.DefaultModel, loaded.DefaultRef)
	}
}

func TestRecordLastModelPersistenceAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	path := filepath.Join(dir, "config.yaml")
	cfg := specialTestConfig()
	if err := cfg.SetDefaultModel("last"); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, cfg, false); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := RecordLastModel(dir, "p2/a"); err != nil {
		t.Fatalf("RecordLastModel: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.DefaultModel != "last" || loaded.LastModel != "p2/a" || loaded.DefaultRef != "p1/m2" {
		t.Errorf("loaded = %+v", loaded)
	}
	if r, err := loaded.Resolve(""); err != nil || r.Ref != "p2/a" {
		t.Errorf("resolved last = %+v err=%v", r, err)
	}
	rawConfig, _ := os.ReadFile(path)
	if strings.Contains(string(rawConfig), "last-model:") || strings.Contains(string(rawConfig), "default-model:") {
		t.Errorf("model keys leaked into config.yaml:\n%s", rawConfig)
	}
	rawModels, _ := os.ReadFile(ModelsPathFor(path))
	if !strings.Contains(string(rawModels), "last-model: p2/a") || !strings.Contains(string(rawModels), "default-ref: p1/m2") || !strings.Contains(string(rawModels), "providers:") {
		t.Errorf("models.yaml missing persisted last-model/default-ref/providers:\n%s", rawModels)
	}
}

func TestWizardDefaultModelSpecial(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	svc := &Service{Dir: dir}
	cfg, err := svc.Wizard(WizardOptions{
		Provider:     "local",
		API:          "ollama",
		BaseURL:      "http://127.0.0.1:11434",
		Model:        "llama3.1",
		SetDefault:   true,
		DefaultModel: "last",
	})
	if err != nil {
		t.Fatalf("Wizard: %v", err)
	}
	if cfg.DefaultModel != "last" {
		t.Errorf("wizard default-model = %q, want last", cfg.DefaultModel)
	}
	if r, err := cfg.Resolve(""); err != nil || r.Ref != "local/llama3.1" {
		t.Errorf("wizard fallback resolve = %+v err=%v", r, err)
	}
	// Explicit selection records last-model for subsequent launches.
	if _, err := svc.Update(func(c *Config) error { return c.SetDefaultModel("local/llama3.1") }); err != nil {
		t.Fatal(err)
	}
	loaded, err := svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.LastModel != "local/llama3.1" {
		t.Errorf("explicit SetDefaultModel LastModel = %q", loaded.LastModel)
	}
}

// EOF: "default_model_test.go"
