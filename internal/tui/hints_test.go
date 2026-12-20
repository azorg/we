// File: "hints_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

func TestPrependWelcomeSeparatesExistingMessages(t *testing.T) {
	got := prependWelcome([]string{"welcome", "[Skill] none"}, []string{"hint"})
	if len(got) != 4 || got[0] != "welcome" || got[1] != "[Skill] none" || got[2] != "" || got[3] != "hint" {
		t.Fatalf("prependWelcome = %#v", got)
	}
	if got := prependWelcome([]string{"welcome"}, nil); len(got) != 1 {
		t.Fatalf("empty existing = %#v", got)
	}
	if got := prependWelcome(nil, []string{"hint"}); len(got) != 1 || got[0] != "hint" {
		t.Fatalf("empty welcome = %#v", got)
	}
}

func TestTrustPromptExplicitKeysAndHighlight(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	if err := os.WriteFile(filepath.Join(ws, "AGENTS.md"), []byte("project rules"), 0o644); err != nil {
		t.Fatal(err)
	}
	input := "y\n/quit\n"
	var out strings.Builder
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), ModelRef: "m", Mode: core.PermissionChat,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"Project resources found in " + ws + ":",
		".we/, AGENTS.md/CLAUDE.md, agents/",
		"Trust this project? Type y to allow, or n to deny.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("trust output missing %q:\n%s", want, text)
		}
	}
	theme, _ := LookupTheme("dark")
	s := &session{colors: true, theme: theme}
	line := s.highlightHintLine("Trust this project? Type y to allow, or n to deny.")
	if !strings.Contains(line, Paint("y", theme.Success, true)+" to allow") {
		t.Errorf("y key not highlighted: %q", line)
	}
	if !strings.Contains(line, Paint("n", theme.Error, true)+" to deny") {
		t.Errorf("n key not highlighted: %q", line)
	}
}

func TestSetupHintListsExplicitCommands(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("ANTHROPIC_API_KEY", "")
	executor := func(context.Context, string, []llm.ContentBlock, []llm.Message, core.PermissionMode, string, core.Approver, func(core.Event)) (core.Result, error) {
		return core.Result{Text: "ok"}, nil
	}
	input := "/quit\n"
	var out strings.Builder
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), ModelRef: "",
		Mode: core.PermissionChat, Executor: executor,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"warning: LLM is not configured.",
		"TUI: /config models — connect a provider and model (cancel to skip)",
		"CLI: we config models add --provider <name> --model <id> --api-key-stdin",
		"CLI: we config auth set --provider <name> --api-key-stdin",
		"Type /config models to start, or /help for all commands.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("setup hint missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Provider name [local]:") {
		t.Errorf("wizard must not auto-start on missing setup:\n%s", text)
	}
	if _, err := os.Stat(filepath.Join(agentDir, "models.yaml")); !os.IsNotExist(err) {
		t.Errorf("missing setup must not create models.yaml: err=%v", err)
	}
	theme, _ := LookupTheme("dark")
	s := &session{colors: true, theme: theme}
	line := s.highlightHintLine("  TUI: /config models — connect a provider and model (cancel to skip)")
	if !strings.Contains(line, Paint("/config", theme.Prompt, true)) {
		t.Errorf("/config not highlighted: %q", line)
	}
	line = s.highlightHintLine("  CLI: we config models add --provider <name> --model <id> --api-key-stdin")
	if !strings.Contains(line, Paint("we config models", theme.Accent, true)) {
		t.Errorf("CLI models command not highlighted: %q", line)
	}
	line = s.highlightHintLine("Type /config models to start, or /help for all commands.")
	if !strings.Contains(line, Paint("/help", theme.Prompt, true)) {
		t.Errorf("/help hint not highlighted: %q", line)
	}
}

func TestStartupBriefHighlightsHelpAndHotkeys(t *testing.T) {
	theme, _ := LookupTheme("dark")
	s := &session{colors: true, theme: theme}
	line := s.highlightHintLine("Type /help for commands, /config for settings")
	for _, cmd := range []string{"/help", "/config"} {
		if !strings.Contains(line, Paint(cmd, theme.Prompt, true)) {
			t.Errorf("startup brief %s not highlighted: %q", cmd, line)
		}
	}
	plain := (&session{}).highlightHintLine("Type /help for commands, /config for settings")
	if strings.Contains(plain, "\x1b[") {
		t.Errorf("plain startup brief must stay unstyled: %q", plain)
	}
}

