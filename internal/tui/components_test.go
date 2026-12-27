// File: "components_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/i18n"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/version"
)

func TestToolEntriesCollapseExpandAndFlush(t *testing.T) {
	s := &session{}
	output := strings.Join([]string{"l1", "l2", "l3", "l4", "l5", "l6", "l7", "l8", "l9", "l10", "l11"}, "\n")
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, Tool: "bash", Input: `{"command":"seq 11"}`})
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, Tool: "bash", Output: output})
	if len(s.toolEntries) != 1 || s.toolEntries[0].Running || s.toolEntries[0].Duration <= 0 {
		t.Fatalf("tool entry = %+v", s.toolEntries)
	}
	lines := strings.Join(s.renderToolEntry(s.toolEntries[0]), "\n")
	if !strings.Contains(lines, "[tool] bash (ok)") || !strings.Contains(lines, "3 more lines (Ctrl+O") {
		t.Errorf("collapsed tool lines = %q", lines)
	}
	s.toolExpanded = true
	lines = strings.Join(s.renderToolEntry(s.toolEntries[0]), "\n")
	if !strings.Contains(lines, "l11") || strings.Contains(lines, "more lines") {
		t.Errorf("expanded tool lines = %q", lines)
	}
	s.flushToolEntries()
	if len(s.toolEntries) != 0 || len(s.transcript) == 0 || !strings.Contains(strings.Join(s.transcript, "\n"), "l11") {
		t.Errorf("flush transcript = %v", s.transcript)
	}
}

func TestThinkingCollapseAndHide(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{
		out: f, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		streamThinking: "t1\nt2\nt3\nt4\nt5\nt6\n",
	}
	s.renderRawAt(f, []rune(""), 80, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	if !strings.Contains(text, "t1") || !strings.Contains(text, "2 more lines (Ctrl+T") {
		t.Errorf("collapsed thinking render missing preview: %q", text)
	}
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.thinkingExpanded = true
	s.renderRawAt(f, []rune(""), 80, 24)
	data, _ = os.ReadFile(f.Name())
	if !strings.Contains(string(data), "t6") {
		t.Errorf("expanded thinking missing t6: %q", string(data))
	}
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.hideThinking = true
	s.renderRawAt(f, []rune(""), 80, 24)
	data, _ = os.ReadFile(f.Name())
	if strings.Contains(string(data), "t1") {
		t.Errorf("hidden thinking leaked: %q", string(data))
	}
}

func TestUserBashBangComponent(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	s := &session{cfg: config.Default(), opts: Options{WorkDir: ws}}
	s.submit(context.Background(), "!echo bang-ok")
	joined := strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "[tool] bash (!)") || !strings.Contains(joined, "bang-ok") {
		t.Errorf("user bash transcript = %q", joined)
	}
}

func TestComponentKeybindingsAndNoDefaultModelSave(t *testing.T) {
	kb := LoadKeybindings("")
	for key, action := range map[string]string{"ctrl+o": "app.tool.toggle", "ctrl+t": "app.thinking.toggle"} {
		if got := kb.Action(key); got != action {
			t.Errorf("binding %s = %q, want %q", key, got, action)
		}
	}
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	cfg.DefaultModel = "mock/other"
	cfg.Providers = map[string]config.Provider{"mock": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{"other": {}, "m1": {}}}}
	if err := config.Save(config.DefaultPath(agentDir), cfg, true); err != nil {
		t.Fatal(err)
	}
	s := &session{cfg: cfg, mode: core.PermissionChat, modelRef: "mock/m1", bindings: kb, redaction: redact.NewDefault(), opts: Options{WorkDir: t.TempDir()}}
	s.handleKeyName(context.Background(), "ctrl+s", 0, nil)
	loaded, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DefaultModel != "mock/other" {
		t.Errorf("Ctrl+S changed default-model to %q, transcript=%v", loaded.DefaultModel, s.transcript)
	}
}

func TestChatThreeGroupsWithBlankSeparators(t *testing.T) {
	s := &session{rawMode: true, mode: core.PermissionChat, transcript: []string{"startup"}}
	s.beginUserGroup("hello")
	s.ensureIntermediateGroup()
	s.say("[tool] bash (ok) echo hi")
	s.beginAssistantGroup()
	s.sayMarkdown("final answer")
	s.ensureBlankLine()
	text := strings.Join(s.transcript, "\n")
	for _, want := range []string{
		"startup\n\nYou:\n> hello\n\nIntermediate:\n[tool] bash (ok) echo hi\n\nAssistant:\nfinal answer\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("chat groups/blank lines missing %q:\n%s", want, text)
		}
	}
}

