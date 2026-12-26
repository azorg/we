// File: "energy_test.go"

package tui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/calibrate"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

func TestTUIWizardPricingAndLocalEnergySteps(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	input := strings.Join([]string{
		"/models add", "cloud", "openai-completions", "https://example.invalid/v1", "", "", "m", "", "", "Cloud M", "1000000", "32768", "", "", "",
		"1", "0.30", "1.20", "0.006", "", "USD", "Y",
		"/models add", "local", "openai-completions", "http://127.0.0.1:18030/v1", "", "", "q", "", "", "Local Q", "131072", "8192", "true", "true", "",
		"2", "220", "0.15", "USD", "4.2", "n",
		"/quit",
	}, "\n") + "\n"
	var out strings.Builder
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), ModelRef: "m", Mode: core.PermissionChat,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "wizard saved: provider=cloud") || !strings.Contains(out.String(), "wizard saved: provider=local") {
		t.Fatalf("wizard output = %q", out.String())
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	cm := cfg.Providers["cloud"].Models["m"]
	if cm.InputCost != 0.30 || cm.OutputCost != 1.20 || cm.CacheReadCost != 0.006 || cm.Currency != "USD" || cm.ContextWindow != 1000000 || cm.MaxTokens != 32768 || cm.Thinking || cm.Tools {
		t.Fatalf("cloud wizard model = %+v", cm)
	}
	lm := cfg.Providers["local"].Models["q"]
	if lm.PowerWatts != 220 || lm.EnergyPriceKWh != 0.15 || lm.EnergyJPerToken != 4.2 || lm.Currency != "USD" || lm.ContextWindow != 131072 || lm.MaxTokens != 8192 || !lm.Thinking || !lm.Tools {
		t.Fatalf("local wizard model = %+v", lm)
	}
	if cfg.DefaultModel != "cloud/m" {
		t.Fatalf("wizard n changed default-model: %q", cfg.DefaultModel)
	}
	if _, err := os.Stat(filepath.Join(agentDir, "models.yaml")); err != nil {
		t.Fatalf("models.yaml missing: %v", err)
	}
}

