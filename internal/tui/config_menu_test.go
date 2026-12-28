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

func TestConfigThemeTabPicker(t *testing.T) {
	const input = "/config theme"
	ctx := context.Background()
	for _, exit := range []string{"enter", "escape"} {
		t.Run(exit, func(t *testing.T) {
			s := setupTestSession(t)
			s.rawMode = true
			s.editBuffer = []rune(input)
			s.cursor = len(s.editBuffer)
			press := func(key string) { s.handleKeyName(ctx, key, 0, nil) }
			press("tab")
			if s.cfgMenu == nil || !s.configMenuView().Editing {
				t.Fatal("Tab did not open the theme picker")
			}
			press("down")
			press("down")
			press("up")
			want := s.configMenuView().Input
			if want == "" || want == s.themeName || string(s.editBuffer) != input || len(s.cmdHist) != 0 {
				t.Fatalf("picker selection=%q theme=%q input=%q history=%v", want, s.themeName, s.editBuffer, s.cmdHist)
			}
			if _, err := os.Stat(newTUIConfigBase(s).Service().FilePath()); !os.IsNotExist(err) {
				t.Fatalf("config file before confirmation: %v", err)
			}
			press(exit)
			if s.cfgMenu != nil || len(s.cmdHist) != 0 {
				t.Fatalf("picker not closed or editor command submitted: menu=%v history=%v", s.cfgMenu != nil, s.cmdHist)
			}
			if exit == "escape" {
				if s.themeName != "dark" || string(s.editBuffer) != input || s.cursor != len(s.editBuffer) {
					t.Fatalf("cancel changed theme or draft: theme=%q input=%q cursor=%d", s.themeName, s.editBuffer, s.cursor)
				}
				if _, err := os.Stat(newTUIConfigBase(s).Service().FilePath()); !os.IsNotExist(err) {
					t.Fatalf("cancel wrote config: %v", err)
				}
				press("enter")
				if got := transcriptText(s); !strings.Contains(got, "config:theme=dark") || strings.Contains(got, "applied:") {
					t.Fatalf("bare command did not read the theme: %q", got)
				}
				return
			}
			if s.themeName != want || len(s.editBuffer) != 0 {
				t.Fatalf("apply: theme=%q, want %q; input=%q", s.themeName, want, s.editBuffer)
			}
			if got, err := s.configSource().Get("config:theme"); err != nil || got != want {
				t.Fatalf("persisted theme=%q err=%v, want %q", got, err, want)
			}
		})
	}
}