func TestInputModeIndicatorLabelsAndRender(t *testing.T) {
	theme, _ := LookupTheme("dark")
	s := &session{colors: true, theme: theme, opts: Options{WorkDir: t.TempDir()}}
	if label, _ := s.inputModeIndicator(); label != "" {
		t.Fatalf("normal mode label = %q, want empty", label)
	}
	s.wizard = true
	s.wizardSteps = append([]wizardStep(nil), wizardSteps...)
	s.wizardStep = 0
	label, color := s.inputModeIndicator()
	if !strings.Contains(label, "Setup wizard 1/") || !strings.Contains(label, " · provider · Enter=ok, Esc=cancel") || color != theme.Prompt {
		t.Fatalf("wizard indicator = %q color=%q", label, color)
	}
	s.wizard = false
	s.energyWizard = true
	s.energyMode = "set"
	s.energySteps = []energyPrompt{{key: "power-watts"}, {key: "currency"}}
	s.energyStep = 0
	label, _ = s.inputModeIndicator()
	if !strings.Contains(label, "Energy set 1/2 · power-watts") {
		t.Fatalf("energy indicator = %q", label)
	}
	s.energyWizard = false
	s.trustPrompt = true
	label, color = s.inputModeIndicator()
	if !strings.Contains(label, "Trust project · type y or n") || color != theme.Warning {
		t.Fatalf("trust indicator = %q color=%q", label, color)
	}
	s.trustPrompt = false
	s.wizard = true
	s.wizardStep = 0
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s.out = f
	s.renderRawAt(f, []rune("local"), 80, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	if !strings.Contains(text, "Setup wizard 1/") {
		t.Errorf("wizard rule label missing in render: %q", text)
	}
	if plain := ansiAnyRE.ReplaceAllString(text, ""); !strings.Contains(plain, "Provider name [local]: local") {
		t.Errorf("wizard prompt prefix missing in editor: %q", text)
	}
	if strings.Contains(text, "cancel=cancel") {
		t.Errorf("wizard hint must not use cancel=cancel: %q", text)
	}
	if !strings.Contains(text, "\x1b["+theme.Prompt+"m") {
		t.Errorf("wizard mode color missing in render")
	}
}

func TestTUIOnboardingAsksLLMFirstThenTrust(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	if err := os.WriteFile(filepath.Join(ws, "AGENTS.md"), []byte("project rules"), 0o644); err != nil {
		t.Fatal(err)
	}
	executor := func(context.Context, string, []llm.ContentBlock, []llm.Message, core.PermissionMode, string, core.Approver, func(core.Event)) (core.Result, error) {
		return core.Result{Text: "ok"}, nil
	}
	input := strings.Join([]string{
		"/config models add", "local", "ollama", "http://127.0.0.1:1", "", "llama3.1", "", "Llama 3.1", "", "", "", "", "", "3", "Y", "y", "/quit",
	}, "\n") + "\n"
	var out strings.Builder
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), ModelRef: "",
		Mode: core.PermissionChat, Executor: executor,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "warning: LLM is not configured.") {
		t.Fatalf("missing LLM setup warning:\n%s", text)
	}
	iWarn := strings.Index(text, "warning: LLM is not configured.")
	iSaved := strings.Index(text, "wizard saved: provider=local")
	iTrust := strings.Index(text, "Trust this project? Type y to allow, or n to deny.")
	if iSaved < 0 || iTrust < 0 {
		t.Fatalf("expected wizard save and trust prompt, got:\n%s", text)
	}
	if !(iWarn < iSaved && iSaved < iTrust) {
		t.Fatalf("expected LLM setup then trust, indexes warn=%d saved=%d trust=%d:\n%s", iWarn, iSaved, iTrust, text)
	}
	if strings.Contains(text[:iSaved], "Trust this project?") {
		t.Errorf("trust prompt shown before LLM setup completed:\n%s", text[:iSaved])
	}
	if !strings.Contains(text, "trust: trusted "+ws) {
		t.Errorf("trust answer y was not applied:\n%s", text)
	}
}

func TestWizardInlinePromptEchoAndEsc(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	theme, _ := LookupTheme("dark")
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := &session{
		rawMode: true, out: f, mode: core.PermissionChat, modelRef: "m",
		themeName: "dark", theme: theme, cfg: config.Default(),
		opts: Options{WorkDir: t.TempDir()},
	}
	if out := s.startWizard(); out != "" {
		t.Fatalf("startWizard printed prompt to transcript: %q", out)
	}
	s.renderRawAt(f, []rune("local"), 80, 24)
	data, _ := os.ReadFile(f.Name())
	if !strings.Contains(string(data), "Provider name [local]: local") {
		t.Fatalf("inline wizard prompt missing: %q", string(data))
	}
	s.submit(context.Background(), "local")
	joined := strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "Provider name [local]: local") {
		t.Errorf("answered value not echoed above: %q", joined)
	}
	if strings.Contains(joined, "API (anthropic|openai|google|ollama)") {
		t.Errorf("next question must not be printed into transcript: %q", joined)
	}
	if got := s.inputPromptPrefix(); got != "API (anthropic|openai|google|ollama) [ollama]: " {
		t.Errorf("next inline prompt = %q", got)
	}
	// API key input is masked inline and never echoed.
	for i, st := range s.wizardSteps {
		if st.Key == "api-key" {
			s.wizardStep = i
			break
		}
	}
	s.renderRawAt(f, []rune("secret-token"), 80, 24)
	data, _ = os.ReadFile(f.Name())
	text := string(data)
	if !strings.Contains(text, "API key (optional, hidden; empty=keep/skip): ************") {
		t.Errorf("masked inline API key missing: %q", text)
	}
	if strings.Contains(text, "secret-token") {
		t.Errorf("API key leaked in render: %q", text)
	}
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if s.wizard {
		t.Errorf("Esc did not cancel wizard")
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "wizard cancelled") {
		t.Errorf("wizard cancel message missing: %v", s.transcript)
	}
}

