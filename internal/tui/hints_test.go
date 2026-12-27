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
		"TUI: /models — connect a provider and model (cancel to skip)",
		"CLI: we models add --provider <name> --model <id> --api-key-stdin",
		"CLI: we auth set --provider <name> --api-key-stdin",
		"Type /models to start, or /help for all commands.",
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
	line := s.highlightHintLine("  TUI: /models — connect a provider and model (cancel to skip)")
	if !strings.Contains(line, Paint("/models", theme.Prompt, true)) {
		t.Errorf("/config not highlighted: %q", line)
	}
	line = s.highlightHintLine("  CLI: we models add --provider <name> --model <id> --api-key-stdin")
	if !strings.Contains(line, Paint("we models", theme.Accent, true)) {
		t.Errorf("CLI models command not highlighted: %q", line)
	}
	line = s.highlightHintLine("Type /models to start, or /help for all commands.")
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
	defer func() { _ = f.Close() }()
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
		"/models add", "local", "ollama", "http://127.0.0.1:1", "", "", "llama3.1", "", "", "Llama 3.1", "", "", "", "", "", "3", "Y", "y", "/quit",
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
	if iWarn >= iSaved || iSaved >= iTrust {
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
	defer func() { _ = f.Close() }()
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
	// Only explicit navigation crosses the branch.
	s.editBuffer = []rune("o")
	s.cursor = 1
	s.handleKeyName(context.Background(), "tab", 0, nil)
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "o" {
		t.Fatalf("ambiguous API = %q", got)
	}
	s.handleKeyName(context.Background(), "down", 0, nil)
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
	if len(s.editBuffer) != 0 {
		t.Fatal("Tab chose a provider")
	}
	s.handleKeyName(context.Background(), "down", 0, nil)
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

func repro0069TestSession(t *testing.T) *session {
	t.Helper()
	cfg := config.Default()
	theme, _ := LookupTheme("dark")
	return &session{
		cfg: cfg, rawMode: true, colors: true, theme: theme,
		opts: Options{WorkDir: t.TempDir(), Config: cfg},
	}
}

func repro0069Render(s *session) string {
	lines, _, _, _ := s.buildTranscriptData(120, false)
	return strings.Join(lines, "\n")
}

// TestTranscriptHighlightOnlyHintRows verifies that arbitrary transcript text
// (assistant, user, thinking, tool and service rows) is never command-painted,
// including standalone command words and path-like substrings (BUG 0069).
func TestTranscriptHighlightOnlyHintRows(t *testing.T) {
	theme, _ := LookupTheme("dark")
	text := "path foo/config/bar, x/models, /configs, we modelsX, we models, we auth; see /redaction and foo/help/bar"
	elements := []struct {
		name string
		el   transcriptElement
	}{
		{"assistant", transcriptElement{Kind: entryAssistant, Group: "assistant", Lines: []string{text}}},
		{"user", transcriptElement{Kind: entryUser, Group: "user", Lines: []string{"You:", "> " + text}}},
		{"service", transcriptElement{Kind: entryService, Lines: []string{"$ ls -> " + text}}},
		{"thinking", transcriptElement{Kind: entryThinking, Thinking: text}},
	}
	for _, tc := range elements {
		s := repro0069TestSession(t)
		s.cfg.Output.Thinking = "full"
		s.appendElement(tc.el)
		out := repro0069Render(s)
		if strings.Contains(out, "\x1b[") {
			t.Errorf("%s row painted with SGR: %q", tc.name, out)
		}
		for _, code := range []string{theme.Prompt, theme.Accent} {
			if strings.Contains(out, "\x1b["+code+"m") {
				t.Errorf("%s row contains highlight color %q: %q", tc.name, code, out)
			}
		}
	}

	s := repro0069TestSession(t)
	s.appendToolElement(toolEntry{
		Name:    "bash",
		Input:   `{"command":"ls"}`,
		Output:  text + "\n",
		Running: false,
	})
	out := repro0069Render(s)
	if strings.Contains(out, "\x1b[38;5;45;1m") {
		t.Errorf("tool output painted with command highlight: %q", out)
	}
	if strings.Contains(out, "\x1b["+theme.Prompt+"m") || strings.Contains(out, "\x1b["+theme.Accent+"m") {
		t.Errorf("tool output contains highlight color: %q", out)
	}
}

// TestHighlightHintLineTokenBoundaries verifies token-boundary matching in
// hint rows: paths and longer identifiers stay plain, standalone commands stay
// highlighted (BUG 0069).
func TestHighlightHintLineTokenBoundaries(t *testing.T) {
	theme, _ := LookupTheme("dark")
	s := &session{colors: true, theme: theme}
	plainCases := []string{
		"foo/config/bar",
		"x/models",
		"/configs",
		"we modelsX",
		"/config/bar",
		"prefix /help/bar",
		"see we models/add",
		"configs/models",
	}
	for _, line := range plainCases {
		if got := s.highlightHintLine(line); got != line {
			t.Errorf("highlightHintLine(%q) = %q, want unchanged", line, got)
		}
	}
	highlighted := []struct {
		line  string
		token string
		code  string
	}{
		{"Type /help for commands, /config for settings", "/help", theme.Prompt},
		{"Type /help for commands, /config for settings", "/config", theme.Prompt},
		{"  TUI: /models — connect a provider and model (cancel to skip)", "/models", theme.Prompt},
		{"  CLI: we models add --provider <name> --model <id> --api-key-stdin", "we models", theme.Accent},
		{"Type /models to start, or /help for all commands.", "/help", theme.Prompt},
		{"See /redaction status before sending.", "/redaction", theme.Prompt},
		{"/config", "/config", theme.Prompt},
		{"we models", "we models", theme.Accent},
	}
	for _, tc := range highlighted {
		got := s.highlightHintLine(tc.line)
		if !strings.Contains(got, Paint(tc.token, tc.code, true)) {
			t.Errorf("highlightHintLine(%q) = %q, want highlighted %q", tc.line, got, tc.token)
		}
	}
	mixed := s.highlightHintLine("foo/config/bar then /help")
	if strings.Contains(mixed, Paint("/config", theme.Prompt, true)) {
		t.Errorf("path substring highlighted in mixed hint: %q", mixed)
	}
	if !strings.Contains(mixed, Paint("/help", theme.Prompt, true)) {
		t.Errorf("standalone command not highlighted in mixed hint: %q", mixed)
	}
}

// TestTranscriptHintAndHelpRowsKeepHighlight checks that /help, the startup
// brief, setup hints and trust/redaction/approval help stay highlighted after
// limiting highlighting to hint rows (BUG 0069).
func TestTranscriptHintAndHelpRowsKeepHighlight(t *testing.T) {
	theme, _ := LookupTheme("dark")

	s := repro0069TestSession(t)
	s.sayHighlightedCommands(s.helpText())
	out := repro0069Render(s)
	for _, cmd := range []string{"/help", "/config", "/model", "/preview-request"} {
		if !strings.Contains(out, Paint(cmd, theme.Accent, true)) {
			t.Errorf("rendered /help missing highlighted %s: %q", cmd, out)
		}
	}

	s = repro0069TestSession(t)
	s.transcript = startupWelcomeLines(false)
	out = repro0069Render(s)
	for _, cmd := range []string{"/help", "/config"} {
		if !strings.Contains(out, Paint(cmd, theme.Prompt, true)) {
			t.Errorf("rendered startup brief missing highlighted %s: %q", cmd, out)
		}
	}

	s = repro0069TestSession(t)
	s.sayHint("  TUI: /models — connect a provider and model (cancel to skip)")
	s.sayHint("  CLI: we models add --provider <name> --model <id> --api-key-stdin")
	out = repro0069Render(s)
	if !strings.Contains(out, Paint("/models", theme.Prompt, true)) {
		t.Errorf("rendered setup hint missing highlighted /models: %q", out)
	}
	if !strings.Contains(out, Paint("we models", theme.Accent, true)) {
		t.Errorf("rendered setup hint missing highlighted we models: %q", out)
	}

	s = repro0069TestSession(t)
	s.sayHighlightedTrustHelp(redactionHelpText())
	s.sayHighlightedTrustHelp(approvalHelpText(core.ApprovalRequest{Tool: "bash", Resource: "git status"}))
	out = repro0069Render(s)
	code := s.trustHelpKeyCode()
	for _, cmd := range []string{"/redaction", "/permissions", "/config", "/help"} {
		if !strings.Contains(out, Paint(cmd, code, true)) {
			t.Errorf("rendered trust help missing highlighted %s: %q", cmd, out)
		}
	}
}

// EOF: "hints_test.go"
