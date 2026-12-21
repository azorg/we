// File: "config_menu_test.go"

package tui

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestConfigCommandLineSetThemeTabCycle(t *testing.T) {
	s := setupTestSession(t)
	s.bindings = LoadKeybindings("")
	s.editBuffer = []rune("/config set config:theme ")
	s.cursor = len(s.editBuffer)
	s.stopCompletionCycle()

	themes := s.themeNames()
	first := themes[0]
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "/config set config:theme "+first {
		t.Fatalf("first TAB = %q, want %q", got, "/config set config:theme "+first)
	}
	if strings.HasSuffix(string(s.editBuffer), " ") {
		t.Fatalf("TAB forced trailing space: %q", string(s.editBuffer))
	}
	if s.completionDismissed || !s.completionCycleActive {
		t.Fatalf("TAB closed completion cycle: dismissed=%v active=%v", s.completionDismissed, s.completionCycleActive)
	}
	items := s.syncCompletions()
	lines := s.completionDisplayLines(items, 80)
	if len(lines) == 0 || !strings.Contains(strings.Join(lines, "\n"), "(1/") {
		t.Fatalf("completion display missing counter: %q", lines)
	}
	// Repeated TAB cycles all theme values in order and wraps without spaces.
	for i := 1; i < len(themes); i++ {
		s.handleKeyName(context.Background(), "tab", 0, nil)
		want := "/config set config:theme " + themes[i]
		got := string(s.editBuffer)
		if got != want {
			t.Fatalf("TAB %d = %q, want %q", i+1, got, want)
		}
		if strings.HasSuffix(got, " ") {
			t.Fatalf("TAB %d added space: %q", i+1, got)
		}
	}
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := string(s.editBuffer); got != "/config set config:theme "+first {
		t.Fatalf("TAB wrap = %q, want first %q", got, first)
	}
	// Shift+Tab goes backwards.
	s.handleKeyName(context.Background(), "shift+tab", 0, nil)
	if got := string(s.editBuffer); got != "/config set config:theme "+themes[len(themes)-1] {
		t.Fatalf("Shift+Tab = %q, want last %q", got, themes[len(themes)-1])
	}
	if s.completionDismissed {
		t.Fatalf("Shift+Tab dismissed completion menu")
	}
	// Typing resets the cycle.
	s.stopCompletionCycle()
	s.editBuffer = []rune("/config set config:theme g")
	s.cursor = len(s.editBuffer)
	s.handleKeyName(context.Background(), "tab", 0, nil)
	got := string(s.editBuffer)
	if !strings.HasPrefix(got, "/config set config:theme g") || strings.HasSuffix(got, " ") {
		t.Fatalf("typed-prefix TAB = %q", got)
	}
	s.handleKeyName(context.Background(), "tab", 0, nil)
	second := string(s.editBuffer)
	if second == got {
		t.Fatalf("repeated prefix TAB did not cycle: %q", second)
	}
}

