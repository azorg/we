// File: "setup_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/pkg/i18n"
)

func setupTestSession(t *testing.T) *session {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	ws := t.TempDir()
	cfg := config.Default()
	th, _ := LookupTheme("dark")
	return &session{
		opts:      Options{WorkDir: ws, Config: cfg},
		cfg:       cfg,
		mode:      core.PermissionChat,
		modelRef:  "p1/m1",
		themeName: "dark",
		theme:     th,
		redaction: redact.NewDefault(),
		bindings:  LoadKeybindings(filepath.Join(dir, "keybindings.yaml")),
		lang:      i18n.EN,
	}
}

func TestSetupBarePromptAreaTabAndWizard(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()

	out := s.handleCommand("/config")
	if !strings.Contains(out, "Config areas") || !strings.Contains(out, "keys") {
		t.Fatalf("/config overview = %q", out)
	}
	if !s.setupAreaPrompt {
		t.Fatalf("/config did not activate area prompt")
	}
	if got := s.inputPromptPrefix(); !strings.Contains(got, "Config area") {
		t.Errorf("area prompt prefix = %q", got)
	}
	if label, _ := s.inputModeIndicator(); !strings.Contains(label, "Config area") || !strings.Contains(label, "Tab=complete") {
		t.Errorf("area mode indicator = %q", label)
	}
	// TAB completes areas even from empty input and cycles through matches.
	s.editBuffer = nil
	s.cursor = 0
	s.handleKeyName(ctx, "tab", 0, nil)
	first := string(s.editBuffer)
	if first == "" {
		t.Fatalf("Tab on empty area prompt produced no completion")
	}
	found := false
	for _, name := range setupAreaNames() {
		if name == first {
			found = true
		}
	}
	if !found {
		t.Fatalf("Tab completion %q is not a setup area", first)
	}
	// Prefix completion selects lang.
	s.editBuffer = []rune("la")
	s.cursor = len(s.editBuffer)
	s.resetSetupTabs()
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := string(s.editBuffer); got != "lang" {
		t.Fatalf("prefix Tab = %q, want lang", got)
	}
	// Enter on the area opens its wizard; empty-line prompt shows choices/default.
	s.submit(ctx, "lang")
	if !s.setupWizardActive() || s.setupSteps[s.setupStep].Key != "ui.lang" {
		t.Fatalf("lang wizard not active: area=%q step=%d", s.setupArea, s.setupStep)
	}
	prompt := s.inputPromptPrefix()
	for _, want := range []string{"Language", "auto|ru|en", "[en]"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("lang prompt missing %q: %q", want, prompt)
		}
	}
	if label, _ := s.inputModeIndicator(); !strings.Contains(label, "Tab=complete") {
		t.Errorf("lang mode indicator missing Tab=complete: %q", label)
	}
	// TAB in the wizard cycles values (empty -> auto, prefix r -> ru).
	s.editBuffer = nil
	s.cursor = 0
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := string(s.editBuffer); got != "auto" {
		t.Fatalf("wizard empty Tab = %q, want auto", got)
	}
	s.editBuffer = []rune("r")
	s.cursor = 1
	s.resetSetupTabs()
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := string(s.editBuffer); got != "ru" {
		t.Fatalf("wizard prefix Tab = %q, want ru", got)
	}
	s.submit(ctx, "ru")
	if s.setupActive() {
		t.Fatalf("setup still active after final wizard answer")
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "applied: ui.lang=ru") {
		t.Errorf("lang wizard output missing:\n%s", strings.Join(s.transcript, "\n"))
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.UI.Lang != "ru" || s.lang != i18n.RU {
		t.Errorf("ui.lang=%q session lang=%q", loaded.UI.Lang, s.lang)
	}
}