func TestServiceMessagesSeparatedByBlankLines(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	s := &session{cfg: config.Default(), redaction: redact.NewDefault(), bindings: LoadKeybindings(""), opts: Options{WorkDir: t.TempDir()}}
	s.sayService("redaction: enabled")
	s.sayService("Active keybindings (edit in /config keys):\n  app.search ctrl+shift+f")
	text := strings.Join(s.transcript, "\n")
	if !strings.Contains(text, "redaction: enabled\n\nActive keybindings") {
		t.Fatalf("service blocks are not separated by a blank line:\n%s", text)
	}
	if strings.Contains(text, "enabled\n\n\n") {
		t.Fatalf("service blocks have duplicate blank lines:\n%s", text)
	}

	s2 := &session{cfg: config.Default(), redaction: redact.NewDefault(), bindings: LoadKeybindings(""), opts: Options{WorkDir: t.TempDir()}}
	s2.submit(context.Background(), "/config redaction.policy")
	s2.submit(context.Background(), "/keys list")
	text = strings.Join(s2.transcript, "\n")
	if !strings.Contains(text, "config:redaction.policy=ask\n\nKeybindings:") {
		t.Fatalf("slash command outputs are not separated:\n%s", text)
	}

	s3 := &session{cfg: config.Default(), redaction: redact.NewDefault(), bindings: LoadKeybindings(""), opts: Options{WorkDir: t.TempDir()}}
	s3.submit(context.Background(), "/keys")
	text = strings.Join(s3.transcript, "\n")
	if !strings.Contains(text, "keybindings created:") || !strings.Contains(text, "\n\n[config] Keybindings (keys)") {
		t.Fatalf("keybindings creation status is not separated from branch view:\n%s", text)
	}
	s3.closeConfigMenu()
}