func TestTUIWizardUpdatesExistingModelOnEnterAndEdit(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc := &config.Service{Dir: agentDir}
	if _, err := svc.Wizard(config.WizardOptions{
		Provider: "opencode-go", API: "anthropic-messages", BaseURL: "http://127.0.0.1:1",
		Model: "deepseek-v4.1-flash", Name: "DeepSeek V4.1 Flash",
		ContextWindow: 1000000, MaxTokens: 32768, Thinking: true, Tools: true,
		InputCost: 0.30, OutputCost: 1.20, CacheReadCost: 0.006, Currency: "USD",
		SetDefault: true,
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	s := &session{cfg: cfg, mode: core.PermissionChat, modelRef: "opencode-go/deepseek-v4.1-flash", opts: Options{WorkDir: ws}}
	s.startWizard()
	for key, want := range map[string]string{
		"provider":       "Provider name [opencode-go]:",
		"model":          "Model id [deepseek-v4.1-flash]:",
		"context-window": "Context window tokens [1000000] (Enter=keep; 0=unset; K/M ok):",
		"pricing":        "Pricing (1=cloud, 2=local, 3=skip) [1]:",
		"save":           "Save and set default? [Y/last/default/auto/n] [Y]:",
	} {
		found := false
		for _, st := range s.wizardSteps {
			if st.Key == key {
				found = true
				if st.Prompt != want {
					t.Errorf("prompt %s = %q, want %q", key, st.Prompt, want)
				}
			}
		}
		if !found {
			t.Errorf("wizard step %s missing", key)
		}
	}
	// Enter on every step preserves all existing values.
	for i := 0; i < 30 && s.wizard; i++ {
		s.handleWizardInput("")
	}
	if s.wizard {
		t.Fatal("wizard did not finish on Enter-only update")
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["opencode-go"].Models["deepseek-v4.1-flash"]
	if m.Name != "DeepSeek V4.1 Flash" || m.ContextWindow != 1000000 || m.MaxTokens != 32768 || !m.Thinking || !m.Tools || m.InputCost != 0.30 || m.OutputCost != 1.20 || m.CacheReadCost != 0.006 || m.Currency != "USD" {
		t.Fatalf("Enter-only update changed model: %+v", m)
	}
	// Typing new values updates only those fields; Enter keeps the rest.
	s = &session{cfg: cfg, mode: core.PermissionChat, modelRef: "opencode-go/deepseek-v4.1-flash", opts: Options{WorkDir: ws}}
	s.startWizard()
	answers := []string{"", "", "", "", "", "", "", "", "DeepSeek V4.1 Flash (updated)", "2m", "64K", "false", "false", "", "", "0.5", "", "", "", "", ""}
	for i, ans := range answers {
		if !s.wizard {
			t.Fatalf("wizard ended before answer %d", i)
		}
		s.handleWizardInput(ans)
	}
	if s.wizard {
		t.Fatal("wizard did not finish after edits")
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m = cfg.Providers["opencode-go"].Models["deepseek-v4.1-flash"]
	if m.Name != "DeepSeek V4.1 Flash (updated)" || m.ContextWindow != 2000000 || m.MaxTokens != 64000 || m.Thinking || m.Tools || m.InputCost != 0.5 || m.OutputCost != 1.20 || m.CacheReadCost != 0.006 || m.Currency != "USD" {
		t.Fatalf("edited model = %+v", m)
	}
	if cfg.DefaultModel != "opencode-go/deepseek-v4.1-flash" {
		t.Fatalf("default-model changed: %q", cfg.DefaultModel)
	}
}

func TestTUIEnergySetShowClearAndCalibrate(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Messages) == 0 || !strings.Contains(req.Messages[0].Content, calibrate.NeedleCode) {
			http.Error(w, "missing needle", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "mock", "model": "q",
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": calibrate.NeedleCode}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 40, "completion_tokens": 10, "total_tokens": 50},
		})
	}))
	defer srv.Close()
	svc := &config.Service{Dir: agentDir}
	if _, err := svc.Update(func(c *config.Config) error {
		c.Providers = map[string]config.Provider{
			"local": {API: "openai-completions", BaseURL: srv.URL + "/v1", Models: map[string]config.Model{
				"q": {Name: "Q", ContextWindow: 8192, MaxTokens: 512},
			}},
		}
		c.DefaultModel = "local/q"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	loadedCfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	input := strings.Join([]string{
		"/models energy show local/q",
		"/models energy set local/q --power-watts 220 --energy-price-kwh 0.15 --energy-j-per-token 4.2 --currency usd",
		"/models energy",
		"/models calibrate local/q --power-watts 100 --runs 1 --context-tokens 128",
		"/models energy clear local/q",
		"/quit",
	}, "\n") + "\n"
	var out strings.Builder
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: loadedCfg, ModelRef: "local/q", Mode: core.PermissionChat,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{"energy: local/q", "power-watts:", "220", "method:", "j-per-token", "calibrated: local/q", "energy-j-per-token: 0", "unset"} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["local"].Models["q"]
	if m.PowerWatts != 0 || m.EnergyPriceKWh != 0 || m.EnergyJPerToken != 0 {
		t.Fatalf("energy after clear = %+v", m)
	}
}

func TestTUIEnergyInteractiveSet(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc := &config.Service{Dir: agentDir}
	if _, err := svc.Update(func(c *config.Config) error {
		c.Providers = map[string]config.Provider{
			"local": {API: "openai-completions", BaseURL: "http://127.0.0.1:18030/v1", Models: map[string]config.Model{"q": {Name: "Q"}}},
		}
		c.DefaultModel = "local/q"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	loadedCfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	input := "/models energy set local/q\n300\n0.20\nEUR\n5.5\n/config models energy show local/q\n/quit\n"
	var out strings.Builder
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: loadedCfg, ModelRef: "local/q", Mode: core.PermissionChat,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "300") || !strings.Contains(out.String(), "EUR") || !strings.Contains(out.String(), "5.5") {
		t.Fatalf("interactive set output = %q", out.String())
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["local"].Models["q"]
	if m.PowerWatts != 300 || m.EnergyPriceKWh != 0.2 || m.EnergyJPerToken != 5.5 || m.Currency != "EUR" {
		t.Fatalf("interactive energy = %+v", m)
	}
}

func TestFooterEnergyJPerTokenCostVisibility(t *testing.T) {
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"local": {API: "ollama", BaseURL: "http://127.0.0.1:11434", Models: map[string]config.Model{
			"q": {PowerWatts: 220, EnergyJPerToken: 2.5, EnergyPriceKWh: 0.15, Currency: "USD"},
		}},
	}
	cfg.DefaultModel = "local/q"
	s := &session{cfg: cfg, modelRef: "local/q", usage: core.Usage{CostKnown: true, Cost: 0.001, Currency: "USD"}}
	if cost, ok := s.costText(); !ok || !strings.Contains(cost, "$0.0010") {
		t.Fatalf("footer cost with energy tariff = %q ok=%v", cost, ok)
	}
	// Power only without an electricity price must not show a cost field.
	cfg.Providers["local"].Models["q"] = config.Model{PowerWatts: 220, Currency: "USD"}
	s.cfg = cfg
	if cost, ok := s.costText(); ok || cost != "" {
		t.Fatalf("footer cost without price = %q ok=%v", cost, ok)
	}
}

func TestTUIWizardNewProviderResetsOldModelDefaults(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc := &config.Service{Dir: agentDir}
	if _, err := svc.Wizard(config.WizardOptions{
		Provider: "opencode-go", API: "anthropic-messages", BaseURL: "https://opencode.ai/inference/go/anthropic",
		Model: "deepseek-v4.1-flash", Name: "DeepSeek V4.1 Flash",
		ContextWindow: 1000000, MaxTokens: 32768,
		InputCost: 0.30, OutputCost: 1.20, CacheReadCost: 0.006, Currency: "USD",
		SetDefault: true,
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	s := &session{cfg: cfg, mode: core.PermissionChat, modelRef: "opencode-go/deepseek-v4.1-flash", opts: Options{WorkDir: ws}}
	s.startWizard()
	s.handleWizardInput("bigpc-q4")
	if !s.wizard {
		t.Fatal("wizard ended after provider answer")
	}
	for _, st := range s.wizardSteps[s.wizardStep:] {
		if strings.Contains(st.Default, "deepseek") || strings.Contains(st.Default, "opencode") || strings.Contains(st.Default, "anthropic-messages") {
			t.Errorf("new provider step %s still prefilled from old model/provider: %q", st.Key, st.Default)
		}
	}
	wantDefaults := map[string]string{
		"api": config.DefaultWizardAPI, "base-url": config.DefaultWizardBaseURL,
		"model": "", "name": "", "pricing": config.DefaultWizardPricing, "save": config.DefaultWizardSave,
	}
	for _, st := range s.wizardSteps[s.wizardStep:] {
		if want, ok := wantDefaults[st.Key]; ok && st.Default != want {
			t.Errorf("step %s default = %q, want %q", st.Key, st.Default, want)
		}
	}
	answers := []string{
		"openai-completions", "http://127.0.0.1:1/v1", "", "", "qwen4-35b-a3b", "", "", "Qwen4 Bigpc",
		"131072", "32768", "true", "true", "", "2", "350", "0.15", "USD", "", "n",
	}
	for i, ans := range answers {
		if !s.wizard {
			t.Fatalf("wizard ended before answer %d", i)
		}
		s.handleWizardInput(ans)
	}
	if s.wizard {
		t.Fatal("wizard did not finish after new provider answers")
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m, ok := cfg.Providers["bigpc-q4"].Models["qwen4-35b-a3b"]
	if !ok {
		t.Fatalf("new provider/model missing: %+v", cfg.Providers)
	}
	if m.Name != "Qwen4 Bigpc" || m.ContextWindow != 131072 || m.MaxTokens != 32768 ||
		!m.Thinking || !m.Tools || m.PowerWatts != 350 || m.EnergyPriceKWh != 0.15 || m.Currency != "USD" {
		t.Fatalf("new local model = %+v", m)
	}
	if _, leaked := cfg.Providers["bigpc-q4"].Models["deepseek-v4.1-flash"]; leaked {
		t.Fatalf("old model leaked into new provider: %+v", cfg.Providers["bigpc-q4"].Models)
	}
	if cfg.DefaultModel != "opencode-go/deepseek-v4.1-flash" {
		t.Fatalf("default-model changed to %q", cfg.DefaultModel)
	}
}

// EOF: "energy_test.go"