func TestConfigCommandLineThemeTabBranch(t *testing.T) {
	s := setupTestSession(t)
	s.bindings = LoadKeybindings("")
	const input = "/config theme "
	themes := s.themeNames()
	for i, theme := range themes {
		s.stopCompletionCycle()
		s.editBuffer = []rune(input)
		s.cursor = len(s.editBuffer)
		key := func(k string) { s.handleKeyName(context.Background(), k, 0, nil) }
		for _, k := range []string{"tab", "tab", "shift+tab"} {
			key(k)
			if got := string(s.editBuffer); got != input {
				t.Fatalf("%s picked %q", k, got)
			}
		}
		items := s.syncCompletions()
		if len(items) != len(themes) || !strings.Contains(strings.Join(s.completionDisplayLines(items, 80), "\n"), "(1/") {
			t.Fatalf("missing theme menu: %v", items)
		}
		if i == 0 {
			key("up")
		}
		for j := 0; j < i; j++ {
			key("down")
		}
		if string(s.editBuffer) != input {
			t.Fatal("arrow applied suggestion")
		}
		key("tab")
		if got := string(s.editBuffer); got != input+theme {
			t.Fatalf("choice %d: got %q, want %q", i, got, theme)
		}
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
	if out := s2.handleCommand("/models"); !strings.Contains(out, "[config] Models (models)") {
		t.Fatalf("/models = %q", out)
	}
	if got := s2.configMenuView(); got.Path != "models" {
		t.Fatalf("/models path = %+v", got)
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
	// Line mode direct read: a bare path prints the value (ADR-0034).
	out = s.handleCommand("/config theme")
	if !strings.Contains(out, "config:theme=dark") {
		t.Fatalf("direct read = %q", out)
	}
	// Interactive edit stays in the tree: Enter on the leaf loads the value.
	s.handleCommand("/config")
	s.submit(ctx, "theme")
	if got := s.configMenuView(); !got.Editing || got.Input == "" {
		t.Fatalf("tree edit did not load current value: %+v", got)
	}
	s.submit(ctx, "gost")
	if s.cfgMenu != nil || s.themeName != "gost" {
		t.Fatalf("line interactive set failed: menu=%v theme=%q", s.cfgMenu != nil, s.themeName)
	}
}

func TestConfigRedactionStatusAndPreview(t *testing.T) {
	s := setupTestSession(t)
	out := s.handleCommand("/redaction status")
	for _, want := range []string{
		"redaction: enabled", "entities:", "allowlist:", "tags:", "style: surrogate",
		`markers: enabled prefix="#hide[" as-is-prefix="#as-is[" close="]" escape="\\"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("redaction status missing %q:\n%s", want, out)
		}
	}
	preview := s.handleCommand("/redaction preview alice@example.com")
	if strings.Contains(preview, "alice@example.com") || !strings.Contains(preview, "@") || !strings.Contains(preview, ".invalid") {
		t.Errorf("redaction preview = %q", preview)
	}
	asIs := s.handleCommand("/redaction preview keep #as-is[alice@example.com] and bob@example.com")
	if !strings.Contains(asIs, "keep alice@example.com and ") || strings.Contains(asIs, "#as-is[") || strings.Contains(asIs, "bob@example.com") {
		t.Errorf("redaction preview as-is = %q", asIs)
	}
	if out := s.handleCommand("/redaction preview"); !strings.Contains(out, "Preview") || s.cfgMenu == nil {
		t.Errorf("interactive preview = %q menu=%v", out, s.cfgMenu != nil)
	}
	if out := s.handleConfigMenuLine("contact user@example.com"); strings.Contains(out, "user@example.com") || !strings.Contains(out, "@") || !strings.Contains(out, ".invalid") {
		t.Errorf("interactive preview result = %q", out)
	}
	if out := s.handleCommand("/redaction off"); !strings.Contains(out, "unknown operation") {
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
		if !strings.Contains(out, "error: /config config: the config branch was removed (ADR-0034)") ||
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
		{"/redaction status", "redaction: enabled"},
		{"/redaction preview contact user@example.com", ".invalid"},
	} {
		if out := s.handleCommand(tc.cmd); !strings.Contains(out, tc.want) {
			t.Errorf("%s = %q, want %q", tc.cmd, out, tc.want)
		}
	}
	// Other branches are entered by name.
	for _, tc := range []struct{ cmd, want string }{
		{"/models", "[config] Models (models)"},
		{"/keys", "[config] Keybindings (keys)"},
		{"/permissions", "[config] Permissions (permissions)"},
	} {
		out := s.handleCommand(tc.cmd)
		if !strings.Contains(out, tc.want) || s.cfgMenu == nil {
			t.Errorf("%s = %q, want %q", tc.cmd, out, tc.want)
		}
		s.closeConfigMenu()
	}
	// A bare path prints the value; the removed /theme command points at it.
	if out := s.handleCommand("/config theme"); !strings.Contains(out, "config:theme=") {
		t.Errorf("/config theme read = %q", out)
	}
	if out := s.handleCommand("/theme"); !strings.Contains(out, "unknown command") || !strings.Contains(out, "use /config theme") {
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
	defer func() { _ = f.Close() }()
	s.out = f
	if out := s.handleCommand("/config"); !strings.Contains(out, "[config] Configuration (config) (1/66)") {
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
	for _, want := range []string{"[config]", "Configuration", "config:show", "config:theme", "(1/66)", "TAB/Shift+Tab"} {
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
	s.handleCommand("/auth")
	s.submit(ctx, "entries")
	// Reaching the template leaf must not persist a literal <provider> entry.
	out := s.handleCommand("/auth entries.<provider>.key secret")
	if !strings.Contains(out, "error:") {
		t.Fatalf("template auth set accepted: %q", out)
	}
	if out := s.handleCommand("/auth status"); strings.Contains(out, "secret") || strings.Contains(out, "<provider>") {
		t.Fatalf("auth status leaked placeholder/secret: %q", out)
	}
	// The template leaf is never editable and the value stays hidden.
	if out := s.handleCommand("/auth entries.<provider>.key"); strings.Contains(out, "error:") || !strings.Contains(out, "(hidden)") {
		t.Fatalf("template auth read = %q", out)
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