func TestConfigTreeRootToLeafByTabAndOperation(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	out := s.handleCommand("/config")
	if !strings.Contains(out, "[config] Configuration (config)") || !strings.Contains(out, "config:show") {
		t.Fatalf("/config = %q", out)
	}
	// Bare /config opens the config.yaml branch directly (implicit default branch).
	if got := s.configMenuView(); got.Path != "config" {
		t.Fatalf("bare /config path = %+v", got)
	}
	// Cycle children with TAB to theme (show, validate, reload, theme).
	for i := 0; i < 4; i++ {
		s.handleKeyName(ctx, "tab", 0, nil)
	}
	view := s.configMenuView()
	if len(view.Items) == 0 || view.Selected < 0 || view.Items[view.Selected].Value != "theme" {
		t.Fatalf("TAB to theme selected=%d items=%+v", view.Selected, view.Items)
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	if got := s.configMenuView(); got.Path != "config:theme" || !got.Editing || got.Input != config.DefaultTheme {
		t.Fatalf("theme edit view = %+v", got)
	}
	// Target a known theme via TAB cycle and apply.
	for i := 0; i < len(s.themeNames()); i++ {
		if s.configMenuView().Input == "gost" {
			break
		}
		s.handleKeyName(ctx, "tab", 0, nil)
	}
	if got := s.configMenuView(); got.Input != "gost" {
		t.Fatalf("TAB cycle to gost failed: %q", got.Input)
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	if s.cfgMenu != nil || s.themeName != "gost" {
		t.Fatalf("apply theme: menu=%v theme=%q", s.cfgMenu, s.themeName)
	}

	// Other branches are entered by name: /config models opens the models.yaml tree.
	s2 := setupTestSession(t)
	if out := s2.handleCommand("/config models"); !strings.Contains(out, "[config] Models (models)") {
		t.Fatalf("/config models = %q", out)
	}
	if got := s2.configMenuView(); got.Path != "models" {
		t.Fatalf("/config models path = %+v", got)
	}
	s2.handleKeyName(ctx, "tab", 0, nil)
	s2.handleKeyName(ctx, "tab", 0, nil)
	view = s2.configMenuView()
	if view.Selected < 0 || view.Items[view.Selected].Value != "add" {
		t.Fatalf("TAB to models:add selected=%d", view.Selected)
	}
	s2.handleKeyName(ctx, "enter", 0, nil)
	if s2.cfgMenu != nil || !s2.wizard {
		t.Fatalf("models:add did not start wizard: menu=%v wizard=%v", s2.cfgMenu != nil, s2.wizard)
	}
}

func TestConfigMenuLineModeTreeAndHiddenAuth(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	out := s.handleCommand("/config")
	if !strings.Contains(out, "[config] Configuration (config)") || !strings.Contains(out, "config:theme") || s.cfgMenu == nil {
		t.Fatalf("/config = %q", out)
	}
	if got := s.configMenuView(); got.Path != "config" {
		t.Fatalf("bare /config path = %+v", got)
	}
	s.submit(ctx, "ui")
	s.submit(ctx, "lang")
	if got := s.configMenuView(); got.Path != "config:ui.lang" || !got.Editing {
		t.Fatalf("line navigation to lang = %+v", got)
	}
	s.submit(ctx, "ru")
	if s.cfgMenu != nil || s.lang != "ru" {
		t.Fatalf("line apply ui.lang: menu=%v lang=%q", s.cfgMenu != nil, s.lang)
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "applied: config:ui.lang=ru") {
		t.Errorf("line apply output missing: %v", s.transcript)
	}
	// Line mode interactive direct edit with current value.
	out = s.handleCommand("/config set config:theme")
	if !strings.Contains(out, "value>") {
		t.Fatalf("interactive set view = %q", out)
	}
	if s.configMenuView().Input == "" {
		t.Fatalf("interactive set did not load current value: %+v", s.configMenuView())
	}
	s.submit(ctx, "gost")
	if s.cfgMenu != nil || s.themeName != "gost" {
		t.Fatalf("line interactive set failed: menu=%v theme=%q", s.cfgMenu != nil, s.themeName)
	}
}

func TestConfigRedactionStatusAndPreview(t *testing.T) {
	s := setupTestSession(t)
	out := s.handleCommand("/config redaction status")
	for _, want := range []string{
		"redaction: enabled", "entities:", "allowlist:", "tags:", "style: placeholder",
		`markers: enabled prefix="#hide[" close="]" escape="\\"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("redaction status missing %q:\n%s", want, out)
		}
	}
	preview := s.handleCommand("/config redaction preview alice@example.com")
	if strings.Contains(preview, "alice@example.com") || !strings.Contains(preview, "__WE_") {
		t.Errorf("redaction preview = %q", preview)
	}
	if out := s.handleCommand("/config redaction preview"); !strings.Contains(out, "Preview") || s.cfgMenu == nil {
		t.Errorf("interactive preview = %q menu=%v", out, s.cfgMenu != nil)
	}
	if out := s.handleConfigMenuLine("contact user@example.com"); strings.Contains(out, "user@example.com") || !strings.Contains(out, "__WE_") {
		t.Errorf("interactive preview result = %q", out)
	}
	if out := s.handleCommand("/config redaction off"); !strings.Contains(out, "not an operation") {
		t.Errorf("removed redaction setting = %q", out)
	}
}

func TestConfigBranchImplicitRemovedHint(t *testing.T) {
	s := setupTestSession(t)
	// The config branch token is removed: every old spelling fails closed with
	// the canonical-form hint and never executes or writes.
	for _, cmd := range []string{
		"/config config",
		"/config config show",
		"/config config redaction status",
		"/config config set config:theme gost",
	} {
		out := s.handleCommand(cmd)
		if !strings.Contains(out, "error: /config config: the config branch is the default") ||
			!strings.Contains(out, "/config <operation> (show|validate|reload|redaction)") ||
			strings.Contains(out, "applied:") || s.cfgMenu != nil {
			t.Errorf("%s = %q menu=%v", cmd, out, s.cfgMenu != nil)
		}
	}
	if s.themeName == "gost" {
		t.Fatalf("removed config branch token applied a theme")
	}
	// Positive implicit-branch forms (without the repeated config token).
	for _, tc := range []struct{ cmd, want string }{
		{"/config show", "theme:"},
		{"/config validate", "valid"},
		{"/config reload", "reloaded:"},
		{"/config redaction status", "redaction: enabled"},
		{"/config redaction preview contact user@example.com", "__WE_"},
	} {
		if out := s.handleCommand(tc.cmd); !strings.Contains(out, tc.want) {
			t.Errorf("%s = %q, want %q", tc.cmd, out, tc.want)
		}
	}
	// Other branches are entered by name.
	for _, tc := range []struct{ cmd, want string }{
		{"/config models", "[config] Models (models)"},
		{"/config keys", "[config] Keybindings (keys)"},
		{"/config permissions", "[config] Permissions (permissions)"},
	} {
		out := s.handleCommand(tc.cmd)
		if !strings.Contains(out, tc.want) || s.cfgMenu == nil {
			t.Errorf("%s = %q, want %q", tc.cmd, out, tc.want)
		}
		s.closeConfigMenu()
	}
	// Old area hints point at the implicit /config root, not /config config.
	if out := s.handleCommand("/config theme"); !strings.Contains(out, "(or /config)") || strings.Contains(out, "/config config") {
		t.Errorf("/config theme hint = %q", out)
	}
	if out := s.handleCommand("/theme"); !strings.Contains(out, "(or /config)") || strings.Contains(out, "/config config") {
		t.Errorf("/theme hint = %q", out)
	}
}

func TestConfigMenuRender80x24PlainAndNoColor(t *testing.T) {
	s := setupTestSession(t)
	s.rawMode = true
	s.colors = false
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s.out = f
	if out := s.handleCommand("/config"); !strings.Contains(out, "[config] Configuration (config) (1/68)") {
		t.Fatalf("/config view = %q", out)
	}
	s.renderRawAt(f, nil, 80, 24)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	raw := string(data)
	plain := ansiAnyRE.ReplaceAllString(raw, "")
	plain = strings.ReplaceAll(plain, "\r\n", "\n")
	for _, want := range []string{"[config]", "Configuration", "config:show", "config:theme", "(1/68)", "TAB/Shift+Tab"} {
		if !strings.Contains(plain, want) {
			t.Errorf("80x24 plain config menu missing %q:\n%s", want, plain)
		}
	}
	if strings.Contains(raw, "\x1b[38;") || strings.Contains(raw, "\x1b[48;") {
		t.Errorf("NO_COLOR render emitted SGR colors: %q", raw)
	}
}

func TestConfigAuthTemplateDoesNotStorePlaceholder(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	s.handleCommand("/config auth")
	s.submit(ctx, "entries")
	// Reaching the template leaf must not persist a literal <provider> entry.
	out := s.handleCommand("/config set auth:entries.<provider>.key secret")
	if !strings.Contains(out, "error:") {
		t.Fatalf("template auth set accepted: %q", out)
	}
	if out := s.handleCommand("/config auth status"); strings.Contains(out, "secret") || strings.Contains(out, "<provider>") {
		t.Fatalf("auth status leaked placeholder/secret: %q", out)
	}
	// Secret interactive input on the template is hidden and fail-closed.
	if out := s.handleCommand("/config set auth:entries.<provider>.key"); s.cfgMenu == nil || !strings.Contains(out, "[hidden]") {
		t.Fatalf("template auth edit view = %q", out)
	}
	s.configMenuChar('s')
	if out := s.configMenuText(s.configMenuView()); strings.Contains(out, "s") && strings.Contains(out, "value> s") {
		t.Fatalf("hidden template input leaked: %q", out)
	}
	if out := s.configMenuKey("enter"); !strings.Contains(out, "error:") || s.cfgMenu == nil {
		t.Fatalf("hidden template submit = %q active=%v", out, s.cfgMenu != nil)
	}
	// Cleanup.
	s.closeConfigMenu()
}

func TestConfigLineModeRunScriptedTree(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	ws := t.TempDir()
	var out bytes.Buffer
	input := "/config\ntheme\ngost\n/quit\n"
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), Redaction: nil,
		ModelRef: "p1/m1", Mode: "chat", SkipSetupWizard: true,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{"[config]", "config:theme", "applied: config:theme=gost"} {
		if !strings.Contains(text, want) {
			t.Errorf("line-mode tree output missing %q:\n%s", want, text)
		}
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "gost" {
		t.Errorf("persisted theme = %q", cfg.Theme)
	}
}

// EOF: "config_menu_test.go"
