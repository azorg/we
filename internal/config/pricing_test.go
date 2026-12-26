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
			"q": {PowerWatts: 350, EnergyPriceKWh: 0.15, EnergyJPerToken: 2.5, Currency: "USD"},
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
	if l.PowerWatts != 350 || l.EnergyPriceKWh != 0.15 || l.EnergyJPerToken != 2.5 {
		t.Fatalf("local energy roundtrip = %+v", l)
	}
	cfg.Providers["api"].Models["m"] = m
	bad := cfg
	bad.Providers = map[string]Provider{"api": {API: "openai-completions", Models: map[string]Model{"m": {InputCost: -1}}}}
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "non-negative") {
		t.Fatalf("negative pricing Validate = %v", err)
	}
	bad.Providers = map[string]Provider{"api": {API: "openai-completions", Models: map[string]Model{"m": {EnergyJPerToken: -1}}}}
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "non-negative") {
		t.Fatalf("negative energy-j-per-token Validate = %v", err)
	}
	bad.Providers = map[string]Provider{"api": {API: "openai-completions", Models: map[string]Model{"m": {Currency: "US D"}}}}
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "currency") {
		t.Fatalf("invalid currency Validate = %v", err)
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
		if e.Ref == "local/q" && e.EnergyJPerToken != 2.5 {
			t.Errorf("ModelEntry energy-j-per-token = %+v", e)
		}
	}
	if !found {
		t.Errorf("api/m missing from ListModels")
	}
	// PatchModelEnergy sets, clears and validates fields while preserving comments.
	svc := &Service{Dir: t.TempDir()}
	if _, err := svc.Update(func(c *Config) error {
		c.Providers = map[string]Provider{"local": {API: "ollama", BaseURL: "http://127.0.0.1:11434", Models: map[string]Model{"q": {Name: "Q"}}}}
		c.DefaultModel = "local/q"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	power, price, jpt, currency := 220.0, 0.15, 4.2, "usd"
	if _, err := svc.Update(func(c *Config) error {
		return c.PatchModelEnergy("local/q", EnergyPatch{PowerWatts: &power, EnergyPriceKWh: &price, EnergyJPerToken: &jpt, Currency: &currency})
	}); err != nil {
		t.Fatal(err)
	}
	updated, err := svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	got := updated.Providers["local"].Models["q"]
	if got.PowerWatts != 220 || got.EnergyPriceKWh != 0.15 || got.EnergyJPerToken != 4.2 || got.Currency != "USD" || got.Name != "Q" {
		t.Fatalf("patched energy = %+v", got)
	}
	if _, err := svc.Update(func(c *Config) error {
		return c.PatchModelEnergy("local/q", EnergyPatch{Clear: true})
	}); err != nil {
		t.Fatal(err)
	}
	updated, err = svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	got = updated.Providers["local"].Models["q"]
	if got.PowerWatts != 0 || got.EnergyPriceKWh != 0 || got.EnergyJPerToken != 0 || got.Currency != "USD" {
		t.Fatalf("cleared energy = %+v", got)
	}
	neg := -1.0
	if _, err := svc.Update(func(c *Config) error {
		return c.PatchModelEnergy("local/q", EnergyPatch{PowerWatts: &neg})
	}); err == nil {
		t.Fatalf("negative PatchModelEnergy accepted")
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

// EOF: "pricing_test.go"
