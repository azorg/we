// File: "tls_insecure_test.go"

package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigResolveTLSInsecure(t *testing.T) {
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"p": {
			API: "ollama",
			Models: map[string]Model{
				"plain": {},
				"model": {TLSInsecure: true},
			},
		},
		"insecure": {
			API:         "ollama",
			TLSInsecure: true,
			Models: map[string]Model{
				"inherit":  {},
				"explicit": {TLSInsecure: true},
			},
		},
	}
	for _, tc := range []struct {
		ref  string
		want bool
	}{
		{"p/plain", false},
		{"p/model", true},
		{"insecure/inherit", true},
		{"insecure/explicit", true},
	} {
		r, err := cfg.Resolve(tc.ref)
		if err != nil {
			t.Fatalf("Resolve(%s): %v", tc.ref, err)
		}
		if r.TLSInsecure != tc.want {
			t.Errorf("Resolve(%s).TLSInsecure = %v want %v", tc.ref, r.TLSInsecure, tc.want)
		}
	}
	// Default configuration never disables TLS verification.
	def := Default()
	if def.Providers != nil {
		t.Fatalf("default config must not define providers")
	}
	// ListModels reflects the effective provider OR model flag.
	cfg.DefaultModel = "p/plain"
	byRef := map[string]ModelEntry{}
	for _, e := range cfg.ListModels() {
		byRef[e.Ref] = e
	}
	if byRef["p/plain"].TLSInsecure || !byRef["p/model"].TLSInsecure || !byRef["insecure/inherit"].TLSInsecure {
		t.Errorf("ListModels tls-insecure = %+v", byRef)
	}
}

