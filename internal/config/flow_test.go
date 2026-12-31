// File: "flow_test.go"

package config

import (
	"errors"
	"strings"
	"testing"
)

func TestWizardStateFlowPricingValidationAndOptions(t *testing.T) {
	st := NewWizardState(map[string]string{})
	answers := []string{
		"cloud", "openai-completions", "http://127.0.0.1:1/v1", "", "", "m1", "", "", "Cloud M",
		"1M", "32K", "true", "true", "secret", "1", "0.30", "1.20", "0.006", "", "USD", "Y",
	}
	steps := 0
	for _, answer := range answers {
		echo, done, err := st.Submit(answer)
		if err != nil {
			t.Fatalf("Submit(%q) error: %v", answer, err)
		}
		if echo == "" {
			t.Errorf("Submit(%q) returned empty echo", answer)
		}
		steps++
		if !done && st.Step == 0 {
			t.Fatalf("wizard did not advance")
		}
		if done {
			break
		}
	}
	if steps != len(answers) || st.Step != len(st.Steps) {
		t.Fatalf("steps=%d completed=%d total=%d", steps, st.Step, len(st.Steps))
	}
	opts := st.Options()
	if opts.Provider != "cloud" || opts.API != "openai-completions" || opts.Model != "m1" ||
		opts.ContextWindow != 1000000 || opts.MaxTokens != 32000 ||
		opts.InputCost != 0.30 || opts.OutputCost != 1.20 || opts.CacheReadCost != 0.006 ||
		opts.Currency != "USD" || opts.APIKey != "secret" || !opts.SetDefault ||
		!opts.Thinking || !opts.ThinkingSet || !opts.Tools || !opts.ToolsSet ||
		!opts.ProviderProxySet || opts.ProviderProxy != "" || !opts.ProxySet || opts.Proxy != "" {
		t.Fatalf("wizard options = %+v", opts)
	}

	// Validation rejects invalid values without advancing or changing data.
	bad := NewWizardState(map[string]string{})
	for _, answer := range []string{"local", "ollama", "http://127.0.0.1:1", "", "", "m1", "", "", "", "bad", "1024", "", "", "", "", "9"} {
		if _, _, err := bad.Submit(answer); err != nil && answer != "bad" && answer != "9" {
			t.Fatalf("unexpected early error for %q: %v", answer, err)
		}
	}
	before := bad.Step
	if _, _, err := bad.Submit("9"); err == nil || !strings.Contains(err.Error(), "pricing must be 1, 2 or 3") {
		t.Fatalf("invalid pricing err = %v", err)
	}
	if bad.Step != before {
		t.Fatalf("invalid pricing advanced step from %d to %d", before, bad.Step)
	}
	if _, _, err := bad.Submit("cancel"); !errors.Is(err, ErrFlowCancelled) {
		t.Fatalf("cancel err = %v, want ErrFlowCancelled", err)
	}
}

func TestWizardChoicesProvidersFromConfig(t *testing.T) {
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"zeta":  {API: "ollama", BaseURL: "http://127.0.0.1:1", Models: map[string]Model{"m": {}}},
		"alpha": {API: "ollama", BaseURL: "http://127.0.0.1:2", Models: map[string]Model{"m": {}}},
	}
	cfg.DefaultModel = "zeta/m"
	st := NewWizardStateForConfig(cfg, "zeta/m")
	step, ok := st.Current()
	if !ok || step.Key != "provider" {
		t.Fatalf("first step = %+v ok=%v", step, ok)
	}
	got := st.Choices()
	if len(got) != 2 || got[0] != "alpha" || got[1] != "zeta" {
		t.Fatalf("provider choices = %v, want [alpha zeta]", got)
	}
	got = WizardChoices("provider", "beta", "alpha", "beta", " ")
	if len(got) != 2 || got[0] != "alpha" || got[1] != "beta" {
		t.Fatalf("provider choices dedup/sort = %v", got)
	}
	if got := WizardChoices("provider"); got != nil {
		t.Fatalf("provider choices without providers = %v, want nil", got)
	}
}

