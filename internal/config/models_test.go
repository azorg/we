// File: "models_test.go"

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func multiProviderConfig() Config {
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"anthropic": {
			API:       llm.APIAnthropicMessages,
			BaseURL:   "https://api.anthropic.com",
			AuthRef:   "anthropic",
			APIKeyEnv: "ANTHROPIC_API_KEY",
			Models: map[string]Model{
				"claude-sonnet": {Name: "Claude Sonnet", ContextWindow: 200000, MaxTokens: 8192, Thinking: true, Tools: true},
				"claude-haiku":  {Name: "Claude Haiku", ContextWindow: 200000, MaxTokens: 4096, Tools: true},
				"claude-opus":   {Name: "Claude Opus", ContextWindow: 200000, MaxTokens: 8192, Thinking: true, Tools: true},
				"claude-legacy": {Name: "Claude Legacy"},
			},
		},
		"openai": {
			API:       llm.APIOpenAICompletions,
			BaseURL:   "https://api.openai.com/v1",
			APIKeyEnv: "OPENAI_API_KEY",
			Models: map[string]Model{
				"gpt-4o":      {Name: "GPT-4o", ContextWindow: 128000, MaxTokens: 4096, Tools: true},
				"gpt-4o-mini": {Name: "GPT-4o mini", ContextWindow: 128000, MaxTokens: 4096, Tools: true},
				"o3-mini":     {Name: "o3 mini", ContextWindow: 200000, Thinking: true, Tools: true},
				"gpt-4.1":     {Name: "GPT-4.1", ContextWindow: 1000000, Tools: true},
			},
		},
		"google": {
			API:       llm.APIGoogleGenerative,
			BaseURL:   "https://generativelanguage.googleapis.com",
			APIKeyEnv: "GOOGLE_API_KEY",
			Models: map[string]Model{
				"gemini-2.5-pro":   {Name: "Gemini 2.5 Pro", ContextWindow: 1000000, Thinking: true, Tools: true},
				"gemini-2.5-flash": {Name: "Gemini 2.5 Flash", ContextWindow: 1000000, Tools: true},
				"gemini-2.0-flash": {Name: "Gemini 2.0 Flash", ContextWindow: 1000000, Tools: true},
				"gemini-1.5-pro":   {Name: "Gemini 1.5 Pro"},
			},
		},
		"local": {
			API:     llm.APIOllama,
			BaseURL: "http://localhost:11434",
			Models: map[string]Model{
				"llama3.1":      {Name: "Llama 3.1", Tools: true},
				"qwen2.5-coder": {Name: "Qwen 2.5 Coder", Tools: true},
				"mistral":       {Name: "Mistral"},
				"gpt-oss:20b":   {Name: "GPT OSS 20B", Tools: true},
			},
		},
	}
	cfg.DefaultModel = "anthropic/claude-sonnet:high"
	return cfg
}