func TestConfigTLSInsecureYAMLJSONRoundTripAndComments(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	modelsPath := filepath.Join(dir, "models.yaml")
	if err := os.WriteFile(configPath, []byte("theme: dark\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	modelsYAML := "# keep models comment\n" +
		"default-model: p/m\n" +
		"providers:\n" +
		"  p:\n" +
		"    api: openai-completions\n" +
		"    base-url: https://gw.example/v1\n" +
		"    tls-insecure: true\n" +
		"    models:\n" +
		"      m:\n" +
		"        tls-insecure: true\n"
	if err := os.WriteFile(modelsPath, []byte(modelsYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Providers["p"].TLSInsecure || !cfg.Providers["p"].Models["m"].TLSInsecure {
		t.Fatalf("loaded tls-insecure = %+v", cfg.Providers["p"])
	}
	if err := Save(configPath, cfg, false); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(modelsPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# keep models comment", "tls-insecure: true"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("models.yaml missing %q:\n%s", want, raw)
		}
	}
	data, err := Render(cfg, "json", false)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("json render: %v", err)
	}
	p := m["providers"].(map[string]any)["p"].(map[string]any)
	if p["tls-insecure"] != true {
		t.Errorf("json provider tls-insecure = %v", p["tls-insecure"])
	}
	if p["models"].(map[string]any)["m"].(map[string]any)["tls-insecure"] != true {
		t.Errorf("json model tls-insecure missing")
	}
	// Service update preserves comments while clearing the flag.
	svc := NewService(dir)
	if _, err := svc.Update(func(c *Config) error {
		p := c.Providers["p"]
		p.TLSInsecure = false
		m := p.Models["m"]
		m.TLSInsecure = false
		p.Models["m"] = m
		c.Providers["p"] = p
		return nil
	}); err != nil {
		t.Fatalf("service update tls-insecure: %v", err)
	}
	raw, _ = os.ReadFile(modelsPath)
	if !strings.Contains(string(raw), "# keep models comment") {
		t.Errorf("models comment lost:\n%s", raw)
	}
	if strings.Contains(string(raw), "tls-insecure: true") {
		t.Errorf("cleared tls-insecure still written:\n%s", raw)
	}
	// JSON round-trip preserves the flag.
	jsonDir := t.TempDir()
	jsonPath := filepath.Join(jsonDir, "config.json")
	cfg.Providers["p"] = Provider{API: "ollama", TLSInsecure: true, Models: map[string]Model{"m": {TLSInsecure: true}}}
	if err := Save(jsonPath, cfg, false); err != nil {
		t.Fatalf("save json config: %v", err)
	}
	jcfg, err := LoadFile(jsonPath)
	if err != nil {
		t.Fatalf("load json config: %v", err)
	}
	if !jcfg.Providers["p"].TLSInsecure || !jcfg.Providers["p"].Models["m"].TLSInsecure {
		t.Fatalf("json tls-insecure round-trip mismatch: %+v", jcfg.Providers["p"])
	}
}

func TestMenuSourceTLSInsecureFieldOps(t *testing.T) {
	src, dir := newTestMenuSource(t)
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"local": {API: "ollama", Models: map[string]Model{"m1": {}}},
	}
	cfg.DefaultModel = "local/m1"
	if err := Save(filepath.Join(dir, "config.yaml"), cfg, false); err != nil {
		t.Fatal(err)
	}
	tree := BuildMenuTree()
	for _, path := range []string{
		"models:providers.<name>.tls-insecure",
		"models:providers.<name>.models.<id>.tls-insecure",
	} {
		node, err := tree.Find(path)
		if err != nil || node == nil {
			t.Fatalf("tree missing %s: %v", path, err)
		}
		if node.ValueKind != "bool" {
			t.Errorf("%s kind = %v want bool", path, node.ValueKind)
		}
		if node.Sensitive {
			t.Errorf("%s must not be sensitive", path)
		}
	}
	for _, path := range []string{
		"models:providers.local.tls-insecure",
		"models:providers.local.models.m1.tls-insecure",
	} {
		if got, err := src.Get(path); err != nil || got != "false" {
			t.Errorf("Get(%s) = %q err=%v want false", path, got, err)
		}
		if choices, err := src.Choices(path); err != nil || len(choices) != 2 {
			t.Errorf("Choices(%s) = %v err=%v want true/false", path, choices, err)
		}
		if err := src.Set(path, "true"); err != nil {
			t.Fatalf("Set(%s) true: %v", path, err)
		}
		if got, err := src.Get(path); err != nil || got != "true" {
			t.Errorf("Get(%s) after set = %q err=%v", path, got, err)
		}
		if err := src.Set(path, "not-a-bool"); err == nil {
			t.Errorf("Set(%s) invalid value accepted", path)
		}
		if err := src.Unset(path); err != nil {
			t.Fatalf("Unset(%s): %v", path, err)
		}
		if got, err := src.Get(path); err != nil || got != "false" {
			t.Errorf("Get(%s) after unset = %q err=%v", path, got, err)
		}
	}
	loaded, err := Load(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Providers["local"].TLSInsecure || loaded.Providers["local"].Models["m1"].TLSInsecure {
		t.Errorf("unset left tls-insecure set: %+v", loaded.Providers["local"])
	}
}

func TestWizardTLSInsecureDefaultsPromptChoicesAndOptions(t *testing.T) {
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"gw": {API: "openai-completions", BaseURL: "https://gw.example/v1", TLSInsecure: true, Models: map[string]Model{"m": {TLSInsecure: true}}},
	}
	cfg.DefaultModel = "gw/m"
	defaults := WizardDefaults(cfg, "gw/m")
	if defaults["provider-tls-insecure"] != "true" || defaults["tls-insecure"] != "true" {
		t.Fatalf("wizard defaults tls-insecure = %q/%q", defaults["provider-tls-insecure"], defaults["tls-insecure"])
	}
	for _, key := range []string{"provider-tls-insecure", "tls-insecure"} {
		if prompt := WizardPrompt(key, "true"); !strings.Contains(prompt, "true") || !strings.Contains(prompt, "self-signed") {
			t.Errorf("WizardPrompt(%s) = %q", key, prompt)
		}
		if choices := WizardChoices(key); len(choices) != 2 || choices[0] != "true" || choices[1] != "false" {
			t.Errorf("WizardChoices(%s) = %v", key, choices)
		}
	}
	st := NewWizardStateForConfig(cfg, "gw/m")
	for _, key := range []string{"provider-tls-insecure", "tls-insecure"} {
		for {
			step, ok := st.Current()
			if !ok {
				t.Fatalf("wizard ended before step %s", key)
			}
			if step.Key == key {
				break
			}
			if _, _, err := st.Submit(""); err != nil {
				t.Fatalf("submit default for %s: %v", step.Key, err)
			}
		}
		if _, _, err := st.Submit("maybe"); err == nil {
			t.Errorf("wizard accepted invalid bool for %s", key)
		}
		if _, _, err := st.Submit("true"); err != nil {
			t.Fatalf("wizard submit %s: %v", key, err)
		}
	}
	opts := st.Options()
	if !opts.ProviderTLSInsecureSet || !opts.ProviderTLSInsecure || !opts.TLSInsecureSet || !opts.TLSInsecure {
		t.Errorf("wizard options tls-insecure = %+v", opts)
	}
}

func TestServiceWizardAppliesTLSInsecure(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir)
	if _, err := svc.Wizard(WizardOptions{
		Provider: "gw", API: "openai-completions", BaseURL: "https://gw.example/v1",
		Model: "m", ProviderTLSInsecureSet: true, ProviderTLSInsecure: true,
		TLSInsecureSet: true, TLSInsecure: true,
	}); err != nil {
		t.Fatalf("wizard set tls-insecure: %v", err)
	}
	cfg, err := svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Providers["gw"].TLSInsecure || !cfg.Providers["gw"].Models["m"].TLSInsecure {
		t.Fatalf("stored tls-insecure = %+v", cfg.Providers["gw"])
	}
	if _, err := svc.Wizard(WizardOptions{
		Provider: "gw", Model: "m",
		ProviderTLSInsecureSet: true, ProviderTLSInsecure: false,
		TLSInsecureSet: true, TLSInsecure: false,
	}); err != nil {
		t.Fatalf("wizard clear tls-insecure: %v", err)
	}
	cfg, err = svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["gw"].TLSInsecure || cfg.Providers["gw"].Models["m"].TLSInsecure {
		t.Fatalf("cleared tls-insecure still set: %+v", cfg.Providers["gw"])
	}
}

// EOF: "tls_insecure_test.go"