func TestWizardDefaultsKeepExistingValues(t *testing.T) {
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"p1": {
			API:     "openai-completions",
			BaseURL: "http://127.0.0.1:1/v1",
			Models: map[string]Model{
				"m1": {Name: "M1", ContextWindow: 131072, MaxTokens: 8192, InputCost: 0.3, OutputCost: 1.2, Currency: "USD"},
			},
		},
	}
	cfg.DefaultModel = DefaultModelLast
	d := WizardDefaults(cfg, "p1/m1")
	if d["provider"] != "p1" || d["model"] != "m1" || d["context-window"] != "131072" ||
		d["input-cost"] != "0.3" || d["pricing"] != "1" || d["save"] != "n" {
		t.Fatalf("wizard defaults = %+v", d)
	}
	st := NewWizardState(d)
	if len(st.Steps) != 16 {
		t.Fatalf("base steps = %d, want 16", len(st.Steps))
	}
	for i := 0; i < 30; i++ {
		_, done, err := st.Submit("")
		if err != nil {
			t.Fatalf("Enter step %d: %v", i, err)
		}
		if done {
			break
		}
	}
	opts := st.Options()
	if opts.Provider != "p1" || opts.Model != "m1" || opts.API != "openai-completions" ||
		opts.ContextWindow != 131072 || opts.MaxTokens != 8192 || opts.InputCost != 0.3 ||
		opts.OutputCost != 1.2 || opts.SetDefault || opts.Thinking || !opts.ThinkingSet ||
		opts.Tools || !opts.ToolsSet {
		t.Fatalf("Enter-only options = %+v", opts)
	}
}