func Test_MultiProviderFourAPIsSixteenModelsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_MODEL", "")
	t.Setenv("WE_PROVIDER", "")
	cfg := multiProviderConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if entries := cfg.ListModels(); len(entries) < 16 {
		t.Fatalf("ListModels = %d, want >= 16", len(entries))
	} else {
		apis := map[string]bool{}
		for _, e := range entries {
			apis[e.API] = true
		}
		if len(apis) < 4 {
			t.Errorf("APIs = %v, want >= 4 types", apis)
		}
	}
	for _, name := range []string{"config.yaml", "config.json"} {
		path := filepath.Join(dir, name)
		if err := Save(path, cfg, false); err != nil {
			t.Fatalf("Save %s: %v", name, err)
		}
		loaded, err := Load(path)
		if err != nil {
			t.Fatalf("Load %s: %v", name, err)
		}
		if loaded.DefaultModel != "anthropic/claude-sonnet:high" {
			t.Errorf("%s default-model = %q", name, loaded.DefaultModel)
		}
		if len(loaded.Providers) != 4 {
			t.Errorf("%s providers = %d, want 4", name, len(loaded.Providers))
		}
		if len(loaded.ListModels()) != 16 {
			t.Errorf("%s models = %d, want 16", name, len(loaded.ListModels()))
		}
	}
	r, err := cfg.Resolve("")
	if err != nil {
		t.Fatalf("Resolve default: %v", err)
	}
	if r.Provider != "anthropic" || r.Model != "claude-sonnet" || r.Thinking != "high" ||
		r.API != llm.APIAnthropicMessages || r.BaseURL != "https://api.anthropic.com" {
		t.Errorf("resolved default = %+v", r)
	}
	if r.MaxTokens != 8192 || !r.ModelConfig.Tools || !r.ModelConfig.Thinking {
		t.Errorf("resolved model metadata = %+v", r)
	}
	r2, err := cfg.Resolve("local/gpt-oss:20b:medium")
	if err != nil {
		t.Fatalf("Resolve ollama colon model: %v", err)
	}
	if r2.Provider != "local" || r2.Model != "gpt-oss:20b" || r2.Thinking != "medium" || r2.API != llm.APIOllama {
		t.Errorf("resolved ollama = %+v", r2)
	}
	if _, err := cfg.Resolve("anthropic/unknown-model"); err == nil {
		t.Errorf("unknown model resolved without error")
	}
	if _, err := cfg.Resolve("missing/model"); err == nil {
		t.Errorf("unknown provider resolved without error")
	}
}

