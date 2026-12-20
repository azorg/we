// File: "pricing_test.go"

package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestModelPricingAndEnergyConfig(t *testing.T) {
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"api": {API: "openai-completions", BaseURL: "https://example.invalid/v1", Models: map[string]Model{
			"m": {InputCost: 0.30, OutputCost: 1.20, CacheReadCost: 0.006, Currency: "USD"},
		}},
		"local": {API: "ollama", BaseURL: "http://127.0.0.1:11434", Models: map[string]Model{
			"q": {PowerWatts: 350, EnergyPriceKWh: 0.15, Currency: "USD"},
		}},
	}
	cfg.DefaultModel = "api/m"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := Save(path, cfg, true); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	m := loaded.Providers["api"].Models["m"]
	if m.InputCost != 0.30 || m.OutputCost != 1.20 || m.CacheReadCost != 0.006 || m.Currency != "USD" {
		t.Fatalf("api pricing roundtrip = %+v", m)
	}
	l := loaded.Providers["local"].Models["q"]
	if l.PowerWatts != 350 || l.EnergyPriceKWh != 0.15 {
		t.Fatalf("local energy roundtrip = %+v", l)
	}
	cfg.Providers["api"].Models["m"] = m
	bad := cfg
	bad.Providers = map[string]Provider{"api": {API: "openai-completions", Models: map[string]Model{"m": {InputCost: -1}}}}
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "non-negative") {
		t.Fatalf("negative pricing Validate = %v", err)
	}
	// ListModels exposes pricing fields.
	var found bool
	for _, e := range cfg.ListModels() {
		if e.Ref == "api/m" {
			found = true
			if e.InputCost != 0.30 || e.OutputCost != 1.20 || e.CacheReadCost != 0.006 || e.Currency != "USD" {
				t.Errorf("ModelEntry pricing = %+v", e)
			}
		}
	}
	if !found {
		t.Errorf("api/m missing from ListModels")
	}
}

func TestTuiModeConfigValidation(t *testing.T) {
	cfg := Default()
	if cfg.TuiMode != "fullscreen" {
		t.Fatalf("default TuiMode = %q", cfg.TuiMode)
	}
	for _, mode := range []string{"fullscreen", "regular", ""} {
		cfg.TuiMode = mode
		if err := cfg.Validate(); err != nil {
			t.Errorf("TuiMode %q rejected: %v", mode, err)
		}
	}
	cfg.TuiMode = "weird"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "tui-mode") {
		t.Fatalf("invalid TuiMode Validate = %v", err)
	}
}