func TestSetupFlowApplyNormalizeAndThemes(t *testing.T) {
	cfg := Default()
	state := SetupState{
		Config:         cfg,
		PermissionMode: "chat",
		Theme:          "dark",
		Themes:         []string{"dark", "light"},
		Models:         []string{"p1/m1", "p1/m2"},
	}
	area, ok := LookupArea("compaction")
	if !ok {
		t.Fatal("compaction area missing")
	}
	steps := PrepareSetupArea(area, state)
	if len(steps) != 4 {
		t.Fatalf("compaction steps = %d", len(steps))
	}
	if !strings.Contains(SetupStepPrompt(steps[0]), "Compaction enabled") {
		t.Fatalf("step prompt = %q", SetupStepPrompt(steps[0]))
	}
	tags := ParseRedactionTags("secret:CUSTOM, token=SECRET")
	if FormatRedactionTags(tags) != "secret:CUSTOM,token:SECRET" {
		t.Fatalf("tags round-trip = %q", FormatRedactionTags(tags))
	}
	if got := SplitList("none"); got != nil {
		t.Fatalf("SplitList(none) = %v", got)
	}
	if err := ApplySetupKey(&cfg, "theme", "light", state.Themes); err != nil || cfg.Theme != "light" {
		t.Fatalf("apply theme: %v theme=%q", err, cfg.Theme)
	}
	if err := ApplySetupKey(&cfg, "theme", "bogus", state.Themes); err == nil || !strings.Contains(err.Error(), "unknown theme") {
		t.Fatalf("invalid theme err = %v", err)
	}
	if err := ApplySetupKey(&cfg, "scroll-lines", "9", state.Themes); err == nil {
		t.Fatalf("scroll-lines out of range accepted")
	}
	if err := ApplySetupKey(&cfg, "tps-window-seconds", "6", state.Themes); err != nil || cfg.TpsWindowSeconds != 6 {
		t.Fatalf("apply tps-window-seconds: %v cfg=%d", err, cfg.TpsWindowSeconds)
	}
	if err := ApplySetupKey(&cfg, "tps-window-seconds", "61", state.Themes); err == nil {
		t.Fatalf("tps-window-seconds out of range accepted")
	}
	if area, ok := LookupArea("tps-window"); !ok || len(area.Params) != 1 || area.Params[0].Key != "tps-window-seconds" {
		t.Fatalf("tps-window area = %+v ok=%v", area, ok)
	}
	if err := ApplySetupKey(&cfg, "ui.status-timeout-seconds", "0", state.Themes); err != nil || cfg.UI.StatusTimeoutSeconds != 0 {
		t.Fatalf("apply ui.status-timeout-seconds: %v cfg=%d", err, cfg.UI.StatusTimeoutSeconds)
	}
	if err := ApplySetupKey(&cfg, "ui.status-timeout-seconds", "3601", state.Themes); err == nil {
		t.Fatalf("ui.status-timeout-seconds out of range accepted")
	}
	if got := SetupConfigValue(cfg, "ui.status-timeout-seconds"); got != "0" {
		t.Fatalf("ui.status-timeout-seconds value = %q", got)
	}
	if err := UnsetSetupKey(&cfg, "ui.status-timeout-seconds"); err != nil || cfg.UI.StatusTimeoutSeconds != DefaultUIStatusTimeoutSeconds {
		t.Fatalf("unset ui.status-timeout-seconds: %v cfg=%d", err, cfg.UI.StatusTimeoutSeconds)
	}
	if err := ApplySetupKey(&cfg, "index.quota-mb", "32", state.Themes); err != nil || cfg.Index.QuotaMB != 32 {
		t.Fatalf("apply index.quota-mb: %v cfg=%d", err, cfg.Index.QuotaMB)
	}
	for _, bad := range []string{"0", "8193", "-1", "abc"} {
		if err := ApplySetupKey(&cfg, "index.quota-mb", bad, state.Themes); err == nil {
			t.Fatalf("index.quota-mb %q accepted", bad)
		}
	}
	if got := SetupConfigValue(cfg, "index.quota-mb"); got != "32" {
		t.Fatalf("index.quota-mb value = %q", got)
	}
	if err := UnsetSetupKey(&cfg, "index.quota-mb"); err != nil || cfg.Index.QuotaMB != DefaultIndexQuotaMB {
		t.Fatalf("unset index.quota-mb: %v cfg=%d", err, cfg.Index.QuotaMB)
	}
	if err := ApplySetupKey(&cfg, "index.priority", "idx-b, idx-a", state.Themes); err != nil || strings.Join(cfg.Index.Priority, ",") != "idx-b,idx-a" {
		t.Fatalf("apply index.priority: %v %v", err, cfg.Index.Priority)
	}
	if err := ApplySetupKey(&cfg, "index.priority", "BadId", state.Themes); err == nil {
		t.Fatalf("invalid index.priority id accepted")
	}
	if err := ApplySetupKey(&cfg, "index.priority", "idx-a,idx-a", state.Themes); err == nil {
		t.Fatalf("duplicate index.priority accepted")
	}
	if got := SetupConfigValue(cfg, "index.priority"); got != "idx-b,idx-a" {
		t.Fatalf("index.priority value = %q", got)
	}
	if err := ApplySetupKey(&cfg, "index.disabled", "idx-c", state.Themes); err != nil || strings.Join(cfg.Index.Disabled, ",") != "idx-c" {
		t.Fatalf("apply index.disabled: %v %v", err, cfg.Index.Disabled)
	}
	if err := ApplySetupKey(&cfg, "index.priority", "idx-c", state.Themes); err == nil {
		t.Fatalf("index.priority overlapping index.disabled accepted")
	}
	if err := ApplySetupKey(&cfg, "index.disabled", "idx-b", state.Themes); err == nil {
		t.Fatalf("index.disabled overlapping index.priority accepted")
	}
	if got := SetupConfigValue(cfg, "index.disabled"); got != "idx-c" {
		t.Fatalf("index.disabled value = %q", got)
	}
	if err := UnsetSetupKey(&cfg, "index.priority"); err != nil || cfg.Index.Priority != nil {
		t.Fatalf("unset index.priority: %v %v", err, cfg.Index.Priority)
	}
	if err := UnsetSetupKey(&cfg, "index.disabled"); err != nil || cfg.Index.Disabled != nil {
		t.Fatalf("unset index.disabled: %v %v", err, cfg.Index.Disabled)
	}
	if err := ApplySetupKey(&cfg, "redaction.tags", "foo:CUSTOM", state.Themes); err != nil || cfg.Redaction.Tags["foo"] != "CUSTOM" {
		t.Fatalf("apply redaction tags: %v %+v", err, cfg.Redaction.Tags)
	}
	norm, err := NormalizeSetupValue("max-tokens", "4096", state)
	if err != nil || norm != "4096" {
		t.Fatalf("normalize max-tokens = %q err=%v", norm, err)
	}
	modelArea, _ := LookupArea("model")
	modelSteps := PrepareSetupArea(modelArea, state)
	if len(modelSteps) != 1 || len(modelSteps[0].Choices) < 5 {
		t.Fatalf("model choices = %+v", modelSteps)
	}
	if _, ok := LookupArea("nope"); ok {
		t.Fatalf("unknown area accepted")
	}
	if AreaOverview() == "" || !strings.Contains(AreaSuggestionSuffix("lagn"), "lang") {
		t.Fatalf("area overview/suggestion missing")
	}
}