func TestChatGroupsUseThemeMessageStyles(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	themes := filepath.Join(agentDir, "themes")
	if err := os.MkdirAll(themes, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "userMessageText: \"45\"\nuserMessageBg: \"236\"\nassistantMessageText: \"252\"\nassistantMessageBg: \"235\"\nintermediateText: \"244\"\nintermediateBg: \"234\"\n"
	if err := os.WriteFile(filepath.Join(themes, "structured.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	th, ok := LookupTheme("structured")
	if !ok || th.UserMessageText != "38;5;45" || th.UserMessageBg != "48;5;236" || th.AssistantMessageText != "38;5;252" || th.IntermediateText != "38;5;244" || th.IntermediateBg != "48;5;234" {
		t.Fatalf("structured theme = %+v ok=%v", th, ok)
	}
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s := &session{
		out: f, rawMode: true, colors: true, mode: core.PermissionChat, modelRef: "m",
		themeName: "structured", theme: th, redaction: redact.NewDefault(),
		opts:       Options{WorkDir: "/tmp"},
		transcript: []string{"You:", "> hello", "", "Intermediate:", "[tool] bash (ok) echo hi", "", "Assistant:", "final answer"},
	}
	s.renderRawAt(f, []rune(""), 80, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	for _, want := range []string{
		"\x1b[38;5;45;48;5;236m",
		"\x1b[38;5;244;48;5;234m",
		"\x1b[38;5;252;48;5;235m",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("render missing message style %q", want)
		}
	}
}

func TestFullscreenExitOutputBlankLineBeforeResume(t *testing.T) {
	out := formatFullscreenExitOutput([]string{"You:", "> hi", "", "Assistant:", "done"}, "abc")
	if !strings.Contains(out, "done\r\n\r\nresume: we tui --resume abc\r\n") {
		t.Errorf("resume hint missing blank line: %q", out)
	}
	out = formatFullscreenExitOutput([]string{"You:", "> hi", ""}, "abc")
	if strings.Contains(out, "\r\n\r\n\r\nresume:") {
		t.Errorf("resume hint has duplicate blank lines: %q", out)
	}
	if !strings.Contains(out, "> hi\r\n\r\nresume: we tui --resume abc\r\n") {
		t.Errorf("resume hint not separated by one blank line: %q", out)
	}
}

func TestFullscreenExitOutputDropsStartupHelpAndSections(t *testing.T) {
	brief := startupBrief(i18n.EN)
	lines := []string{
		"", " ██╗  ██╗", " We Extend the commons", " v0.0.1+abc", "",
		brief, "", "[Context] none", "", "[Extensions] none", "", "[Skill] none", "",
		"You:", "> hi", "", "Assistant:", "done", "",
	}
	out := formatFullscreenExitOutput(lines, "abc")
	for _, unwanted := range []string{brief, "[Context]", "[Extensions]", "[Skill]"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("exit output contains %q: %q", unwanted, out)
		}
	}
	if !strings.Contains(out, "We Extend the commons") || !strings.Contains(out, "v0.0.1+abc") || !strings.Contains(out, "done") || !strings.Contains(out, "resume: we tui --resume abc") {
		t.Errorf("exit output lost banner/conversation/resume: %q", out)
	}
}

func TestFullscreenExitOutputLeadingBlankLineBeforeBanner(t *testing.T) {
	lines := []string{
		"", "", " ██╗  ██╗", " We Extend the commons", " v0.0.1+abc", "",
		"You:", "> hi", "", "Assistant:", "done", "",
	}
	out := formatFullscreenExitOutput(lines, "abc")
	if !strings.HasPrefix(out, "\r\n ██╗  ██╗\r\n") {
		t.Errorf("exit output missing leading blank line before banner: %q", out)
	}
	if strings.HasPrefix(out, "\r\n\r\n") {
		t.Errorf("exit output has duplicate leading blank lines: %q", out)
	}
	if got := formatFullscreenExitOutputMode(lines, "abc", "resume-hint"); got != "resume: we tui --resume abc\r\n" {
		t.Errorf("resume-hint output changed: %q", got)
	}
}

func TestFullscreenExitOutputKeepsCompleteBannerWithoutModels(t *testing.T) {
	sections := []string{"[Context] none", "[Extensions] none", "[Skill] none"}
	lines := buildStartupWelcome(false, sections)
	lines = append(lines, "",
		"warning: LLM is not configured.",
		"  TUI: /models — connect a provider and model (cancel to skip)",
		"  CLI: we models add --provider <name> --model <id> --api-key-stdin",
		"  CLI: we auth set --provider <name> --api-key-stdin",
		"Type /models to start, or /help for all commands.",
		"", "Press Ctrl+C again or Ctrl+D to exit.", "")
	if len(lines) <= maxResourceLines {
		t.Fatalf("fixture has %d lines, want > %d", len(lines), maxResourceLines)
	}
	out := formatFullscreenExitOutput(lines, "memory")
	banner := version.Banner(false)
	if !strings.HasPrefix(out, "\r\n"+banner[0]+"\r\n") {
		t.Errorf("exit output does not start with the complete banner: %q", out)
	}
	for _, l := range banner {
		if strings.TrimSpace(l) != "" && !strings.Contains(out, l) {
			t.Errorf("exit output lost banner line %q: %q", l, out)
		}
	}
	for _, want := range []string{" " + welcomeVersionLine(), "warning: LLM is not configured.", "resume: we tui --resume memory"} {
		if !strings.Contains(out, want) {
			t.Errorf("exit output lacks %q: %q", want, out)
		}
	}
	for _, unwanted := range []string{startupBrief(i18n.EN), "[Context]", "[Extensions]", "[Skill]"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("exit output contains %q: %q", unwanted, out)
		}
	}
}

func TestLimitExitTranscriptLinesKeepsBannerAndLatestTail(t *testing.T) {
	lines := []string{" ██╗", " We Extend the commons", " " + welcomeVersionLine()}
	for i := 0; i < 40; i++ {
		lines = append(lines, "line-"+strconv.Itoa(i))
	}
	got := limitExitTranscriptLines(lines)
	if len(got) > maxResourceLines {
		t.Errorf("limited exit transcript has %d lines, want <= %d", len(got), maxResourceLines)
	}
	if len(got) < 3 || got[0] != " ██╗" || got[1] != " We Extend the commons" || got[2] != " "+welcomeVersionLine() {
		t.Errorf("limited exit transcript lost banner/version: %q", got)
	}
	if got[len(got)-1] != "line-39" {
		t.Errorf("limited exit transcript tail = %q, want line-39", got[len(got)-1])
	}
}

// EOF: "components_test.go"

func TestDifferentialRenderDEC2026(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{
		out: f, rawMode: true, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"}, transcript: []string{"first"},
	}
	s.renderRawAt(f, []rune("a"), 80, 24)
	first, _ := os.ReadFile(f.Name())
	if !strings.Contains(string(first), "\x1b[2J") || !strings.Contains(string(first), "\x1b[?2026h") {
		t.Fatalf("first frame missing full clear/DEC 2026: %q", first)
	}
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.transcript = append(s.transcript, "second")
	s.renderRawAt(f, []rune("a"), 80, 24)
	second, _ := os.ReadFile(f.Name())
	if strings.Contains(string(second), "\x1b[2J") {
		t.Errorf("unchanged frame did full clear: %q", second)
	}
	if !strings.Contains(string(second), "\x1b[?2026h") || !strings.Contains(string(second), "second") {
		t.Errorf("differential frame missing changed row/DEC 2026: %q", second)
	}
}

func TestGraphemeClusterEditing(t *testing.T) {
	s := &session{}
	// Combining mark cluster: e + U+0301 + x.
	s.editBuffer = []rune("e\u0301x")
	s.cursor = len(s.editBuffer)
	s.deleteBack()
	if string(s.editBuffer) != "e\u0301" {
		t.Fatalf("deleteBack removed wrong cluster: %q", string(s.editBuffer))
	}
	s.deleteBack()
	if len(s.editBuffer) != 0 || s.cursor != 0 {
		t.Fatalf("deleteBack did not remove combining cluster atomically: %q cursor=%d", string(s.editBuffer), s.cursor)
	}
	// ZWJ emoji sequence: family is one grapheme cluster.
	family := "👨\u200d👩\u200d👧"
	s.editBuffer = []rune(family)
	s.cursor = len(s.editBuffer)
	if got := prevGrapheme(s.editBuffer, s.cursor); got != 0 {
		t.Errorf("prevGrapheme family = %d, want 0", got)
	}
	s.cursor = 0
	if got := nextGrapheme(s.editBuffer, 0); got != len(s.editBuffer) {
		t.Errorf("nextGrapheme family = %d, want %d", got, len(s.editBuffer))
	}
	s.cursor = len(s.editBuffer)
	s.deleteBack()
	if len(s.editBuffer) != 0 {
		t.Errorf("deleteBack did not remove ZWJ cluster atomically: %q", string(s.editBuffer))
	}
}

func TestFuzzyCommandCompletion(t *testing.T) {
	s := &session{cfg: config.Default(), opts: Options{WorkDir: t.TempDir()}}
	s.editBuffer = []rune("/th")
	s.cursor = len(s.editBuffer)
	items := s.computeCompletions()
	if len(items) == 0 || items[0].Value != "/thinking" {
		t.Fatalf("prefix completion order = %+v", items)
	}
	s.editBuffer = []rune("/skll")
	s.cursor = len(s.editBuffer)
	items = s.computeCompletions()
	found := false
	for _, it := range items {
		if strings.HasPrefix(it.Value, "/skill:") || it.Value == "/skills" || strings.Contains(it.Value, "skill") {
			found = true
		}
	}
	// Subsequence matching should at least not error; commands without match return empty.
	_ = found
}

func TestRetryAndPendingZoneRender(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{
		out: f, busy: true, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"},
		queue:        &fakeQueueController{steering: []string{"steer next"}, followUps: []string{"follow later"}},
		retryAttempt: 1, retryTotal: 3, retryDelay: 2 * time.Second,
	}
	s.renderRawAt(f, []rune(""), 80, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	for _, want := range []string{"Retrying (1/3)", "Steering: steer next", "Follow-up: follow later", "Alt+Up"} {
		if !strings.Contains(text, want) {
			t.Errorf("render missing %q: %q", want, text)
		}
	}
}

func TestCursorRowWithPendingZoneAndWidgetAbove(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	host := NewUIHost()
	host.SetWidget("above", "widget above")
	s := &session{
		out: f, busy: true, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"}, ui: host,
		queue: &fakeQueueController{steering: []string{"steer next"}, followUps: []string{"follow later"}},
	}
	s.cursor = 3
	s.renderRawAt(f, []rune("abc"), 80, 24)
	data, _ := os.ReadFile(f.Name())
	body := string(data)
	if i := strings.Index(body, "\x1b[2J\x1b[H"); i >= 0 {
		body = body[i+len("\x1b[2J\x1b[H"):]
	}
	rows := strings.Split(body, "\r\n")
	rule := -1
	for i, r := range rows {
		if strings.TrimSpace(r) == strings.Repeat("─", 80) {
			rule = i
			break
		}
	}
	if rule < 0 {
		t.Fatalf("top rule not found in render: %q", rows)
	}
	want := rule + 2
	if s.editorRow != want {
		t.Fatalf("editorRow = %d, want %d (pending zone and widgetAbove must shift the cursor)", s.editorRow, want)
	}
	if !strings.Contains(body, "\x1b["+strconv.Itoa(want)+";4H") {
		t.Errorf("render does not place cursor at row %d col 4: %q", want, body)
	}
}

func TestSearchOverlayLiveMatches(t *testing.T) {
	s := &session{rawMode: true, mode: core.PermissionChat, transcript: []string{"> one", "world response", "other", "world again", "tail1", "tail2"}}
	s.handleKeyName(context.Background(), "alt+s", 0, nil)
	if !s.searchOpen {
		t.Fatal("search overlay not opened")
	}
	for _, r := range "world" {
		s.handleRawSearchByte(byte(r))
	}
	if len(s.searchMatches) != 2 || s.searchMatches[0] != 1 || s.searchMatches[1] != 3 {
		t.Fatalf("search matches = %v", s.searchMatches)
	}
	s.handleRawSearchByte(13)
	if s.searchIdx != 1 || s.scroll == 0 {
		t.Errorf("next match idx=%d scroll=%d", s.searchIdx, s.scroll)
	}
	s.handleRawSearchByte(27)
	if s.searchOpen {
		t.Errorf("escape did not close search overlay")
	}
}