func TestSetupDirectValuesAndLiveApply(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	steps := []struct {
		cmd  string
		want string
	}{
		{"/config theme gost", "applied: theme=gost"},
		{"/config mode ask", "applied: permission-mode=ask"},
		{"/config scrollbar hidden", "applied: fullscreen-scrollbar=hidden"},
		{"/config double-escape fork", "applied: double-escape-action=fork"},
		{"/config skills false", "applied: enable-skill-commands=false"},
		{"/config scroll-lines 2", "applied: scroll-lines=2"},
		{"/config tps-window 6", "applied: tps-window-seconds=6"},
		{"/config quiet-startup header", "applied: quiet-startup=header"},
		{"/config tui-mode regular", "applied: tui-mode=regular"},
		{"/config log-level debug", "applied: log-level=debug"},
		{"/config max-tokens 4096", "applied: max-tokens=4096"},
		{"/config max-steps 12", "applied: max-steps=12"},
		{"/config auto-continue true", "applied: auto-continue-at-usage-limit=true"},
		{"/config session-dir /tmp/we-sess", "applied: session-dir=/tmp/we-sess"},
		{"/config session-dir default", "applied: session-dir=default"},
		{"/config redaction entities EMAIL,URL", "applied: redaction.entities=EMAIL,URL"},
		{"/config redaction allowlist alice@example.com", "applied: redaction.allowlist=alice@example.com"},
		{"/config redaction tags SECRETWORD:CUSTOM", "applied: redaction.tags=SECRETWORD:CUSTOM"},
		{"/config compaction enabled false", "applied: compaction.enabled=false"},
		{"/config compaction reserve-tokens 8192", "applied: compaction.reserve-tokens=8192"},
		{"/config compaction keep-recent-tokens 500", "applied: compaction.keep-recent-tokens=500"},
		{"/config compaction branch-summary true", "applied: compaction.branch-summary=true"},
		{"/config subagent-max-depth 2", "applied: subagent-max-depth=2"},
		{"/config limits bash-timeout-ms 45000", "applied: limits.bash-timeout-ms=45000"},
		{"/config limits bash-max-output-bytes 32768", "applied: limits.bash-max-output-bytes=32768"},
		{"/config limits read-max-bytes 131072", "applied: limits.read-max-bytes=131072"},
		{"/config limits search-max-lines 100", "applied: limits.search-max-lines=100"},
		{"/config limits llm-timeout-seconds 60", "applied: limits.llm-timeout-seconds=60"},
		{"/config limits extension-timeout-seconds 7", "applied: limits.extension-timeout-seconds=7"},
		{"/config limits session-max-tokens 100000", "applied: limits.session-max-tokens=100000"},
		{"/config limits session-max-cost 1.5", "applied: limits.session-max-cost=1.5"},
		{"/config limits session-max-duration-seconds 300", "applied: limits.session-max-duration-seconds=300"},
		{"/config limits parallel-subagents 3", "applied: limits.parallel-subagents=3"},
		{"/config limits bash-memory-mb 256", "applied: limits.bash-memory-mb=256"},
		{"/config limits bash-process-max 64", "applied: limits.bash-process-max=64"},
		{"/config limits bash-file-size-mb 10", "applied: limits.bash-file-size-mb=10"},
		{"/config strict-config true", "applied: strict-config=true"},
		{"/config project-trust trusted", "applied: default-project-trust=trusted"},
		{"/config hide-thinking true", "applied: hide-thinking-block=true"},
		{"/config mouse false", "applied: mouse=false"},
	}
	for _, st := range steps {
		out := s.handleCommand(st.cmd)
		if !strings.Contains(out, st.want) {
			t.Errorf("%s -> %q, want %q", st.cmd, out, st.want)
		}
	}
	// Redaction options were applied live before disabling.
	masked := s.redaction.Mask("SECRETWORD")
	if !strings.HasPrefix(masked, "__WE_") {
		t.Errorf("live redaction tag not applied: %q", masked)
	}
	out := s.handleCommand("/config redaction disable true")
	if !strings.Contains(out, "warning: redaction disabled") || !strings.Contains(out, "applied: redaction.disable=true") {
		t.Errorf("redaction disable output = %q", out)
	}
	// Model direct/wizard special selectors.
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Theme != "gost" || loaded.PermissionMode != "ask" || loaded.FullscreenScrollbar != "hidden" ||
		loaded.DoubleEscapeAction != "fork" || loaded.EnableSkillCommands || loaded.ScrollLines != 2 || loaded.TpsWindowSeconds != 6 ||
		loaded.QuietStartup != "header" || loaded.TuiMode != "regular" || loaded.LogLevel != "debug" ||
		loaded.MaxTokens != 4096 || loaded.MaxSteps != 12 || !loaded.AutoContinueAtUsageLimit || loaded.SessionDir != "" ||
		loaded.Redaction.Entities == nil || len(loaded.Redaction.Entities) != 2 ||
		loaded.Compaction.Enabled || loaded.Compaction.ReserveTokens != 8192 ||
		loaded.Compaction.KeepRecentTokens != 500 || !loaded.Compaction.BranchSummary ||
		loaded.SubagentMaxDepth != 2 || loaded.Limits.BashTimeoutMS != 45000 ||
		loaded.Limits.BashMaxOutputBytes != 32768 || loaded.Limits.ReadMaxBytes != 131072 ||
		loaded.Limits.SearchMaxLines != 100 || loaded.Limits.LLMTimeoutSeconds != 60 ||
		loaded.Limits.ExtensionTimeoutSeconds != 7 || loaded.Limits.SessionMaxTokens != 100000 ||
		loaded.Limits.SessionMaxCost != 1.5 || loaded.Limits.SessionMaxDurationSeconds != 300 ||
		loaded.Limits.ParallelSubagents != 3 || loaded.Limits.BashMemoryMB != 256 ||
		loaded.Limits.BashProcessMax != 64 || loaded.Limits.BashFileSizeMB != 10 ||
		!loaded.StrictConfig || loaded.DefaultProjectTrust != "trusted" ||
		!loaded.HideThinkingBlock || loaded.Mouse || !loaded.Redaction.Disable {
		t.Errorf("persisted direct setup values = %+v", loaded)
	}
	// Live session state was refreshed.
	if s.themeName != "gost" || string(s.mode) != "ask" || s.scrollbarMode != "hidden" ||
		s.doubleEscapeAction != "fork" || !s.hideThinking || s.mouse {
		t.Errorf("session live state = theme=%q mode=%q scrollbar=%q esc=%q hide=%v mouse=%v",
			s.themeName, s.mode, s.scrollbarMode, s.doubleEscapeAction, s.hideThinking, s.mouse)
	}
	// Invalid values are rejected fail-closed and do not change the file.
	before, _ := os.ReadFile(filepath.Join(os.Getenv("WE_AGENT_DIR"), "config.yaml"))
	if out := s.handleCommand("/config max-tokens 0"); !strings.Contains(out, "error:") {
		t.Errorf("invalid max-tokens = %q", out)
	}
	if out := s.handleCommand("/config lang xx"); !strings.Contains(out, "error:") {
		t.Errorf("invalid lang = %q", out)
	}
	after, _ := os.ReadFile(filepath.Join(os.Getenv("WE_AGENT_DIR"), "config.yaml"))
	if string(before) != string(after) {
		t.Errorf("invalid setup value modified config file")
	}
	_ = ctx
}

