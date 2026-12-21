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

func TestConfigBareOpensTreeAndTabNavigation(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()

	out := s.handleCommand("/config")
	if !strings.Contains(out, "[config] Configuration (config)") || !strings.Contains(out, "config:show") ||
		!strings.Contains(out, "config:validate") || !strings.Contains(out, "config:theme") {
		t.Fatalf("/config root output = %q", out)
	}
	if s.cfgMenu == nil {
		t.Fatalf("/config did not activate config tree menu")
	}
	if got := s.configMenuView(); got.Path != "config" {
		t.Fatalf("bare /config path = %+v", got)
	}
	if got := s.inputPromptPrefix(); !strings.Contains(got, "config") {
		t.Errorf("config prompt prefix = %q", got)
	}
	if label, _ := s.inputModeIndicator(); !strings.Contains(label, "Config") || !strings.Contains(label, "TAB") {
		t.Errorf("config mode indicator = %q", label)
	}
	if !strings.Contains(out, "(1/68)") {
		t.Errorf("root view missing position counter: %q", out)
	}
	// Repeated TAB cycles config branch children and wraps; it never writes editor text.
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView(); got.Selected != 0 || got.Position != "(1/68)" {
		t.Fatalf("first TAB selected=%d pos=%q", got.Selected, got.Position)
	}
	if len(s.editBuffer) != 0 {
		t.Errorf("TAB in config tree changed editor buffer: %q", string(s.editBuffer))
	}
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView(); got.Selected != 1 || got.Position != "(2/68)" {
		t.Errorf("second TAB selected=%d pos=%q", got.Selected, got.Position)
	}
	s.handleKeyName(ctx, "shift+tab", 0, nil)
	if got := s.configMenuView(); got.Selected != 0 {
		t.Errorf("Shift+Tab did not go backwards: selected=%d", got.Selected)
	}
	// Wrap backwards from the first child to the last.
	s.handleKeyName(ctx, "shift+tab", 0, nil)
	if got := s.configMenuView(); got.Selected != 67 || got.Position != "(68/68)" {
		t.Errorf("Shift+Tab wrap selected=%d pos=%q", got.Selected, got.Position)
	}
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView(); got.Selected != 0 {
		t.Errorf("TAB wrap selected=%d", got.Selected)
	}
	// Typing filters and resets the cycle; filter "interface" finds section ui.
	for _, r := range "interface" {
		s.configMenuChar(r)
	}
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView(); len(got.Items) == 0 || got.Items[0].Value != "ui" {
		t.Fatalf("filtered ui items = %+v", got.Items)
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	if got := s.configMenuView(); got.Path != "config:ui" {
		t.Fatalf("Enter did not enter config:ui: %+v", got)
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	if got := s.configMenuView(); got.Path != "config:ui.lang" || !got.Editing {
		t.Fatalf("Enter did not edit config:ui.lang: %+v", got)
	}
	// TAB cycles language choices without spaces and wraps.
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView(); got.Input != "auto" {
		t.Fatalf("first value TAB = %q", got.Input)
	}
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView(); got.Input != "ru" {
		t.Fatalf("second value TAB = %q", got.Input)
	}
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView(); got.Input != "en" {
		t.Fatalf("third value TAB = %q", got.Input)
	}
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView(); got.Input != "auto" {
		t.Fatalf("TAB wrap = %q", got.Input)
	}
	// Cycle to ru and apply.
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView(); got.Input != "ru" {
		t.Fatalf("TAB to ru = %q", got.Input)
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("config menu still active after apply")
	}
	if s.lang != i18n.RU || s.cfg.UI.Lang != "ru" {
		t.Errorf("language not live-applied: session=%q cfg=%q", s.lang, s.cfg.UI.Lang)
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "applied: config:ui.lang=ru") {
		t.Errorf("applied output missing: %v", s.transcript)
	}
}

func TestConfigTreeEscCancelNoWriteAndLiveApply(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	cfgPath := filepath.Join(os.Getenv("WE_AGENT_DIR"), "config.yaml")
	if out := s.handleCommand("/config set config:theme"); !strings.Contains(out, "value>") || s.cfgMenu == nil {
		t.Fatalf("interactive set view = %q", out)
	}
	before, _ := os.ReadFile(cfgPath)
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("Esc did not cancel direct edit")
	}
	if strings.Contains(strings.Join(s.transcript, "\n"), "applied:") {
		t.Errorf("cancelled edit reported applied: %v", s.transcript)
	}
	after, _ := os.ReadFile(cfgPath)
	if string(before) != string(after) {
		t.Fatalf("cancelled edit changed config.yaml")
	}

	// Typing during interactive edit applies via shared menu session.
	s.handleCommand("/config set config:theme")
	s.cfgMenu.input = []rune("gost")
	s.cfgMenu.sess.Input("gost")
	s.handleKeyName(ctx, "enter", 0, nil)
	if s.cfgMenu != nil || s.themeName != "gost" {
		t.Fatalf("interactive theme apply: menu=%v theme=%q", s.cfgMenu, s.themeName)
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "applied: config:theme=gost") {
		t.Errorf("theme apply output missing: %v", s.transcript)
	}
	// Esc in navigation returns one level up; at the root of the opened config
	// branch it closes the menu without writing config.yaml.
	s.handleCommand("/config")
	if got := s.configMenuView(); got.Path != "config" {
		t.Fatalf("bare /config path = %+v", got)
	}
	for _, r := range "interface" {
		s.configMenuChar(r)
	}
	s.handleKeyName(ctx, "tab", 0, nil)
	s.handleKeyName(ctx, "enter", 0, nil)
	if got := s.configMenuView(); got.Path != "config:ui" {
		t.Fatalf("branch enter = %+v", got)
	}
	s.handleKeyName(ctx, "escape", 0, nil)
	if got := s.configMenuView(); got.Path != "config" {
		t.Fatalf("Esc did not return to config branch root: %+v", got)
	}
	before, _ = os.ReadFile(cfgPath)
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("Esc at config branch root did not close config menu")
	}
	after, _ = os.ReadFile(cfgPath)
	if string(before) != string(after) {
		t.Fatalf("Esc at config branch root changed config.yaml")
	}
}