func TestWizardStateProviderChangeResetsOldModelPrefill(t *testing.T) {
	cfg := Default()
	cfg.Providers = map[string]Provider{
		"opencode-go": {
			API:     "anthropic-messages",
			BaseURL: "https://opencode.ai/inference/go/anthropic",
			Models: map[string]Model{
				"deepseek-v4.1-flash": {Name: "Flash", ContextWindow: 1000000, MaxTokens: 32768, InputCost: 0.3, OutputCost: 1.2, Currency: "USD"},
			},
		},
	}
	cfg.DefaultModel = "opencode-go/deepseek-v4.1-flash"
	defaults := WizardDefaults(cfg, "opencode-go/deepseek-v4.1-flash")

	// Typing the same prefilled provider keeps editable current model fields.
	edit := NewWizardState(defaults)
	if _, _, err := edit.Submit("opencode-go"); err != nil {
		t.Fatal(err)
	}
	if step, ok := edit.Current(); !ok || step.Key != "api" || step.Default != "anthropic-messages" {
		t.Fatalf("same-provider api step = %+v ok=%v", step, ok)
	}
	foundModel := false
	for _, st := range edit.Steps {
		if st.Key == "model" {
			foundModel = true
			if st.Default != "deepseek-v4.1-flash" {
				t.Fatalf("same-provider model default = %q", st.Default)
			}
		}
	}
	if !foundModel {
		t.Fatal("model step missing")
	}

	// Entering a new provider clears every old provider/model prefill.
	fresh := NewWizardState(defaults)
	if _, _, err := fresh.Submit("bigpc-q4"); err != nil {
		t.Fatal(err)
	}
	if step, ok := fresh.Current(); !ok || step.Key != "api" || step.Default != DefaultWizardAPI {
		t.Fatalf("new-provider api step = %+v ok=%v", step, ok)
	}
	want := map[string]string{
		"api":                   DefaultWizardAPI,
		"base-url":              DefaultWizardBaseURL,
		"provider-proxy":        "",
		"provider-tls-insecure": "false",
		"model":                 "",
		"proxy":                 "",
		"tls-insecure":          "false",
		"name":                  "",
		"context-window":        "131072",
		"max-tokens":            "32768",
		"thinking":              "false",
		"tools":                 "false",
		"pricing":               DefaultWizardPricing,
		"input-cost":            "",
		"output-cost":           "",
		"cache-read-cost":       "",
		"cache-write-cost":      "",
		"currency":              DefaultWizardCurrency,
		"power-watts":           "",
		"energy-price-kwh":      "",
		"energy-j-per-token":    "",
		"save":                  DefaultWizardSave,
	}
	for _, st := range fresh.Steps[fresh.Step:] {
		if exp, ok := want[st.Key]; ok && st.Default != exp {
			t.Errorf("new-provider step %s default = %q, want %q", st.Key, st.Default, exp)
		}
		if strings.Contains(st.Default, "deepseek") || strings.Contains(st.Default, "opencode") {
			t.Errorf("new-provider step %s still suggests old model/provider: %q", st.Key, st.Default)
		}
	}
	// Accept fresh defaults for api/base-url, then empty Enter on model must
	// fail instead of accepting the old model id.
	for _, key := range []string{"api", "base-url"} {
		if step, ok := fresh.Current(); !ok || step.Key != key {
			t.Fatalf("expected %s step, got %+v ok=%v", key, step, ok)
		}
		if _, _, err := fresh.Submit(""); err != nil {
			t.Fatalf("Accept default %s: %v", key, err)
		}
	}
	if step, ok := fresh.Current(); !ok || step.Key != "provider-proxy" || step.Default != "" {
		t.Fatalf("expected empty provider-proxy step, got %+v ok=%v", step, ok)
	}
	if _, _, err := fresh.Submit(""); err != nil {
		t.Fatalf("empty provider-proxy after provider change rejected: %v", err)
	}
	if step, ok := fresh.Current(); !ok || step.Key != "provider-tls-insecure" || step.Default != "false" {
		t.Fatalf("expected provider-tls-insecure step, got %+v ok=%v", step, ok)
	}
	if _, _, err := fresh.Submit(""); err != nil {
		t.Fatalf("empty provider-tls-insecure rejected: %v", err)
	}
	if step, ok := fresh.Current(); !ok || step.Key != "model" || step.Default != "" {
		t.Fatalf("expected empty model step, got %+v ok=%v", step, ok)
	}
	if _, _, err := fresh.Submit(""); err == nil || !strings.Contains(err.Error(), "value is required") {
		t.Fatalf("empty model after provider change err = %v, want required", err)
	}
	if _, _, err := fresh.Submit("qwen4-35b-a3b"); err != nil {
		t.Fatalf("new model id rejected: %v", err)
	}
	if step, ok := fresh.Current(); !ok || step.Key != "proxy" || step.Default != "" {
		t.Fatalf("expected empty proxy step, got %+v ok=%v", step, ok)
	}
	if _, _, err := fresh.Submit(""); err != nil {
		t.Fatalf("empty proxy after provider change rejected: %v", err)
	}
	if step, ok := fresh.Current(); !ok || step.Key != "tls-insecure" || step.Default != "false" {
		t.Fatalf("expected tls-insecure step, got %+v ok=%v", step, ok)
	}
	if _, _, err := fresh.Submit(""); err != nil {
		t.Fatalf("empty tls-insecure rejected: %v", err)
	}
	if _, _, err := fresh.Submit(""); err != nil {
		t.Fatalf("empty name rejected: %v", err)
	}
	if _, _, err := fresh.Submit(""); err != nil {
		t.Fatalf("empty context-window rejected: %v", err)
	}
	if _, _, err := fresh.Submit(""); err != nil {
		t.Fatalf("empty max-tokens rejected: %v", err)
	}
	if _, _, err := fresh.Submit(""); err != nil {
		t.Fatalf("empty thinking rejected: %v", err)
	}
	if _, _, err := fresh.Submit(""); err != nil {
		t.Fatalf("empty tools rejected: %v", err)
	}
	if _, _, err := fresh.Submit(""); err != nil {
		t.Fatalf("empty api-key rejected: %v", err)
	}
	if _, _, err := fresh.Submit("3"); err != nil {
		t.Fatalf("pricing skip rejected: %v", err)
	}
	if _, _, err := fresh.Submit("n"); err != nil {
		t.Fatalf("save n rejected: %v", err)
	}
	opts := fresh.Options()
	if opts.Provider != "bigpc-q4" || opts.Model != "qwen4-35b-a3b" || opts.API != DefaultWizardAPI ||
		opts.BaseURL != DefaultWizardBaseURL || opts.Name != "" || opts.InputCost != 0 || opts.SetDefault ||
		opts.ContextWindow != DefaultWizardContextWindow || opts.MaxTokens != DefaultWizardMaxTokens ||
		opts.Thinking || !opts.ThinkingSet || opts.Tools || !opts.ToolsSet ||
		!opts.ProviderProxySet || opts.ProviderProxy != "" || !opts.ProxySet || opts.Proxy != "" {
		t.Fatalf("new-provider options = %+v", opts)
	}
}