func TestSetupModelDirectAndWizard(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p1": {API: "ollama", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m1": {}, "m2": {},
		}},
	}
	if err := cfg.SetDefaultModel("p1/m1"); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(filepath.Join(dir, "config.yaml"), cfg, false); err != nil {
		t.Fatal(err)
	}
	s := &session{
		opts:      Options{WorkDir: t.TempDir(), Config: cfg},
		cfg:       cfg,
		mode:      core.PermissionChat,
		modelRef:  "p1/m1",
		themeName: "dark",
		redaction: redact.NewDefault(),
		bindings:  LoadKeybindings(filepath.Join(dir, "keybindings.yaml")),
	}
	// Wizard offers models plus special selectors and Enter keeps the current value.
	out := s.handleCommand("/config model")
	if !s.setupWizardActive() {
		t.Fatalf("model wizard not opened: %q", out)
	}
	if len(s.setupSteps) != 1 || s.setupSteps[0].Key != "default-model" {
		t.Fatalf("model wizard steps = %+v", s.setupSteps)
	}
	choices := s.setupSteps[0].Choices
	for _, want := range []string{"last", "default", "auto", "p1/m1", "p1/m2"} {
		found := false
		for _, c := range choices {
			if c == want {
				found = true
			}
		}
		if !found {
			t.Errorf("model choices missing %q: %v", want, choices)
		}
	}
	if prompt := s.inputPromptPrefix(); !strings.Contains(prompt, "p1/m1") {
		t.Errorf("model prompt = %q", prompt)
	}
	s.submit(context.Background(), "auto")
	if out := strings.Join(s.transcript, "\n"); !strings.Contains(out, "applied: default-model=auto") {
		t.Errorf("model wizard auto output missing:\n%s", out)
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DefaultModel != "auto" {
		t.Fatalf("DefaultModel = %q, want auto", loaded.DefaultModel)
	}
	// Direct special selector via area value form.
	if out := s.handleCommand("/config model last"); !strings.Contains(out, "applied: default-model=last") {
		t.Errorf("direct model last = %q", out)
	}
	if r, err := config.Load(""); err != nil || r.DefaultModel != "last" {
		t.Errorf("DefaultModel after direct = %q err=%v", r.DefaultModel, err)
	}
	if out := s.handleCommand("/config model missing/x"); !strings.Contains(out, "error:") {
		t.Errorf("unknown model accepted: %q", out)
	}
}

