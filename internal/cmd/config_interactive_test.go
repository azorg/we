// File: "config_interactive_test.go"

package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func wizardProxySteps() (providerProxy, modelProxy bool) {
	for _, step := range config.BaseWizardSteps() {
		switch step.Key {
		case "provider-proxy":
			providerProxy = true
		case "proxy":
			modelProxy = true
		}
	}
	return providerProxy, modelProxy
}

func wizardTLSInsecureSteps() (providerTLS, modelTLS bool) {
	for _, step := range config.BaseWizardSteps() {
		switch step.Key {
		case "provider-tls-insecure":
			providerTLS = true
		case "tls-insecure":
			modelTLS = true
		}
	}
	return providerTLS, modelTLS
}

func TestConfigWizardInteractiveCreatesCloudModelAndSecret(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	secret := "interactive-wizard-secret-987"
	hasProviderProxy, hasModelProxy := wizardProxySteps()
	hasProviderTLS, hasModelTLS := wizardTLSInsecureSteps()
	lines := []string{"cloud", "openai-completions", "http://127.0.0.1:1/v1"}
	if hasProviderProxy {
		lines = append(lines, "")
	}
	if hasProviderTLS {
		lines = append(lines, "")
	}
	lines = append(lines, "m1")
	if hasModelProxy {
		lines = append(lines, "")
	}
	if hasModelTLS {
		lines = append(lines, "")
	}
	lines = append(lines, "Cloud M", "1M", "32K", "true", "true", secret, "1", "0.30", "1.20", "0.006", "", "USD", "Y")
	input := strings.Join(lines, "\n") + "\n"
	code, out, errOut := runMainWithIO(t, input, "models", "--interactive")
	if code != 0 {
		t.Fatalf("interactive wizard: code=%d out=%q err=%q", code, out, errOut)
	}
	if secret != "" && (strings.Contains(out, secret) || strings.Contains(errOut, secret)) {
		t.Fatalf("interactive wizard leaked API key: out=%q err=%q", out, errOut)
	}
	for _, want := range []string{
		"model saved: provider=cloud api=openai-completions model=m1 default=cloud/m1",
		"auth: saved credentials for cloud",
		"config written:",
		"probe:",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("wizard output missing %q:\n%s", want, out)
		}
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["cloud"].Models["m1"]
	if m.ContextWindow != 1000000 || m.MaxTokens != 32000 || !m.Thinking || !m.Tools || m.InputCost != 0.30 || m.OutputCost != 1.20 || m.CacheReadCost != 0.006 || m.Currency != "USD" {
		t.Fatalf("interactive wizard model = %+v", m)
	}
	if cfg.DefaultModel != "cloud/m1" {
		t.Fatalf("default-model = %q", cfg.DefaultModel)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); !os.IsNotExist(err) {
		t.Errorf("interactive wizard created config.yaml (err=%v)", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) {
		t.Errorf("API key leaked into models.yaml")
	}
	info, err := os.Stat(config.AuthPath(dir))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("auth.yaml mode = %v err=%v", info, err)
	}
	code, out, errOut = runMainWithIO(t, "", "auth", "print-api-key", "--provider", "cloud")
	if code != 0 || strings.TrimSpace(out) != secret {
		t.Fatalf("stored credential mismatch: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "validate")
	if code != 0 || !strings.Contains(out, "config: ok") {
		t.Fatalf("validate after interactive wizard: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestConfigWizardInteractiveEnterKeepsExistingAndSelector(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	svc := &config.Service{Dir: dir}
	if _, err := svc.Wizard(config.WizardOptions{
		Provider: "opencode-go", API: "anthropic-messages", BaseURL: "http://127.0.0.1:1",
		Model: "deepseek-v4.1-flash", Name: "Flash", ContextWindow: 1000000, MaxTokens: 32768,
		InputCost: 0.30, OutputCost: 1.20, CacheReadCost: 0.006, Currency: "USD",
		SetDefault: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(func(c *config.Config) error { return c.SetDefaultModel("last") }); err != nil {
		t.Fatal(err)
	}
	if err := config.RecordLastModel(dir, "opencode-go/deepseek-v4.1-flash"); err != nil {
		t.Fatal(err)
	}
	// All empty answers keep every existing field; pricing default is cloud (1).
	var lines []string
	for i := 0; i < 40; i++ {
		lines = append(lines, "")
	}
	code, out, errOut := runMainWithIO(t, strings.Join(lines, "\n")+"\n", "models", "--interactive")
	if code != 0 {
		t.Fatalf("interactive update: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, "model saved: provider=opencode-go api=anthropic-messages model=deepseek-v4.1-flash") {
		t.Fatalf("update output = %q", out)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["opencode-go"].Models["deepseek-v4.1-flash"]
	if m.Name != "Flash" || m.ContextWindow != 1000000 || m.MaxTokens != 32768 ||
		m.InputCost != 0.30 || m.OutputCost != 1.20 || m.CacheReadCost != 0.006 || m.Currency != "USD" {
		t.Fatalf("Enter-only interactive update changed model: %+v", m)
	}
	if cfg.DefaultModel != "last" {
		t.Fatalf("default-model selector changed to %q, want last", cfg.DefaultModel)
	}
}

func TestConfigWizardInteractiveValidationCancelAndEOF(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	// Invalid number is rejected without advancing; cancel leaves no files.
	hasProviderProxy, hasModelProxy := wizardProxySteps()
	hasProviderTLS, hasModelTLS := wizardTLSInsecureSteps()
	lines := []string{"local", "ollama", "http://127.0.0.1:1"}
	if hasProviderProxy {
		lines = append(lines, "")
	}
	if hasProviderTLS {
		lines = append(lines, "")
	}
	lines = append(lines, "m1")
	if hasModelProxy {
		lines = append(lines, "")
	}
	if hasModelTLS {
		lines = append(lines, "")
	}
	lines = append(lines, "", "bad", "1024", "", "", "", "", "9", "1", "-1", "0.30", "cancel")
	input := strings.Join(lines, "\n") + "\n"
	code, out, errOut := runMainWithIO(t, input, "models", "--interactive")
	if code != 0 || !strings.Contains(out, "models cancelled") {
		t.Fatalf("cancel flow: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "context-window must be a positive integer") {
		t.Errorf("expected context-window validation error, got %q", errOut)
	}
	if !strings.Contains(errOut, "input-cost must be a non-negative number") {
		t.Errorf("expected input-cost validation error, got %q", errOut)
	}
	if !strings.Contains(errOut, "pricing must be 1, 2 or 3") {
		t.Errorf("expected pricing validation error, got %q", errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); err == nil {
		t.Errorf("cancelled wizard wrote config.yaml")
	}
	if _, err := os.Stat(filepath.Join(dir, "models.yaml")); err == nil {
		t.Errorf("cancelled wizard wrote models.yaml")
	}
	// EOF cancels with a non-zero status and writes nothing.
	code, _, errOut = runMainWithIO(t, "local\n", "models", "--interactive")
	if code != 1 || !strings.Contains(errOut, "models cancelled") {
		t.Fatalf("EOF flow: code=%d err=%q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); err == nil {
		t.Errorf("EOF wizard wrote config.yaml")
	}
	// Non-TTY invocation without flags keeps the usage error.
	code, _, errOut = runMainWithIO(t, "", "models")
	if code != 2 || !strings.Contains(errOut, "requires a TTY") {
		t.Fatalf("non-TTY wizard: code=%d err=%q", code, errOut)
	}
	// --interactive rejects conflicting value flags.
	code, _, errOut = runMainWithIO(t, "", "models", "--interactive", "--provider", "local")
	if code != 2 || !strings.Contains(errOut, "--interactive cannot be combined") {
		t.Fatalf("conflicting interactive flags: code=%d err=%q", code, errOut)
	}
}

func TestConfigCanonicalSetAndLegacySetupRejection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	code, out, errOut := runMainWithIO(t, "", "config", "compaction.enabled", "true")
	if code != 0 || !strings.Contains(out, "config:compaction.enabled: true") {
		t.Fatalf("set compaction.enabled: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "compaction.reserve-tokens", "8192")
	if code != 0 {
		t.Fatalf("set reserve-tokens: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "compaction.keep-recent-tokens", "500")
	if code != 0 {
		t.Fatalf("set keep-recent-tokens: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "compaction.branch-summary", "true")
	if code != 0 {
		t.Fatalf("set branch-summary: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Compaction.Enabled || cfg.Compaction.ReserveTokens != 8192 || cfg.Compaction.KeepRecentTokens != 500 || !cfg.Compaction.BranchSummary {
		t.Fatalf("compaction config = %+v", cfg.Compaction)
	}
	// Direct canonical set without a TTY works and rejects invalid values fail-closed.
	code, out, errOut = runMainWithIO(t, "", "config", "theme", "light")
	if code != 0 || !strings.Contains(out, "config:theme: light") {
		t.Fatalf("set theme: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "limits.bash-timeout-ms", "45000")
	if code != 0 {
		t.Fatalf("set limit: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "light" || cfg.Limits.BashTimeoutMS != 45000 {
		t.Fatalf("direct set not persisted: theme=%q limit=%d", cfg.Theme, cfg.Limits.BashTimeoutMS)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "config.yaml"))
	code, _, errOut = runMainWithIO(t, "", "config", "max-tokens", "0")
	if code == 0 || !strings.Contains(errOut, "positive integer") {
		t.Fatalf("invalid max-tokens: code=%d err=%q", code, errOut)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if string(before) != string(after) {
		t.Errorf("invalid set modified config.yaml")
	}
	// Non-TTY root and set-without-value fail clearly without hanging.
	code, _, errOut = runMainWithIO(t, "", "config")
	if code != 2 || !strings.Contains(errOut, "requires a TTY") {
		t.Fatalf("config non-tty: code=%d err=%q", code, errOut)
	}
	// ADR-0034: the get/set verbs are gone; `<path>` alone reads the value.
	code, out, errOut = runMainWithIO(t, "", "config", "theme")
	if code != 0 || strings.TrimSpace(out) == "" {
		t.Fatalf("config non-tty read: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "set", "theme")
	if code != 2 || !strings.Contains(errOut, "verb is not supported") {
		t.Fatalf("set non-tty: code=%d err=%q", code, errOut)
	}
	// Old setup/wizard/theme commands are removed with canonical hints.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"config", "setup"}, "config"},
		{[]string{"config", "setup", "theme", "light"}, "config"},
		{[]string{"config", "wizard"}, "we models"},
	} {
		code, _, errOut := runMainWithIO(t, "", tc.args...)
		if code != 2 || !strings.Contains(errOut, tc.want) {
			t.Errorf("%v: code=%d err=%q want %q", tc.args, code, errOut, tc.want)
		}
	}
}

func TestConfigKeysBranchCLIAndWizard(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	code, out, errOut := runMainWithIO(t, "", "keys", "--defaults")
	if code != 0 || !strings.Contains(out, "keybindings defaults written:") {
		t.Fatalf("keys defaults: code=%d out=%q err=%q", code, out, errOut)
	}
	kbPath := filepath.Join(dir, "keybindings.yaml")
	if _, err := os.Stat(kbPath); err != nil {
		t.Fatalf("keybindings.yaml missing: %v", err)
	}
	code, out, errOut = runMainWithIO(t, "", "keys", "app.model.select", "Ctrl+L, Alt+X")
	if code != 0 || !strings.Contains(out, "app.model.select") {
		t.Fatalf("keys direct: code=%d out=%q err=%q", code, out, errOut)
	}
	kb := config.LoadKeybindings(kbPath)
	if got := kb.Action("alt+x"); got != "app.model.select" {
		t.Fatalf("alt+x action = %q", got)
	}
	code, out, errOut = runMainWithIO(t, "", "keys", "list")
	if code != 0 || !strings.Contains(out, "Keybindings:") || !strings.Contains(out, "app.model.select") {
		t.Fatalf("keys list: code=%d out=%q err=%q", code, out, errOut)
	}
	// Invalid key syntax is rejected without changing the file.
	before, _ := os.ReadFile(kbPath)
	code, _, errOut = runMainWithIO(t, "", "keys", "app.model.select", "hyper+k")
	if code != 1 || !strings.Contains(errOut, "invalid key") {
		t.Fatalf("keys invalid: code=%d err=%q", code, errOut)
	}
	after, _ := os.ReadFile(kbPath)
	if string(before) != string(after) {
		t.Errorf("invalid key modified keybindings.yaml")
	}
	// Canonical leaf path works for get/set.
	code, out, errOut = runMainWithIO(t, "", "keys", "app.model.select")
	if code != 0 || !strings.Contains(out, "ctrl+l") {
		t.Fatalf("keys path get: code=%d out=%q err=%q", code, out, errOut)
	}
	// Interactive keys wizard: change one action, keep the rest.
	var lines []string
	for _, action := range config.KeyActions() {
		if action == "app.session.new" {
			lines = append(lines, "Alt+N")
		} else {
			lines = append(lines, "")
		}
	}
	code, out, errOut = runMainWithIO(t, strings.Join(lines, "\n")+"\n", "keys", "--interactive")
	if code != 0 || !strings.Contains(out, "applied: keybindings changed=1") {
		t.Fatalf("keys wizard: code=%d out=%q err=%q", code, out, errOut)
	}
	kb = config.LoadKeybindings(kbPath)
	if got := kb.Action("alt+n"); got != "app.session.new" {
		t.Fatalf("alt+n action = %q", got)
	}
	// Enter-only interactive keys wizard reports unchanged.
	lines = lines[:0]
	for range config.KeyActions() {
		lines = append(lines, "")
	}
	code, out, errOut = runMainWithIO(t, strings.Join(lines, "\n")+"\n", "keys", "--interactive")
	if code != 0 || !strings.Contains(out, "applied: keybindings unchanged") {
		t.Fatalf("keys wizard unchanged: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestConfigBranchJSONRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	code, out, errOut := runMainWithIO(t, "", "config", "theme", "gust")
	if code == 0 || !strings.Contains(errOut, "unknown theme") {
		t.Fatalf("invalid theme accepted: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); err == nil {
		t.Errorf("invalid theme created config.yaml")
	}
	code, out, errOut = runMainWithIO(t, "", "config", "ui.lang", "ru")
	if code != 0 || !strings.Contains(out, "config:ui.lang: ru") {
		t.Fatalf("lang set: code=%d out=%q err=%q", code, out, errOut)
	}
	// Verify the persisted YAML through JSON config show.
	code, out, errOut = runMainWithIO(t, "", "config", "show", "--format", "json")
	if code != 0 {
		t.Fatalf("config show json: code=%d err=%q", code, errOut)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("config show json invalid: %v\n%s", err, out)
	}
	ui, _ := payload["ui"].(map[string]any)
	if ui["lang"] != "ru" {
		t.Errorf("config show json ui.lang = %v", ui["lang"])
	}
}

func TestConfigShowAndValidateFilters(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	if code, _, errOut := runMainWithIO(t, "", "config", "theme", "nord"); code != 0 {
		t.Fatalf("set theme: %s", errOut)
	}
	code, out, errOut := runMainWithIO(t, "", "config", "show", "config")
	if code != 0 || !strings.Contains(out, "theme: nord") {
		t.Fatalf("show config branch: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "validate", "config:theme")
	if code != 0 || !strings.Contains(out, "config: ok (config:theme)") {
		t.Fatalf("validate path: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "reload")
	if code != 0 || !strings.Contains(out, "reloaded") {
		t.Fatalf("reload: code=%d out=%q err=%q", code, out, errOut)
	}
	custom := filepath.Join(dir, "custom.yaml")
	if err := os.WriteFile(custom, []byte("theme: light\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "show", custom)
	if code != 0 || !strings.Contains(out, "theme: light") {
		t.Fatalf("show file: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "validate", custom)
	if code != 0 || !strings.Contains(out, "config: ok") {
		t.Fatalf("validate file: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestCLICompleterCommonPrefix(t *testing.T) {
	c := cliChoices{"alpha", "alpine", "beta", "мир"}
	for _, tc := range []struct{ input, want string }{
		{"", ""}, {"a", "alp"}, {"alp", "alp"}, {"be", "beta"}, {"м", "мир"}, {"x", "x"},
	} {
		got, cursor, ok := c.complete(tc.input, len([]rune(tc.input)))
		if got != tc.want || cursor != len([]rune(tc.want)) || ok != (tc.input != tc.want) {
			t.Errorf("Tab on %q = %q cursor=%d ok=%v, want %q", tc.input, got, cursor, ok, tc.want)
		}
		if again, pos, changed := c.complete(got, cursor); changed || again != got || pos != cursor {
			t.Errorf("repeated Tab on %q = %q cursor=%d changed=%v", got, again, pos, changed)
		}
	}
}

func TestCLIChoicesPreserveCursorSuffix(t *testing.T) {
	c := cliChoices{"мир", "дом", "мина"}
	if got, cursor, changed := c.complete("м!", 1); !changed || got != "ми!" || cursor != 2 {
		t.Fatalf("Tab = %q cursor=%d changed=%v", got, cursor, changed)
	}
	if got := c.matches("МИ!", 2); len(got) != 2 || got[0] != "мир!" || got[1] != "мина!" {
		t.Fatalf("choices = %q", got)
	}
}

func TestConfigWizardInteractiveNewProviderClearsOldPrefill(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	svc := &config.Service{Dir: dir}
	if _, err := svc.Wizard(config.WizardOptions{
		Provider: "opencode-go", API: "anthropic-messages", BaseURL: "https://opencode.ai/inference/go/anthropic",
		Model: "deepseek-v4.1-flash", Name: "Flash", ContextWindow: 1000000, MaxTokens: 32768,
		InputCost: 0.30, OutputCost: 1.20, CacheReadCost: 0.006, Currency: "USD", SetDefault: true,
	}); err != nil {
		t.Fatal(err)
	}
	hasProviderProxy, hasModelProxy := wizardProxySteps()
	hasProviderTLS, hasModelTLS := wizardTLSInsecureSteps()
	lines := []string{"bigpc-q4", "openai-completions", "http://127.0.0.1:1/v1"}
	if hasProviderProxy {
		lines = append(lines, "")
	}
	if hasProviderTLS {
		lines = append(lines, "")
	}
	lines = append(lines, "qwen4-35b-a3b")
	if hasModelProxy {
		lines = append(lines, "")
	}
	if hasModelTLS {
		lines = append(lines, "")
	}
	lines = append(lines, "Qwen4 Bigpc", "", "", "", "", "", "3", "n")
	input := strings.Join(lines, "\n") + "\n"
	code, out, errOut := runMainWithIO(t, input, "models", "--interactive")
	if code != 0 {
		t.Fatalf("interactive new provider: code=%d out=%q err=%q", code, out, errOut)
	}
	prompts := out
	if idx := strings.Index(prompts, "model saved:"); idx >= 0 {
		prompts = prompts[:idx]
	}
	for _, stale := range []string{"deepseek-v4.1-flash", "opencode.ai", "anthropic-messages"} {
		if strings.Contains(prompts, stale) {
			t.Fatalf("new provider wizard prompts still suggested old provider/model %q:\n%s", stale, prompts)
		}
	}
	for _, want := range []string{
		"Provider name [opencode-go]:bigpc-q4",
		"API (anthropic|openai|google|ollama) [ollama]:openai-completions",
		"Base URL [http://localhost:11434]:http://127.0.0.1:1/v1",
		"Model id (e.g. llama3.1):qwen4-35b-a3b",
		"Context window tokens [131072] (Enter=keep; 0=unset; K/M ok):",
		"Max output tokens [32768] (Enter=keep; 0=unset; K/M ok):",
		"Thinking (true|false) [false]:",
		"Tools (true|false) [false]:",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("interactive output missing %q:\n%s", want, out)
		}
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["bigpc-q4"].Models["qwen4-35b-a3b"]
	if m.Name != "Qwen4 Bigpc" || m.ContextWindow != 131072 || m.MaxTokens != 32768 || m.Thinking || m.Tools {
		t.Fatalf("new provider model = %+v", m)
	}
	if _, leaked := cfg.Providers["bigpc-q4"].Models["deepseek-v4.1-flash"]; leaked {
		t.Fatalf("old model leaked into new provider: %+v", cfg.Providers["bigpc-q4"].Models)
	}
	if cfg.DefaultModel != "opencode-go/deepseek-v4.1-flash" {
		t.Fatalf("default-model changed to %q", cfg.DefaultModel)
	}
}

func TestConfigWizardFlagsThinkingToolsSetAndClear(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	code, out, errOut := runMainWithIO(t, "", "models", "add",
		"--provider", "local", "--api", "ollama", "--base-url", "http://127.0.0.1:1",
		"--model", "m1", "--thinking", "--tools")
	if code != 0 {
		t.Fatalf("wizard enable caps: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["local"].Models["m1"]
	if !m.Thinking || !m.Tools {
		t.Fatalf("caps not enabled: %+v", m)
	}
	code, out, errOut = runMainWithIO(t, "", "models", "add",
		"--provider", "local", "--api", "ollama", "--base-url", "http://127.0.0.1:1",
		"--model", "m1", "--thinking=false", "--tools=false", "--no-default")
	if code != 0 {
		t.Fatalf("wizard clear caps: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m = cfg.Providers["local"].Models["m1"]
	if m.Thinking || m.Tools {
		t.Fatalf("caps not cleared: %+v", m)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if strings.Contains(string(raw), "thinking:") || strings.Contains(string(raw), "tools:") {
		t.Errorf("cleared caps remain in models.yaml:\n%s", raw)
	}
}

func TestConfigWizardFlagsWriteOnlyModels(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	code, out, errOut := runMainWithIO(t, "", "models", "add",
		"--provider", "local", "--api", "ollama",
		"--base-url", "http://127.0.0.1:1", "--model", "m1",
		"--default-model", "local/m1")
	if code != 0 {
		t.Fatalf("wizard flags: code=%d out=%q err=%q", code, out, errOut)
	}
	configPath := filepath.Join(dir, "config.yaml")
	modelsPath := filepath.Join(dir, "models.yaml")
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Errorf("wizard flags created config.yaml (err=%v)", err)
	}
	if _, err := os.Stat(modelsPath); err != nil {
		t.Fatalf("wizard flags did not create models.yaml: %v", err)
	}
	if !strings.Contains(out, "config written: "+modelsPath) {
		t.Errorf("wizard output must name models file %s:\n%s", modelsPath, out)
	}
}

func TestConfigSetDoesNotCreateModelsYAML(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	code, out, errOut := runMainWithIO(t, "", "config", "theme", "light")
	if code != 0 {
		t.Fatalf("config set theme: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "models.yaml")); !os.IsNotExist(err) {
		t.Errorf("config set theme created models.yaml (err=%v)", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("config.yaml missing: %v", err)
	}
	if !strings.Contains(string(raw), "theme: light") {
		t.Errorf("config.yaml missing theme: %s", raw)
	}
}

// EOF: "config_interactive_test.go"