func TestServiceWizardExplicitThinkingAndToolsFalse(t *testing.T) {
	svc := &Service{Dir: t.TempDir()}
	if _, err := svc.Wizard(WizardOptions{
		Provider: "local", API: "openai-completions", BaseURL: "http://127.0.0.1:1", Model: "m1",
		Thinking: true, Tools: true, SetDefault: true,
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["local"].Models["m1"]
	if !m.Thinking || !m.Tools {
		t.Fatalf("legacy true flags not applied: %+v", m)
	}
	if _, err := svc.Wizard(WizardOptions{
		Provider: "local", API: "openai-completions", BaseURL: "http://127.0.0.1:1", Model: "m1",
		ThinkingSet: true, Thinking: false, ToolsSet: true, Tools: false,
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err = svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	m = cfg.Providers["local"].Models["m1"]
	if m.Thinking || m.Tools {
		t.Fatalf("explicit false flags did not clear capabilities: %+v", m)
	}
}

func TestWizardNewModelDefaultsAndExplicitUnset(t *testing.T) {
	st := NewWizardState(WizardDefaults(Default(), ""))
	wantDefaults := map[string]string{
		"context-window": "131072",
		"max-tokens":     "32768",
		"thinking":       "false",
		"tools":          "false",
	}
	for _, step := range st.Steps {
		if want, ok := wantDefaults[step.Key]; ok && step.Default != want {
			t.Errorf("new-model step %s default = %q, want %q", step.Key, step.Default, want)
		}
	}
	// Enter accepts the indicated context-window/max-tokens defaults.
	for _, answer := range []string{"local", "ollama", "http://127.0.0.1:1", "", "", "m1", "", "", "", "", "", "true", "true", "", "3", "Y"} {
		if _, done, err := st.Submit(answer); err != nil {
			t.Fatalf("Submit(%q): %v", answer, err)
		} else if done {
			break
		}
	}
	opts := st.Options()
	if opts.ContextWindow != DefaultWizardContextWindow || opts.MaxTokens != DefaultWizardMaxTokens ||
		!opts.Thinking || !opts.Tools || !opts.ThinkingSet || !opts.ToolsSet {
		t.Fatalf("defaults options = %+v", opts)
	}
	// Explicit 0/none/- leaves limits unset and false clears bool prompts.
	unset := NewWizardState(WizardDefaults(Default(), ""))
	for _, answer := range []string{"local", "ollama", "http://127.0.0.1:1", "", "", "m1", "", "", "", "0", "none", "false", "false", "", "3", "Y"} {
		if _, done, err := unset.Submit(answer); err != nil {
			t.Fatalf("Submit(%q): %v", answer, err)
		} else if done {
			break
		}
	}
	uopts := unset.Options()
	if uopts.ContextWindow != 0 || uopts.MaxTokens != 0 || uopts.Thinking || uopts.Tools ||
		!uopts.ThinkingSet || !uopts.ToolsSet {
		t.Fatalf("unset options = %+v", uopts)
	}
}

// EOF: "flow_test.go"