func TestConfigDirectValuesAndLiveApply(t *testing.T) {
	s := setupTestSession(t)
	steps := []struct {
		cmd  string
		want string
	}{
		{"/config set config:theme gost", "applied: config:theme=gost"},
		{"/config set /config:ui.lang ru", "applied: config:ui.lang=ru"},
		{"/config set config:permission-mode ask", "applied: config:permission-mode=ask"},
		{"/config set config:fullscreen-scrollbar hidden", "applied: config:fullscreen-scrollbar=hidden"},
		{"/config set config:double-escape-action fork", "applied: config:double-escape-action=fork"},
		{"/config set config:enable-skill-commands false", "applied: config:enable-skill-commands=false"},
		{"/config set config:scroll-lines 2", "applied: config:scroll-lines=2"},
		{"/config set config:tps-window-seconds 6", "applied: config:tps-window-seconds=6"},
		{"/config set config:quiet-startup header", "applied: config:quiet-startup=header"},
		{"/config set config:tui-mode regular", "applied: config:tui-mode=regular"},
		{"/config set config:log-level debug", "applied: config:log-level=debug"},
		{"/config set config:max-tokens 4096", "applied: config:max-tokens=4096"},
		{"/config set config:max-steps 12", "applied: config:max-steps=12"},
		{"/config set config:auto-continue-at-usage-limit true", "applied: config:auto-continue-at-usage-limit=true"},
		{"/config set config:session-dir /tmp/we-sess", "applied: config:session-dir=/tmp/we-sess"},
		{"/config set config:redaction.entities EMAIL,URL", "applied: config:redaction.entities=EMAIL,URL"},
		{"/config set config:redaction.allowlist alice@example.com", "applied: config:redaction.allowlist=alice@example.com"},
		{"/config set config:redaction.tags SECRETWORD:CUSTOM", "applied: config:redaction.tags=SECRETWORD:CUSTOM"},
		{"/config set config:compaction.enabled false", "applied: config:compaction.enabled=false"},
		{"/config set config:compaction.reserve-tokens 8192", "applied: config:compaction.reserve-tokens=8192"},
		{"/config set config:compaction.keep-recent-tokens 500", "applied: config:compaction.keep-recent-tokens=500"},
		{"/config set config:compaction.branch-summary true", "applied: config:compaction.branch-summary=true"},
		{"/config set config:subagent-max-depth 2", "applied: config:subagent-max-depth=2"},
		{"/config set config:limits.bash-timeout-ms 45000", "applied: config:limits.bash-timeout-ms=45000"},
		{"/config set config:limits.bash-max-output-bytes 32768", "applied: config:limits.bash-max-output-bytes=32768"},
		{"/config set config:limits.read-max-bytes 131072", "applied: config:limits.read-max-bytes=131072"},
		{"/config set config:limits.search-max-lines 100", "applied: config:limits.search-max-lines=100"},
		{"/config set config:limits.llm-timeout-seconds 60", "applied: config:limits.llm-timeout-seconds=60"},
		{"/config set config:limits.extension-timeout-seconds 7", "applied: config:limits.extension-timeout-seconds=7"},
		{"/config set config:limits.session-max-tokens 100000", "applied: config:limits.session-max-tokens=100000"},
		{"/config set config:limits.session-max-cost 1.5", "applied: config:limits.session-max-cost=1.5"},
		{"/config set config:limits.session-max-duration-seconds 300", "applied: config:limits.session-max-duration-seconds=300"},
		{"/config set config:limits.parallel-subagents 3", "applied: config:limits.parallel-subagents=3"},
		{"/config set config:limits.bash-memory-mb 256", "applied: config:limits.bash-memory-mb=256"},
		{"/config set config:limits.bash-process-max 64", "applied: config:limits.bash-process-max=64"},
		{"/config set config:limits.bash-file-size-mb 10", "applied: config:limits.bash-file-size-mb=10"},
		{"/config set config:strict-config true", "applied: config:strict-config=true"},
		{"/config set config:default-project-trust trusted", "applied: config:default-project-trust=trusted"},
		{"/config set config:hide-thinking-block true", "applied: config:hide-thinking-block=true"},
		{"/config set config:mouse false", "applied: config:mouse=false"},
	}
	for _, st := range steps {
		out := s.handleCommand(st.cmd)
		if !strings.Contains(out, st.want) {
			t.Errorf("%s -> %q, want %q", st.cmd, out, st.want)
		}
	}
	masked := s.redaction.Mask("SECRETWORD")
	if !strings.HasPrefix(masked, "__WE_") {
		t.Errorf("live redaction tag not applied: %q", masked)
	}
	out := s.handleCommand("/config set config:redaction.policy send")
	if !strings.Contains(out, "warning: redaction policy send") || !strings.Contains(out, "applied: config:redaction.policy=send") {
		t.Errorf("redaction policy send output = %q", out)
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.UI.Lang != "ru" {
		t.Errorf("persisted UI.Lang = %q", loaded.UI.Lang)
	}
	if loaded.Theme != "gost" || loaded.UI.Lang != "ru" || loaded.PermissionMode != "ask" ||
		loaded.FullscreenScrollbar != "hidden" || loaded.DoubleEscapeAction != "fork" ||
		loaded.EnableSkillCommands || loaded.ScrollLines != 2 || loaded.TpsWindowSeconds != 6 ||
		loaded.QuietStartup != "header" || loaded.TuiMode != "regular" || loaded.LogLevel != "debug" ||
		loaded.MaxTokens != 4096 || loaded.MaxSteps != 12 || !loaded.AutoContinueAtUsageLimit ||
		loaded.SessionDir != "/tmp/we-sess" || loaded.Redaction.Entities == nil || len(loaded.Redaction.Entities) != 2 ||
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
		!loaded.HideThinkingBlock || loaded.Mouse || loaded.Redaction.EffectivePolicy() != config.RedactionPolicySend {
		t.Errorf("persisted config values = %+v", loaded)
	}
	if s.themeName != "gost" || s.lang != i18n.RU || string(s.mode) != "ask" ||
		s.scrollbarMode != "hidden" || s.doubleEscapeAction != "fork" || !s.hideThinking || s.mouse {
		t.Errorf("live state = theme=%q lang=%q mode=%q scrollbar=%q esc=%q hide=%v mouse=%v",
			s.themeName, s.lang, s.mode, s.scrollbarMode, s.doubleEscapeAction, s.hideThinking, s.mouse)
	}
	// Invalid values are fail-closed and do not change the file.
	before, _ := os.ReadFile(filepath.Join(os.Getenv("WE_AGENT_DIR"), "config.yaml"))
	if out := s.handleCommand("/config set config:max-tokens 0"); !strings.Contains(out, "error:") {
		t.Errorf("invalid max-tokens = %q", out)
	}
	if out := s.handleCommand("/config set config:ui.lang xx"); !strings.Contains(out, "error:") {
		t.Errorf("invalid lang = %q", out)
	}
	after, _ := os.ReadFile(filepath.Join(os.Getenv("WE_AGENT_DIR"), "config.yaml"))
	if string(before) != string(after) {
		t.Errorf("invalid config value modified config.yaml")
	}
	// get/show/unset/validate/reload forms.
	if out := s.handleCommand("/config get config:theme"); !strings.Contains(out, "config:theme=gost") {
		t.Errorf("get theme = %q", out)
	}
	if out := s.handleCommand("/config show config.yaml"); !strings.Contains(out, "theme: gost") {
		t.Errorf("show config.yaml = %q", out)
	}
	if out := s.handleCommand("/config show config:theme"); !strings.Contains(out, "config:theme=gost") {
		t.Errorf("show path = %q", out)
	}
	if out := s.handleCommand("/config validate"); !strings.Contains(out, "valid") {
		t.Errorf("validate = %q", out)
	}
	if out := s.handleCommand("/config unset config:theme"); !strings.Contains(out, "unset: config:theme") {
		t.Errorf("unset = %q", out)
	}
	if out := s.handleCommand("/config reload"); !strings.Contains(out, "reloaded:") {
		t.Errorf("reload = %q", out)
	}
}

func TestConfigModelsBranchWizardAndDefault(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	th, _ := LookupTheme("dark")
	s := &session{
		opts:      Options{WorkDir: t.TempDir(), Config: cfg},
		cfg:       cfg,
		mode:      core.PermissionChat,
		modelRef:  "p1/m1",
		themeName: "dark",
		theme:     th,
		redaction: redact.NewDefault(),
		bindings:  LoadKeybindings(filepath.Join(agentDir, "keybindings.yaml")),
	}
	out := s.handleCommand("/config models")
	if !strings.Contains(out, "models:list") || !strings.Contains(out, "models:add") || !strings.Contains(out, "models:default-model") {
		t.Fatalf("/config models view = %q", out)
	}
	s.closeConfigMenu()
	// add with no args opens the existing wizard flow behind the branch operation.
	if out := s.handleCommand("/config models add"); out != "" || !s.wizard {
		t.Fatalf("/config models add did not start wizard: out=%q wizard=%v", out, s.wizard)
	}
	answers := []string{
		"local", "ollama", "http://127.0.0.1:1", "", "m1", "", "Local M1",
		"131072", "8192", "false", "false", "", "3", "Y",
	}
	for i, ans := range answers {
		if !s.wizard {
			t.Fatalf("wizard ended before answer %d", i)
		}
		s.handleWizardInput(ans)
	}
	if s.wizard {
		t.Fatal("wizard did not finish")
	}
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DefaultModel != "local/m1" || loaded.Providers["local"].API != "ollama" {
		t.Fatalf("wizard persisted = %+v", loaded)
	}
	if out := s.handleCommand("/config models list"); !strings.Contains(out, "local/m1") {
		t.Errorf("models list = %q", out)
	}
	if out := s.handleCommand("/config set models:default-model auto"); !strings.Contains(out, "applied: models:default-model=auto") {
		t.Errorf("default-model auto = %q", out)
	}
	if out := s.handleCommand("/config set models:default-model missing/x"); !strings.Contains(out, "error:") {
		t.Errorf("invalid default-model accepted: %q", out)
	}
}

func TestConfigKeysBranchPreservesListEditDefaultsCapture(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	dir := os.Getenv("WE_AGENT_DIR")
	kbPath := filepath.Join(dir, "keybindings.yaml")
	if _, err := os.Stat(kbPath); err == nil {
		t.Fatalf("keybindings.yaml unexpectedly exists before /config keys")
	}
	out := s.handleCommand("/config keys")
	if !strings.Contains(out, "keybindings created:") || !strings.Contains(out, "keys:list") || !strings.Contains(out, "keys:reset") || s.cfgMenu == nil {
		t.Fatalf("/config keys output = %q", out)
	}
	s.closeConfigMenu()
	if _, err := os.Stat(kbPath); err != nil {
		t.Fatalf("keybindings.yaml was not created: %v", err)
	}
	out = s.handleCommand("/config keys tui.editor.cursorLeft Ctrl+L, Alt+X")
	if !strings.Contains(out, "applied: keys:tui.editor.cursorLeft=ctrl+l, alt+x") {
		t.Errorf("direct keys = %q", out)
	}
	kb := LoadKeybindings(kbPath)
	if got := kb.Action("ctrl+l"); got != "tui.editor.cursorLeft" {
		t.Errorf("direct normalized ctrl+l = %q", got)
	}
	if out := s.handleCommand("/config keys list"); !strings.Contains(out, "app.model.select") {
		t.Errorf("keys list = %q", out)
	}
	if out := s.handleCommand("/config keys tui.editor.cursorLeft hyper+k"); !strings.Contains(out, "error:") {
		t.Errorf("invalid key accepted: %q", out)
	}
	// Interactive key capture on a keybinding leaf.
	s.rawMode = true
	if out := s.handleCommand("/config keys app.model.select"); !strings.Contains(out, "value>") || s.cfgMenu == nil {
		t.Fatalf("keys edit view = %q", out)
	}
	s.handleKeyName(ctx, "ctrl+shift+k", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("key capture did not apply/close")
	}
	kb = LoadKeybindings(kbPath)
	if got := kb.Action("ctrl+shift+k"); got != "app.model.select" {
		t.Errorf("captured ctrl+shift+k action = %q, want app.model.select", got)
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "ctrl+shift+k") {
		t.Errorf("captured key echo missing: %v", s.transcript)
	}
	// Existing file is preserved by reopening keys branch.
	s2 := &session{opts: s.opts, cfg: config.Default(), themeName: "dark", theme: s.theme,
		bindings: LoadKeybindings(kbPath), redaction: redact.NewDefault()}
	out = s2.handleCommand("/config keys")
	if strings.Contains(out, "keybindings created:") {
		t.Errorf("existing keybindings.yaml reported as created: %q", out)
	}
	s2.closeConfigMenu()
	kb = LoadKeybindings(kbPath)
	if got := kb.Action("ctrl+shift+k"); got != "app.model.select" {
		t.Errorf("existing custom binding lost: %q", got)
	}
	// defaults/reset restore built-ins.
	out = s2.handleCommand("/config keys --defaults")
	if !strings.Contains(out, "keybindings defaults written:") {
		t.Fatalf("/config keys --defaults = %q", out)
	}
	kb = LoadKeybindings(kbPath)
	keys := kb.Bindings["tui.editor.cursorLeft"]
	if len(keys) != 2 || keys[0] != "left" || keys[1] != "ctrl+b" {
		t.Errorf("defaults not restored: %v", keys)
	}
	out = s2.handleCommand("/config keys reset")
	if !strings.Contains(out, "keybindings reset:") {
		t.Errorf("/config keys reset = %q", out)
	}
	if out := s2.handleCommand("/config keys --defaults extra"); !strings.Contains(out, "error:") {
		t.Errorf("extra --defaults arg accepted: %q", out)
	}
}

func TestConfigBranchPermissionsTrustMCPAuth(t *testing.T) {
	s := setupTestSession(t)
	ws := s.opts.WorkDir
	if out := s.handleCommand("/config permissions allow read README.md --scope project"); !strings.Contains(out, "rule added") {
		t.Fatalf("permissions allow = %q", out)
	}
	if out := s.handleCommand("/config permissions list"); !strings.Contains(out, "read") {
		t.Errorf("permissions list = %q", out)
	}
	if out := s.handleCommand("/config trust status"); !strings.Contains(out, "decision:") {
		t.Fatalf("trust status = %q", out)
	}
	if out := s.handleCommand("/config trust allow " + ws); !strings.Contains(out, "trust trusted") {
		t.Errorf("trust allow = %q", out)
	}
	if out := s.handleCommand("/config trust list"); !strings.Contains(out, "trusted") {
		t.Errorf("trust list = %q", out)
	}
	if out := s.handleCommand("/config mcp list"); !strings.Contains(out, "MCP") && !strings.Contains(out, "mcp") && out == "" {
		t.Errorf("mcp list empty error = %q", out)
	}
	if out := s.handleCommand("/config mcp add --name demo --url https://example.com/mcp"); !strings.Contains(out, "mcp") && !strings.Contains(out, "server") && out == "" {
		t.Errorf("mcp add = %q", out)
	}
	if out := s.handleCommand("/config mcp list"); !strings.Contains(out, "demo") {
		t.Errorf("mcp list after add = %q", out)
	}
	// Auth secrets are never echoed in view/list/status; input is hidden.
	out := s.handleCommand("/config set auth:entries.openai.key sk-super-secret")
	if strings.Contains(out, "sk-super-secret") || !strings.Contains(out, "(hidden)") {
		t.Fatalf("auth set leaked secret or missed hidden marker: %q", out)
	}
	key, err := config.LoadAPIKey(config.DefaultDir(), "openai")
	if err != nil || key != "sk-super-secret" {
		t.Fatalf("stored key = %q err=%v", key, err)
	}
	if out := s.handleCommand("/config get auth:entries.openai.key"); strings.Contains(out, "sk-super-secret") || !strings.Contains(out, "(hidden)") {
		t.Errorf("auth get = %q", out)
	}
	if out := s.handleCommand("/config show auth"); strings.Contains(out, "sk-super-secret") || !strings.Contains(out, "openai") {
		t.Errorf("auth show = %q", out)
	}
	if out := s.handleCommand("/config auth status"); strings.Contains(out, "sk-super-secret") || !strings.Contains(out, "openai") {
		t.Errorf("auth status = %q", out)
	}
	// Hidden interactive auth set.
	out = s.handleCommand("/config auth set local")
	if !strings.Contains(out, "[hidden]") || s.cfgMenu == nil || !s.configMenuView().Sensitive {
		t.Fatalf("hidden auth input view = %q", out)
	}
	if out := s.handleConfigMenuLine("hidden-secret-value"); strings.Contains(out, "hidden-secret-value") {
		t.Fatalf("hidden auth input echoed secret: %q", out)
	}
	if s.cfgMenu != nil {
		t.Fatalf("hidden auth input did not finish")
	}
	key, err = config.LoadAPIKey(config.DefaultDir(), "local")
	if err != nil || key != "hidden-secret-value" {
		t.Errorf("hidden stored key = %q err=%v", key, err)
	}
}

func TestConfigCommandArgsCompletion(t *testing.T) {
	s := registryTestSession(t)
	set := func(text string) []completionItem {
		s.editBuffer = []rune(text)
		s.cursor = len(s.editBuffer)
		s.stopCompletionCycle()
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
	top := set("/config ")
	has(top, "models", "keys", "mcp", "permissions", "trust", "auth", "get", "set", "unset", "show", "validate", "reload", "redaction")
	for _, it := range top {
		if it.Value == "config" {
			t.Errorf("/config completions must not offer the removed config branch token: %v", top)
		}
	}
	has(set("/config set config:theme "), "dark", "gost", "pi")
	if got := set("/config config "); len(got) != 0 {
		t.Errorf("/config config completions = %v, want none (removed token)", got)
	}
	has(set("/config redaction "), "status", "policy", "reset", "preview")
	has(set("/config redaction policy "), "show", "set")
	has(set("/config redaction policy set "), "ask", "mask", "send")
	has(set("/config redaction reset "), "session", "project", "global", "all")
	if got := set("/config redaction status "); len(got) != 0 {
		t.Errorf("/config redaction status TUI completions = %v, want none (no --json in TUI)", got)
	}
	if got := set("/config redaction preview "); len(got) != 0 {
		t.Errorf("/config redaction preview TUI completions = %v, want none (no --json in TUI)", got)
	}
	has(set("/config models "), "list", "add", "edit", "remove", "energy", "calibrate", "default-model")
	has(set("/config keys "), "list", "reset", "app.model.select")
	has(set("/config permissions "), "allow", "deny", "revoke", "reset", "read-all", "all", "list")
	help := s.commandHelpText("/config")
	for _, want := range []string{"Usage: /config", "Arguments:", "/config set config:theme pi", "/config redaction status", "/config models"} {
		if !strings.Contains(help, want) {
			t.Errorf("/config help missing %q:\n%s", want, help)
		}
	}
}

// EOF: "setup_test.go"