func TestSetupWizardEnterDefaultsCancelAndFailClosed(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()

	// Multi-step wizard: Enter keeps defaults, typed values replace.
	s.handleCommand("/config compaction")
	if !s.setupWizardActive() || len(s.setupSteps) != 4 {
		t.Fatalf("compaction wizard steps = %d active=%v", len(s.setupSteps), s.setupWizardActive())
	}
	if prompt := s.inputPromptPrefix(); !strings.Contains(prompt, "Compaction enabled") || !strings.Contains(prompt, "[true]") {
		t.Errorf("compaction first prompt = %q", prompt)
	}
	s.submit(ctx, "")     // enabled -> keep true
	s.submit(ctx, "8192") // reserve-tokens
	s.submit(ctx, "500")  // keep-recent-tokens
	s.submit(ctx, "")     // branch-summary -> keep false
	if s.setupActive() {
		t.Fatalf("compaction wizard still active")
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Compaction.Enabled || loaded.Compaction.ReserveTokens != 8192 ||
		loaded.Compaction.KeepRecentTokens != 500 || loaded.Compaction.BranchSummary {
		t.Errorf("compaction wizard persisted = %+v", loaded.Compaction)
	}

	// Fail-closed wizard validation keeps the same step and changes nothing.
	s.handleCommand("/config max-tokens")
	out := s.handleSetupInput("0")
	if !strings.Contains(out, "error:") {
		t.Fatalf("invalid wizard value = %q", out)
	}
	if !s.setupWizardActive() || s.setupSteps[s.setupStep].Key != "max-tokens" {
		t.Errorf("wizard advanced on invalid input: active=%v step=%d", s.setupWizardActive(), s.setupStep)
	}
	if loadedAfter, _ := config.Load(""); loadedAfter.MaxTokens != loaded.MaxTokens {
		t.Errorf("invalid wizard input changed MaxTokens = %d", loadedAfter.MaxTokens)
	}
	s.submit(ctx, "4096")
	if !strings.Contains(strings.Join(s.transcript, "\n"), "applied: max-tokens=4096") {
		t.Errorf("max-tokens wizard output missing")
	}

	// Esc cancels the whole area without writing partial changes.
	s.handleCommand("/config compaction")
	s.submit(ctx, "false")
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.setupActive() {
		t.Errorf("Esc did not cancel setup wizard")
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "config cancelled") {
		t.Errorf("setup cancel message missing")
	}
	afterCancel, _ := config.Load("")
	if !afterCancel.Compaction.Enabled {
		t.Errorf("cancelled wizard changed Compaction.Enabled = %v", afterCancel.Compaction.Enabled)
	}

	// Unknown area and typo suggestions.
	if out := s.handleCommand("/config bogus"); !strings.Contains(out, "unknown config area") || !strings.Contains(out, "Did you mean") {
		t.Errorf("unknown config area = %q", out)
	}
	out = s.handleCommand("/config")
	if !strings.Contains(out, "Config areas") {
		t.Fatalf("bare /config = %q", out)
	}
	if out := s.handleSetupInput("lagn"); !strings.Contains(out, "unknown config area") || !strings.Contains(out, "Did you mean: lang") {
		t.Errorf("area typo suggestion = %q", out)
	}
	if out := s.handleSetupInput("cancel"); !strings.Contains(out, "config cancelled") || s.setupActive() {
		t.Errorf("area cancel = %q active=%v", out, s.setupActive())
	}
	// Direct multi-param errors.
	if out := s.handleCommand("/config limits nope 1"); !strings.Contains(out, "unknown parameter") {
		t.Errorf("unknown param = %q", out)
	}
	if out := s.handleCommand("/config limits bash-timeout-ms"); !strings.Contains(out, "missing value") {
		t.Errorf("missing value = %q", out)
	}
}

func TestSetupKeysFirstCallCreatesFileAndWizard(t *testing.T) {
	s := setupTestSession(t)
	dir := os.Getenv("WE_AGENT_DIR")
	kbPath := filepath.Join(dir, "keybindings.yaml")
	if _, err := os.Stat(kbPath); err == nil {
		t.Fatalf("keybindings.yaml unexpectedly exists before /config keys")
	}
	out := s.handleCommand("/config keys")
	if !strings.Contains(out, "keybindings created:") || !strings.Contains(out, "Active keybindings") {
		t.Fatalf("/config keys output = %q", out)
	}
	if _, err := os.Stat(kbPath); err != nil {
		t.Fatalf("keybindings.yaml was not created on first /config keys: %v", err)
	}
	data, _ := os.ReadFile(kbPath)
	if !strings.Contains(string(data), "app.model.select") {
		t.Errorf("created keybindings.yaml missing actions:\n%s", string(data))
	}
	if !s.setupWizardActive() || len(s.setupSteps) != len(keyActions) {
		t.Fatalf("keys wizard active=%v steps=%d", s.setupWizardActive(), len(s.setupSteps))
	}
	// Walk all actions: Enter keeps current values except one updated symbolically.
	changed := false
	lastOut := ""
	for s.setupWizardActive() {
		step := s.setupSteps[s.setupStep]
		if step.Key == "app.model.select" && !changed {
			lastOut = s.handleSetupInput("Alt+M")
			changed = true
			continue
		}
		lastOut = s.handleSetupInput("")
		if strings.HasPrefix(lastOut, "error: ") {
			t.Fatalf("Enter on key step %s failed: %q", step.Key, lastOut)
		}
	}
	if !strings.Contains(lastOut, "applied: keybindings changed=1") {
		t.Errorf("keys wizard final output missing: %q", lastOut)
	}
	kb := LoadKeybindings(kbPath)
	if got := kb.Action("alt+m"); got != "app.model.select" {
		t.Errorf("captured symbolic key alt+m action = %q, want app.model.select", got)
	}
	if cfgData, err := os.ReadFile(filepath.Join(dir, "config.yaml")); err == nil && strings.Contains(string(cfgData), "app.model.select") {
		t.Errorf("keybindings leaked into config.yaml:\n%s", string(cfgData))
	}
}

func TestSetupKeysCaptureDirectDefaultsAndPreserveExisting(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	dir := os.Getenv("WE_AGENT_DIR")
	kbPath := filepath.Join(dir, "keybindings.yaml")

	// Pressing a key combination at an empty key step captures it.
	out := s.handleCommand("/config keys")
	if !strings.Contains(out, "keybindings created:") {
		t.Fatalf("first /config keys = %q", out)
	}
	s.rawMode = true
	target := 0
	for i, step := range s.setupSteps {
		if step.Key == "app.model.select" {
			target = i
			break
		}
	}
	for i := 0; i < target; i++ {
		if out := s.handleSetupInput(""); strings.HasPrefix(out, "error: ") {
			t.Fatalf("pre-target Enter %d failed: %q", i, out)
		}
	}
	if s.setupSteps[s.setupStep].Key != "app.model.select" {
		t.Fatalf("not at target key step: %s", s.setupSteps[s.setupStep].Key)
	}
	s.editBuffer = nil
	s.cursor = 0
	s.handleKeyName(ctx, "ctrl+shift+k", 0, nil)
	if s.setupWizardActive() && s.setupSteps[s.setupStep].Key == "app.model.select" {
		t.Fatalf("capture did not advance key step")
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "ctrl+shift+k") {
		t.Errorf("captured key echo missing:\n%s", strings.Join(s.transcript, "\n"))
	}
	for s.setupWizardActive() {
		if out := s.handleSetupInput(""); strings.HasPrefix(out, "error: ") {
			t.Fatalf("post-capture Enter failed: %q", out)
		}
	}
	kb := LoadKeybindings(kbPath)
	if got := kb.Action("ctrl+shift+k"); got != "app.model.select" {
		t.Errorf("captured ctrl+shift+k action = %q, want app.model.select", got)
	}
	// Existing file is preserved by the next /config keys (no overwrite on open).
	s2 := &session{opts: s.opts, cfg: config.Default(), themeName: "dark", theme: s.theme,
		bindings: LoadKeybindings(kbPath), redaction: redact.NewDefault()}
	out = s2.handleCommand("/config keys")
	if strings.Contains(out, "keybindings created:") {
		t.Errorf("existing keybindings.yaml reported as created: %q", out)
	}
	s2.cancelSetup()
	kb = LoadKeybindings(kbPath)
	if got := kb.Action("ctrl+shift+k"); got != "app.model.select" {
		t.Errorf("existing custom binding lost after /config keys: %q", got)
	}

	// Direct symbolic input with normalization.
	out = s2.handleCommand("/config keys tui.editor.cursorLeft Ctrl+L, Alt+X")
	if !strings.Contains(out, "applied: keybindings tui.editor.cursorLeft=ctrl+l, alt+x") {
		t.Errorf("direct keys output = %q", out)
	}
	kb = LoadKeybindings(kbPath)
	if got := kb.Action("ctrl+l"); got != "tui.editor.cursorLeft" {
		t.Errorf("direct normalized ctrl+l = %q", got)
	}
	if got := kb.Action("alt+x"); got != "tui.editor.cursorLeft" {
		t.Errorf("direct normalized alt+x = %q", got)
	}

	// /config keys --defaults creates/resets the file without starting a wizard.
	out = s2.handleCommand("/config keys tui.editor.cursorLeft alt+z")
	if !strings.Contains(out, "applied: keybindings") {
		t.Errorf("direct disable setup failed: %q", out)
	}
	out = s2.handleCommand("/config keys --defaults")
	if !strings.Contains(out, "keybindings defaults written:") {
		t.Fatalf("/config keys --defaults = %q", out)
	}
	if s2.setupActive() {
		t.Errorf("--defaults started a wizard/prompt")
	}
	kb = LoadKeybindings(kbPath)
	keys := kb.Bindings["tui.editor.cursorLeft"]
	if len(keys) != 2 || keys[0] != "left" || keys[1] != "ctrl+b" {
		t.Errorf("defaults not restored: %v", keys)
	}
	if got := kb.Action("ctrl+l"); got != "app.model.select" {
		t.Errorf("default ctrl+l action = %q", got)
	}
	// --defaults also creates the file when missing.
	if err := os.Remove(kbPath); err != nil {
		t.Fatal(err)
	}
	out = s2.handleCommand("/config keys --defaults")
	if !strings.Contains(out, "keybindings defaults written:") {
		t.Errorf("--defaults create output = %q", out)
	}
	if _, err := os.Stat(kbPath); err != nil {
		t.Errorf("--defaults did not create file: %v", err)
	}
	// Invalid key syntax rejected fail-closed.
	before, _ := os.ReadFile(kbPath)
	if out := s2.handleCommand("/config keys tui.editor.cursorLeft hyper+k"); !strings.Contains(out, "error:") {
		t.Errorf("invalid key accepted: %q", out)
	}
	after, _ := os.ReadFile(kbPath)
	if string(before) != string(after) {
		t.Errorf("invalid key modified keybindings.yaml")
	}
	if out := s2.handleCommand("/config keys --defaults extra"); !strings.Contains(out, "error:") {
		t.Errorf("extra --defaults arg accepted: %q", out)
	}
}

func TestSetupCommandArgsCompletion(t *testing.T) {
	s := registryTestSession(t)
	set := func(text string) []completionItem {
		s.editBuffer = []rune(text)
		s.cursor = len(s.editBuffer)
		s.completionKey = ""
		s.completionDismissed = false
		s.completionIdx = 0
		return s.computeCompletions()
	}
	has := func(items []completionItem, values ...string) {
		got := map[string]bool{}
		for _, it := range items {
			got[it.Value] = true
		}
		for _, v := range values {
			if !got[v] {
				t.Errorf("completion missing %q in %v", v, got)
			}
		}
	}
	has(set("/config "), "lang", "mode", "model", "theme", "redaction", "keys", "limits", "show", "reload", "cancel")
	has(set("/config lang "), "auto", "ru", "en")
	has(set("/config mode "), "chat", "ask", "read-all", "accept-edits", "full-access", "all")
	has(set("/config redaction "), "disable", "entities", "allowlist", "tags")
	has(set("/config redaction disable "), "true", "false")
	has(set("/config compaction "), "enabled", "reserve-tokens", "keep-recent-tokens", "branch-summary")
	has(set("/config limits "), "bash-timeout-ms", "session-max-cost", "parallel-subagents")
	has(set("/config keys "), "--defaults", "app.model.select")
	has(set("/config keys app.model.select "), "default", "disable")
	help := s.commandHelpText("/config")
	for _, want := range []string{"Usage: /config [<area> [<param>] [<value>]]", "Arguments:", "/config keys --defaults"} {
		if !strings.Contains(help, want) {
			t.Errorf("/config help missing %q:\n%s", want, help)
		}
	}
}

// EOF: "setup_test.go"