func TestWizardTabCompletion(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	theme, _ := LookupTheme("dark")
	s := &session{rawMode: true, colors: false, theme: theme, cfg: config.Default(), opts: Options{WorkDir: t.TempDir()}}
	s.startWizard()
	s.submit(context.Background(), "local")
	if !s.wizard || s.wizardStep != 1 {
		t.Fatalf("wizard did not advance to API step: step=%d", s.wizardStep)
	}
	if label, _ := s.inputModeIndicator(); !strings.Contains(label, "Tab=complete") {
		t.Errorf("API wizard step missing Tab=complete hint: %q", label)
	}
	s.editBuffer = []rune("anthropic")
	s.cursor = len(s.editBuffer)
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "anthropic-messages" {
		t.Fatalf("Tab completion = %q, want anthropic-messages", got)
	}
	if s.cursor != len([]rune("anthropic-messages")) {
		t.Errorf("cursor after Tab = %d", s.cursor)
	}
	// Multiple matches cycle on repeated Tab.
	s.editBuffer = []rune("o")
	s.cursor = 1
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "openai-completions" {
		t.Fatalf("first cycle = %q, want openai-completions", got)
	}
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "ollama" {
		t.Fatalf("second cycle = %q, want ollama", got)
	}
	// Provider step without configured providers has no choices and does not advertise Tab completion.
	s.wizardStep = 0
	if label, _ := s.inputModeIndicator(); strings.Contains(label, "Tab=complete") {
		t.Errorf("provider step must not advertise Tab=complete without configured providers: %q", label)
	}
}

func TestWizardProviderTabCompletionFromConfig(t *testing.T) {
	theme, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"opencode-go": {
			API: "anthropic-messages", BaseURL: "https://opencode.ai/inference/go/anthropic",
			Models: map[string]config.Model{"deepseek-v4.1-flash": {}},
		},
		"bigpc-q4": {
			API: "openai-completions", BaseURL: "http://127.0.0.1:1/v1",
			Models: map[string]config.Model{"qwen4-35b-a3b": {}},
		},
	}
	cfg.DefaultModel = "opencode-go/deepseek-v4.1-flash"
	s := &session{
		rawMode: true, colors: false, theme: theme, cfg: cfg,
		modelRef: cfg.DefaultModel, opts: Options{WorkDir: t.TempDir()},
	}
	s.startWizard()
	if s.wizardStep != 0 || s.wizardSteps[0].Key != "provider" {
		t.Fatalf("wizard first step = %d %+v", s.wizardStep, s.wizardSteps[0])
	}
	if label, _ := s.inputModeIndicator(); !strings.Contains(label, "Tab=complete") {
		t.Errorf("provider step with configured providers missing Tab=complete hint: %q", label)
	}
	if got := s.currentInputChoices(); len(got) != 2 || got[0] != "bigpc-q4" || got[1] != "opencode-go" {
		t.Fatalf("provider choices = %v, want [bigpc-q4 opencode-go]", got)
	}
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "bigpc-q4" {
		t.Fatalf("first provider Tab = %q, want bigpc-q4", got)
	}
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "opencode-go" {
		t.Fatalf("second provider Tab = %q, want opencode-go", got)
	}
	s.editBuffer = []rune("bi")
	s.cursor = len(s.editBuffer)
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "bigpc-q4" {
		t.Fatalf("prefix provider Tab = %q, want bigpc-q4", got)
	}
}

func TestHelpCommandsHighlightedWithThemeColor(t *testing.T) {
	theme, _ := LookupTheme("dark")
	s := &session{colors: true, theme: theme, opts: Options{WorkDir: t.TempDir()}}
	s.sayHighlightedCommands(s.helpText())
	text := strings.Join(s.transcript, "\n")
	for _, cmd := range []string{"/help", "/config", "/model", "/preview-request"} {
		if !strings.Contains(text, Paint(cmd, theme.Accent, true)) {
			t.Errorf("help output missing highlighted command %s:\n%s", cmd, text)
		}
	}
	plain := &session{colors: false, theme: theme, opts: Options{WorkDir: t.TempDir()}}
	plain.sayHighlightedCommands(plain.helpText())
	if strings.Contains(strings.Join(plain.transcript, "\n"), "\x1b[") {
		t.Errorf("plain help must not contain ANSI escapes")
	}
}

// EOF: "hints_test.go"