func Test_LegacySingleProviderKeysRejected(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	path := filepath.Join(dir, "config.yaml")
	legacy := `provider: anthropic-messages
model: claude-test
base-url: https://example.invalid/anthropic
permission-mode: ask
max-tokens: 1024
max-steps: 5
log-level: info
`
	if err := os.WriteFile(path, []byte(legacy), 0o640); err != nil {
		t.Fatalf("write legacy: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load legacy keys: %v", err)
	}
	if cfg.DefaultModel != "" || cfg.DefaultRef != "" {
		t.Errorf("legacy keys must not populate model selection: %+v", cfg)
	}
	for _, key := range []string{"provider", "model", "base-url"} {
		found := false
		for _, w := range cfg.Warnings {
			if strings.Contains(w, `unknown key "`+key+`"`) {
				found = true
			}
		}
		if !found {
			t.Errorf("missing unknown-key warning for %q: %v", key, cfg.Warnings)
		}
	}
	if _, err := cfg.Resolve(""); err == nil {
		t.Errorf("legacy single-provider config resolved without providers")
	}
	if err := Save(filepath.Join(dir, "config.json"), cfg, true); err != nil {
		t.Fatalf("Save JSON: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	for _, key := range []string{`"provider"`, `"model"`, `"base-url"`} {
		if strings.Contains(string(data), key) {
			t.Errorf("saved config contains legacy key %s:\n%s", key, data)
		}
	}
}

func Test_LegacySingleProviderKeysInModelsRejected(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	legacy := `provider: anthropic-messages
model: claude-test
base-url: https://example.invalid/anthropic
default-model: local/m1
providers:
  local:
    api: ollama
    models:
      m1: {}
`
	if err := os.WriteFile(filepath.Join(dir, "models.yaml"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load legacy models: %v", err)
	}
	for _, key := range []string{"provider", "model", "base-url"} {
		found := false
		for _, w := range cfg.Warnings {
			if strings.Contains(w, `unknown key "`+key+`"`) {
				found = true
			}
		}
		if !found {
			t.Errorf("missing unknown-key warning for %q: %v", key, cfg.Warnings)
		}
	}
	if r, err := cfg.Resolve(""); err != nil || r.Ref != "local/m1" {
		t.Fatalf("resolve configured model = %+v err=%v", r, err)
	}
	if err := Save(filepath.Join(dir, "config.yaml"), cfg, true); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
	for _, key := range []string{"provider:", "model:", "base-url:\n"} {
		if strings.Contains("\n"+string(raw), "\n"+key) {
			t.Errorf("rewritten models.yaml contains legacy key %q:\n%s", key, raw)
		}
	}
}

func Test_SaveOmitsLegacySingleProviderKeys(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	svc := &Service{Dir: dir}
	if _, err := svc.Wizard(WizardOptions{
		Provider: "local", API: "ollama", BaseURL: "http://127.0.0.1:11434",
		Model: "m1", SetDefault: true,
	}); err != nil {
		t.Fatalf("Wizard: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := "\n" + string(raw)
	for _, key := range []string{"provider:", "model:", "base-url:"} {
		if strings.Contains(text, "\n"+key) {
			t.Errorf("models.yaml contains legacy top-level key %q:\n%s", key, raw)
		}
	}
	for _, want := range []string{"\ndefault-model: local/m1", "\nproviders:", "\n      m1:"} {
		if !strings.Contains(text, want) {
			t.Errorf("models.yaml missing %q:\n%s", want, raw)
		}
	}
}

func Test_ServiceProviderModelOperationsAndCredential(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	svc := &Service{Dir: dir}
	cfg, err := svc.Wizard(WizardOptions{
		Provider:      "local",
		API:           "ollama",
		BaseURL:       "http://127.0.0.1:11434",
		Model:         "llama3.1",
		Name:          "Llama 3.1",
		ContextWindow: 131072,
		Tools:         true,
		SetDefault:    true,
		APIKey:        "sekret-key",
	})
	if err != nil {
		t.Fatalf("Wizard: %v", err)
	}
	if cfg.DefaultModel != "local/llama3.1" {
		t.Errorf("DefaultModel = %q", cfg.DefaultModel)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); !os.IsNotExist(err) {
		t.Errorf("wizard created config.yaml (err=%v)", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if err != nil {
		t.Fatalf("read models: %v", err)
	}
	if strings.Contains(string(raw), "sekret-key") {
		t.Errorf("API key leaked into models file")
	}
	if !strings.Contains(string(raw), "# ") {
		t.Errorf("models comments missing")
	}
	info, err := os.Stat(AuthPath(dir))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("auth file (%s) mode = %v err=%v", AuthPath(dir), info.Mode().Perm(), err)
	}
	if filepath.Base(AuthPath(dir)) != "auth.yaml" {
		t.Errorf("new auth store should default to YAML, got %s", AuthPath(dir))
	}
	if key, err := LoadAPIKey(dir, "local"); err != nil || key != "sekret-key" {
		t.Errorf("stored key = %q err=%v", key, err)
	}
	// Second provider with multiple models.
	if _, err := svc.Update(func(c *Config) error {
		if err := c.AddProvider("openai", Provider{API: "openai", BaseURL: "https://api.openai.com/v1", APIKeyEnv: "OPENAI_API_KEY"}); err != nil {
			return err
		}
		for i := 0; i < 20; i++ {
			id := fmt.Sprintf("model-%02d", i)
			if err := c.AddModel("openai", id, Model{Name: id, Tools: true}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("Update add models: %v", err)
	}
	cfg, err = svc.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.ListModels()) != 21 {
		t.Errorf("models = %d, want 21", len(cfg.ListModels()))
	}
	if _, err := svc.Update(func(c *Config) error { return c.SetDefaultModel("openai/model-05") }); err != nil {
		t.Fatalf("SetDefaultModel: %v", err)
	}
	if _, err := svc.Update(func(c *Config) error { return c.RemoveModel("openai", "model-05") }); err == nil {
		t.Errorf("removing default model succeeded")
	}
	if _, err := svc.Update(func(c *Config) error { return c.RemoveProvider("openai") }); err == nil {
		t.Errorf("removing default provider succeeded")
	}
	if _, err := svc.Update(func(c *Config) error { return c.RemoveModel("openai", "model-06") }); err != nil {
		t.Fatalf("RemoveModel: %v", err)
	}
	if _, err := svc.Update(func(c *Config) error {
		api, ok := c.Providers["local"]
		if !ok {
			return fmt.Errorf("missing local provider")
		}
		api.BaseURL = "http://localhost:9999"
		return c.UpdateProvider("local", api)
	}); err != nil {
		t.Fatalf("UpdateProvider: %v", err)
	}
	if _, err := svc.Update(func(c *Config) error {
		m, ok := c.Providers["local"].Models["llama3.1"]
		if !ok {
			return fmt.Errorf("missing model")
		}
		m.MaxTokens = 4096
		m.Thinking = true
		return c.UpdateModel("local", "llama3.1", m)
	}); err != nil {
		t.Fatalf("UpdateModel: %v", err)
	}
	cfg, _ = svc.Load()
	rows := cfg.ListProviders()
	if len(rows) != 2 {
		t.Errorf("providers = %d, want 2 (%+v)", len(rows), rows)
	}
	m := cfg.Providers["local"].Models["llama3.1"]
	if m.MaxTokens != 4096 || !m.Thinking || m.Name != "Llama 3.1" || m.ContextWindow != 131072 {
		t.Errorf("edited model lost fields: %+v", m)
	}
}

func Test_ResolveAPIKeyPrecedence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("CUSTOM_TOKEN", "from-custom")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	if err := SaveAPIKey(dir, "openai", "stored-key"); err != nil {
		t.Fatalf("SaveAPIKey: %v", err)
	}
	r := Resolved{Provider: "openai", API: llm.APIOpenAICompletions, APIKeyEnv: "CUSTOM_TOKEN"}
	if key, err := ResolveAPIKey(r, dir); err != nil || key != "from-custom" {
		t.Errorf("custom env key = %q err=%v", key, err)
	}
	r.APIKeyEnv = "MISSING_TOKEN"
	if key, err := ResolveAPIKey(r, dir); err != nil || key != "stored-key" {
		t.Errorf("stored key = %q err=%v", key, err)
	}
	t.Setenv("OPENAI_API_KEY", "conventional")
	if key, err := ResolveAPIKey(r, dir); err != nil || key != "conventional" {
		t.Errorf("conventional env key = %q err=%v", key, err)
	}
}

func Test_ServicePreservesCommentsAndUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `# user comment at top
provider: anthropic-messages
model: claude-test
# keep this comment
permission-mode: accept-edits
max-tokens: 2048
max-steps: 20
log-level: info
unknown-section:
  keep: me
`
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
		t.Fatalf("write: %v", err)
	}
	svc := &Service{Dir: dir, Path: path}
	if _, err := svc.Update(func(c *Config) error {
		if err := c.AddProvider("local", Provider{API: "ollama", BaseURL: "http://localhost:11434"}); err != nil {
			return err
		}
		return c.AddModel("local", "llama3.1", Model{Name: "Llama 3.1"})
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	text := string(raw)
	for _, want := range []string{"# user comment at top", "# keep this comment", "unknown-section:", "keep: me"} {
		if !strings.Contains(text, want) {
			t.Errorf("saved config missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "providers:") || strings.Contains(text, "default-model:") {
		t.Errorf("model/provider keys still in config.yaml:\n%s", text)
	}
	modelsData, err := os.ReadFile(ModelsPathFor(path))
	if err != nil {
		t.Fatalf("read models file: %v", err)
	}
	for _, want := range []string{"default-model:", "providers:", "local:"} {
		if !strings.Contains(string(modelsData), want) {
			t.Errorf("models.yaml missing %q:\n%s", want, modelsData)
		}
	}
}

func TestParseTokenCount(t *testing.T) {
	cases := map[string]int{
		"1000000": 1000000,
		"130K":    130000,
		"130k":    130000,
		"1M":      1000000,
		"1m":      1000000,
		"1.5M":    1500000,
		"0.5K":    500,
		"0":       0,
		" 2m ":    2000000,
	}
	for in, want := range cases {
		got, err := ParseTokenCount(in)
		if err != nil || got != want {
			t.Errorf("ParseTokenCount(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "-1", "1G", "1.2.3M", "K"} {
		if got, err := ParseTokenCount(bad); err == nil {
			t.Errorf("ParseTokenCount(%q) = %d, want error", bad, got)
		}
	}
}

// EOF: "models_test.go"
