// File: "prompt_panel_test.go"

package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/markdown"
)

func renderPromptFrame(t *testing.T, s *session, cols, rows int) []string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "main-prompt-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s.renderRawAt(f, s.editBuffer, cols, rows)
	return append([]string(nil), s.lastFrame...)
}

func findFrameRow(frame []string, prefix string) int {
	for i, ln := range frame {
		if strings.HasPrefix(ln, prefix) {
			return i
		}
	}
	return -1
}

// promptPanelBetween returns the visible prompt panel content lines between
// the top rule ("─ prompt …") and the bottom toggle rule on the current tab.
func promptPanelBetween(t *testing.T, frame []string) string {
	t.Helper()
	promptIdx := findFrameRow(frame, "─ prompt ")
	if promptIdx < 0 {
		t.Fatalf("prompt panel top rule missing: %q", frame)
	}
	bottomIdx := -1
	for i := promptIdx + 1; i < len(frame); i++ {
		if strings.HasPrefix(frame[i], "─ hide") || strings.HasPrefix(frame[i], "─ expand") {
			bottomIdx = i
			break
		}
	}
	if bottomIdx < 0 {
		t.Fatalf("prompt panel bottom rule missing: %q", frame)
	}
	return strings.Join(frame[promptIdx+1:bottomIdx], "\n")
}

// TestMainPromptPanelToggleMouseAndLayout pins REQ-TUI-042: the session
// prompt history panel on the main tab, the hidden Alt+Down easter egg in
// normal input mode, the working-only expand/hide hint, mouse and Alt+Down
// toggling, the preserved editor draft and the independent state of the
// subagent prompt panel.
func TestMainPromptPanelToggleMouseAndLayout(t *testing.T) {
	s := newSubagentTestSession(t)
	s.colors = false
	s.editBuffer = []rune("draft text")
	s.cursor = len(s.editBuffer)
	s.recordPrompt("first prompt about alpha")
	s.recordPrompt("second prompt\nwith two lines")

	// Normal input mode (agent not working): plain editor bottom rule, no
	// expand/hide hint; the feature stays available as an easter egg.
	frame := renderPromptFrame(t, s, 80, 24)
	rules := subagentRuleRows(frame, 80)
	if len(rules) != 2 || rules[0] != 19 || rules[1] != 21 {
		t.Fatalf("collapsed main rules = %v, want editor rules [19 21]: %q", rules, frame)
	}
	if frame[rules[0]] != strings.Repeat("─", 80) || frame[rules[1]] != strings.Repeat("─", 80) {
		t.Errorf("idle main editor rules must stay plain: %q / %q", frame[rules[0]], frame[rules[1]])
	}
	if joined := strings.Join(frame, "\n"); strings.Contains(joined, "expand") || strings.Contains(joined, "Alt+Down") {
		t.Errorf("idle main tab leaks the prompt panel hint: %q", frame)
	}
	if s.mainPrompt.ruleRow != rules[1]+1 {
		t.Errorf("main prompt rule hit row = %d, want %d", s.mainPrompt.ruleRow, rules[1]+1)
	}
	if s.mainPromptPanelActive() {
		t.Error("collapsed main panel must not own the editor")
	}

	// While the agent is working the bottom rule carries the expand hint.
	s.busy = true
	frame = renderPromptFrame(t, s, 80, 24)
	rules = subagentRuleRows(frame, 80)
	if len(rules) != 2 || frame[rules[1]] != promptPanelRuleLine(80, promptPanelToggleLabel(promptPanelLabelExpand, true)) {
		t.Errorf("working main bottom rule = %q, want expand Alt+Down rule: %q", frame[rules[1]], frame)
	}
	if !strings.Contains(frame[rules[1]], "Alt+Down") {
		t.Errorf("working main rule misses the Alt+Down hint: %q", frame[rules[1]])
	}
	s.busy = false

	// Alt+Down expands the main prompt history panel even in idle mode.
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	if !s.mainPrompt.expanded {
		t.Fatal("Alt+Down did not expand the main prompt panel")
	}
	if !s.mainPromptPanelActive() {
		t.Fatal("expanded main panel must own the editor area")
	}
	frame = renderPromptFrame(t, s, 80, 24)
	promptIdx := findFrameRow(frame, "─ prompt ")
	hideIdx := findFrameRow(frame, "─ hide ")
	if promptIdx < 0 || hideIdx < 0 {
		t.Fatalf("expanded main panel rules missing: %q", frame)
	}
	if frame[hideIdx] != promptPanelRuleLine(80, promptPanelToggleLabel(promptPanelLabelHide, false)) {
		t.Errorf("idle expanded bottom rule = %q, want bare hide rule", frame[hideIdx])
	}
	if strings.Contains(frame[hideIdx], "Alt+Down") {
		t.Errorf("idle expanded panel must not show the Alt+Down hint: %q", frame[hideIdx])
	}
	rules = subagentRuleRows(frame, 80)
	if len(rules) != 2 || rules[0] != promptIdx || rules[1] != hideIdx {
		t.Errorf("expanded main rules = %v, want [%d %d] (editor hidden): %q", rules, promptIdx, hideIdx, frame)
	}
	if s.mainPrompt.ruleRow != hideIdx+1 {
		t.Errorf("expanded main prompt rule hit row = %d, want %d", s.mainPrompt.ruleRow, hideIdx+1)
	}
	if !strings.HasPrefix(frame[22], "dir:") {
		t.Errorf("main footer line 1 moved: %q", frame[22])
	}
	between := promptPanelBetween(t, frame)
	for _, want := range []string{"--- 1 ---", "> first prompt about alpha", "--- 2 ---", "> second prompt", "  with two lines"} {
		if !strings.Contains(between, want) {
			t.Errorf("expanded main panel missing %q between rules: %q", want, between)
		}
	}
	if strings.Index(between, "--- 1 ---") > strings.Index(between, "--- 2 ---") {
		t.Errorf("prompt numbering is not chronological: %q", between)
	}

	// While busy the expanded panel carries the Alt+Down hint again.
	s.busy = true
	frame = renderPromptFrame(t, s, 80, 24)
	hideIdx = findFrameRow(frame, "─ hide ")
	if hideIdx < 0 || !strings.HasPrefix(frame[hideIdx], "─ hide  Alt+Down ") {
		t.Errorf("working expanded bottom rule = %q, want hide Alt+Down rule", frame[hideIdx])
	}
	s.busy = false

	// Typed input and editing actions are ignored while the panel is open;
	// the hidden editor draft is preserved.
	s.handleRawKey(context.Background(), 'x', 0, nil)
	s.handleRawKey(context.Background(), 'y', 0, nil)
	s.handleKeyName(context.Background(), "enter", 0, nil)
	s.handleKeyName(context.Background(), "backspace", 0, nil)
	if string(s.editBuffer) != "draft text" {
		t.Errorf("typed input changed the hidden draft: %q", string(s.editBuffer))
	}
	if len(s.promptHistory) != 2 {
		t.Errorf("typed input submitted a prompt: history = %q", s.promptHistory)
	}

	// Mouse click on the lower rule collapses the panel and restores the
	// editor with its draft.
	s.handleMouse(0, 1, s.mainPrompt.ruleRow, true, nil)
	if s.mainPrompt.expanded {
		t.Error("mouse click on lower rule did not collapse the main panel")
	}
	frame = renderPromptFrame(t, s, 80, 24)
	rules = subagentRuleRows(frame, 80)
	if len(rules) != 2 || frame[rules[1]] != strings.Repeat("─", 80) {
		t.Errorf("collapsed main panel after click = %v: %q", rules, frame)
	}
	if string(s.editBuffer) != "draft text" {
		t.Errorf("editor draft lost after collapsing the panel: %q", string(s.editBuffer))
	}
	if findFrameRow(frame, "draft text") < 0 {
		t.Errorf("editor draft not rendered after collapse: %q", frame)
	}

	// The main panel state is independent of the subagent prompt panel; the
	// subagent panel keeps its Alt+Down hint while observing.
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "task prompt"})
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	if !s.mainPrompt.expanded {
		t.Fatal("Alt+Down did not expand the main panel again")
	}
	s.selectSubagentTab("s1")
	if s.subPrompt.expanded {
		t.Error("subagent panel inherited the expanded main state")
	}
	frame = renderPromptFrame(t, s, 80, 24)
	if !strings.Contains(strings.Join(frame, "\n"), "─ expand  Alt+Down ") {
		t.Errorf("subagent collapsed rule misses the Alt+Down hint: %q", frame)
	}
	if strings.Contains(strings.Join(frame, "\n"), "first prompt about alpha") {
		t.Errorf("main prompt panel rendered on a subagent tab: %q", frame)
	}
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	if !s.subPrompt.expanded || !s.mainPrompt.expanded {
		t.Errorf("subagent toggle changed the main panel state: sub=%v main=%v", s.subPrompt.expanded, s.mainPrompt.expanded)
	}
	frame = renderPromptFrame(t, s, 80, 24)
	if !strings.Contains(strings.Join(frame, "\n"), "─ hide  Alt+Down ") {
		t.Errorf("expanded subagent rule misses the Alt+Down hint: %q", frame)
	}
	if !strings.Contains(strings.Join(frame, "\n"), "task prompt") {
		t.Errorf("expanded subagent panel missing its task prompt: %q", frame)
	}
	if strings.Contains(strings.Join(frame, "\n"), "--- 1 ---") {
		t.Errorf("single subagent prompt must not be numbered: %q", frame)
	}
	s.selectSubagentTab("")
	frame = renderPromptFrame(t, s, 80, 24)
	if !strings.Contains(strings.Join(frame, "\n"), "first prompt about alpha") {
		t.Errorf("main panel lost its session prompts after tab roundtrip: %q", frame)
	}

	// Overlays hide the main panel.
	s.searchOpen = true
	frame = renderPromptFrame(t, s, 80, 24)
	if strings.Contains(strings.Join(frame, "\n"), "first prompt about alpha") {
		t.Errorf("overlay did not hide the main prompt panel: %q", frame)
	}
	if s.mainPromptPanelActive() {
		t.Error("main panel active under an overlay")
	}
	s.searchOpen = false

	// A new session collapses the panel and clears the prompt history.
	s.handleNewSession()
	if s.mainPrompt.expanded {
		t.Error("new session did not collapse the main prompt panel")
	}
	if len(s.promptHistory) != 0 {
		t.Errorf("new session kept prompt history: %q", s.promptHistory)
	}
}

// TestMainPromptHistorySourceAndNumbering pins the content rules of
// REQ-TUI-042: session prompt history extraction (tool results and synthetic
// prompts are skipped), redaction masking, numbering only for multiple
// prompts and the empty placeholder.
func TestMainPromptHistorySourceAndNumbering(t *testing.T) {
	msgs := []llm.Message{
		{Role: "user", Content: "first typed prompt"},
		{Role: "assistant", Content: "answer"},
		{Role: "user", Content: []llm.ContentBlock{{Type: "tool_result", Content: "out"}}},
		{Role: "user", Content: "Your previous response was truncated by the provider output token limit. Continue."},
		{Role: "user", Content: "[Branch summary]\nold branch"},
		{Role: "user", Content: "Shell output:\nls"},
		{Role: "user", Content: []llm.ContentBlock{{Type: "text", Text: "prompt with image"}, {Type: "image"}}},
	}
	got := extractUserPrompts(msgs)
	if len(got) != 2 || got[0] != "first typed prompt" || got[1] != "prompt with image" {
		t.Errorf("extractUserPrompts = %q, want two real prompts", got)
	}

	s := newSubagentTestSession(t)
	s.colors = false
	s.history = []llm.Message{{Role: "user", Content: "contact me at user@example.com"}, {Role: "user", Content: "second"}}
	s.syncPromptHistory()
	if len(s.promptHistory) != 2 {
		t.Fatalf("syncPromptHistory = %q, want 2 prompts", s.promptHistory)
	}
	if strings.Contains(s.promptHistory[0], "user@example.com") {
		t.Errorf("prompt history not masked by the redaction engine: %q", s.promptHistory[0])
	}
	if s.promptHistory[1] != "second" {
		t.Errorf("restored prompt = %q, want second", s.promptHistory[1])
	}

	// Empty history renders the "(no prompts)" placeholder.
	s.promptHistory = nil
	s.mainPrompt.expanded = true
	frame := renderPromptFrame(t, s, 80, 24)
	if !strings.Contains(promptPanelBetween(t, frame), "(no prompts)") {
		t.Errorf("empty main prompt panel missing placeholder: %q", frame)
	}

	// A single prompt has no numbering line.
	s.promptHistory = nil
	s.recordPrompt("solo prompt")
	frame = renderPromptFrame(t, s, 80, 24)
	text := promptPanelBetween(t, frame)
	if !strings.Contains(text, "> solo prompt") {
		t.Errorf("single prompt missing from the panel: %q", frame)
	}
	if strings.Contains(text, "--- 1 ---") {
		t.Errorf("single prompt must not be numbered: %q", frame)
	}

	// Two prompts are numbered 1..2 in chronological order.
	s.recordPrompt("second prompt")
	frame = renderPromptFrame(t, s, 80, 24)
	text = promptPanelBetween(t, frame)
	for _, want := range []string{"--- 1 ---", "> solo prompt", "--- 2 ---", "> second prompt"} {
		if !strings.Contains(text, want) {
			t.Errorf("numbered history missing %q: %q", want, text)
		}
	}
	if strings.Index(text, "--- 1 ---") > strings.Index(text, "--- 2 ---") {
		t.Errorf("numbering not chronological: %q", text)
	}
}

// TestMainPromptPanelScrolling pins scrolling of the session prompt panel
// (REQ-TUI-042): the default view starts at the beginning of the chat, every
// scroll key moves/clamps the window, Ctrl+Home/End jump to the edges, the
// wheel scrolls the panel and re-expanding resets the scroll to the start.
func TestMainPromptPanelScrolling(t *testing.T) {
	s := newSubagentTestSession(t)
	s.colors = false
	for i := 1; i <= 40; i++ {
		s.recordPrompt("prompt number " + itoa3(i))
	}
	s.mainPrompt.expanded = true
	const cols, rows = 80, 18
	render := func() string {
		t.Helper()
		return promptPanelBetween(t, renderPromptFrame(t, s, cols, rows))
	}

	// Default view: the beginning of the chat.
	text := render()
	if !strings.Contains(text, "--- 1 ---") || !strings.Contains(text, "> prompt number 001") {
		t.Errorf("default view must start at the beginning of the chat: %q", text)
	}
	if strings.Contains(text, "prompt number 040") {
		t.Errorf("default view shows the end of the chat: %q", text)
	}
	if s.mainPrompt.scroll != 0 || s.mainPrompt.maxScroll() <= 0 {
		t.Fatalf("initial scroll=%d max=%d, want 0 with overflow", s.mainPrompt.scroll, s.mainPrompt.maxScroll())
	}
	visible := strings.Count(text, "\n") + 1
	if visible <= 0 || visible > rows-3 {
		t.Errorf("visible prompt lines = %d, want <= %d", visible, rows-3)
	}

	// Down/Up scroll one line and clamp at both edges.
	s.handleKeyName(context.Background(), "down", 0, nil)
	if s.mainPrompt.scroll != 1 {
		t.Errorf("Down scroll = %d, want 1", s.mainPrompt.scroll)
	}
	s.handleKeyName(context.Background(), "up", 0, nil)
	if s.mainPrompt.scroll != 0 {
		t.Errorf("Up scroll = %d, want 0", s.mainPrompt.scroll)
	}
	s.handleKeyName(context.Background(), "up", 0, nil)
	if s.mainPrompt.scroll != 0 {
		t.Errorf("Up at top scroll = %d, want clamped 0", s.mainPrompt.scroll)
	}
	text = render()
	if !strings.Contains(text, "--- 1 ---") {
		t.Errorf("Up at top lost the first prompt: %q", text)
	}

	// Ctrl+Down/Ctrl+Up scroll one line as well.
	s.handleKeyName(context.Background(), "ctrl+down", 0, nil)
	if s.mainPrompt.scroll != 1 {
		t.Errorf("Ctrl+Down scroll = %d, want 1", s.mainPrompt.scroll)
	}
	s.handleKeyName(context.Background(), "ctrl+up", 0, nil)
	if s.mainPrompt.scroll != 0 {
		t.Errorf("Ctrl+Up scroll = %d, want 0", s.mainPrompt.scroll)
	}

	// PageDown scrolls a full page, PageUp returns; Shift+PageDown a half page.
	page := s.mainPrompt.viewport
	if page < 1 {
		t.Fatalf("viewport = %d, want >= 1", page)
	}
	s.handleKeyName(context.Background(), "pagedown", 0, nil)
	if s.mainPrompt.scroll != page {
		t.Errorf("PageDown scroll = %d, want %d", s.mainPrompt.scroll, page)
	}
	s.handleKeyName(context.Background(), "pageup", 0, nil)
	if s.mainPrompt.scroll != 0 {
		t.Errorf("PageUp scroll = %d, want 0", s.mainPrompt.scroll)
	}
	s.handleKeyName(context.Background(), "shift+pagedown", 0, nil)
	if s.mainPrompt.scroll != page/2 {
		t.Errorf("Shift+PageDown scroll = %d, want %d", s.mainPrompt.scroll, page/2)
	}
	s.handleKeyName(context.Background(), "ctrl+home", 0, nil)

	// Ctrl+End reaches the end; the view shows the last prompt and its number.
	s.handleKeyName(context.Background(), "ctrl+end", 0, nil)
	if s.mainPrompt.scroll != s.mainPrompt.maxScroll() {
		t.Errorf("Ctrl+End scroll = %d, want max %d", s.mainPrompt.scroll, s.mainPrompt.maxScroll())
	}
	text = render()
	if !strings.Contains(text, "--- 40 ---") || !strings.Contains(text, "> prompt number 040") {
		t.Errorf("end view missing the last prompt: %q", text)
	}
	if strings.Contains(text, "prompt number 001") {
		t.Errorf("end view still shows the start: %q", text)
	}
	// Down/PageDown at the end stay clamped.
	s.handleKeyName(context.Background(), "down", 0, nil)
	s.handleKeyName(context.Background(), "pagedown", 0, nil)
	if s.mainPrompt.scroll != s.mainPrompt.maxScroll() {
		t.Errorf("scroll past the end not clamped: %d > %d", s.mainPrompt.scroll, s.mainPrompt.maxScroll())
	}
	// Up moves back from the end.
	s.handleKeyName(context.Background(), "up", 0, nil)
	if s.mainPrompt.scroll != s.mainPrompt.maxScroll()-1 {
		t.Errorf("Up at end scroll = %d, want %d", s.mainPrompt.scroll, s.mainPrompt.maxScroll()-1)
	}

	// Ctrl+Home jumps back to the beginning.
	s.handleKeyName(context.Background(), "ctrl+home", 0, nil)
	if s.mainPrompt.scroll != 0 {
		t.Errorf("Ctrl+Home scroll = %d, want 0", s.mainPrompt.scroll)
	}
	text = render()
	if !strings.Contains(text, "--- 1 ---") {
		t.Errorf("Ctrl+Home view missing the first prompt: %q", text)
	}

	// Mouse wheel scrolls the panel (up = earlier, down = later); it does
	// not move the transcript scroll.
	s.setScrollOffset(0)
	step := s.scrollStep()
	s.handleMouse(65, 1, 1, true, nil) // wheel down
	if s.mainPrompt.scroll != step {
		t.Errorf("wheel down scroll = %d, want %d", s.mainPrompt.scroll, step)
	}
	if s.scroll != 0 {
		t.Errorf("wheel over the panel moved the transcript scroll: %d", s.scroll)
	}
	s.handleMouse(64, 1, 1, true, nil) // wheel up
	if s.mainPrompt.scroll != 0 {
		t.Errorf("wheel up scroll = %d, want 0", s.mainPrompt.scroll)
	}

	// Collapsing and expanding again starts at the beginning of the chat.
	s.handleKeyName(context.Background(), "ctrl+end", 0, nil)
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	if s.mainPrompt.scroll != 0 {
		t.Errorf("re-expanding kept scroll=%d, want 0", s.mainPrompt.scroll)
	}
	text = render()
	if !strings.Contains(text, "--- 1 ---") {
		t.Errorf("re-expanded panel does not start at the beginning: %q", text)
	}

	// Every visible line fits the terminal and the rules stay outside the
	// content window.
	frame := renderPromptFrame(t, s, cols, rows)
	for _, ln := range frame {
		if markdown.VisibleWidth(ln) > cols {
			t.Errorf("prompt panel line wider than cols: %q", ln)
		}
	}
	if findFrameRow(frame, "─ prompt ") >= findFrameRow(frame, "─ hide ") {
		t.Errorf("prompt panel rules out of order: %q", frame)
	}

	// Typing/editing is still ignored while scrolling; app actions (toggle)
	// keep working and the draft survives.
	s.editBuffer = []rune("keep")
	s.handleRawKey(context.Background(), 'z', 0, nil)
	s.handleKeyName(context.Background(), "backspace", 0, nil)
	if string(s.editBuffer) != "keep" {
		t.Errorf("scroll interaction changed the hidden draft: %q", string(s.editBuffer))
	}
	s.handleKeyName(context.Background(), "ctrl+end", 0, nil)
	s.handleKeyName(context.Background(), "alt+down", 0, nil) // collapse
	if s.mainPrompt.expanded {
		t.Fatal("Alt+Down did not collapse the panel after scrolling")
	}
	if string(s.editBuffer) != "keep" {
		t.Errorf("editor draft lost after scroll/collapse: %q", string(s.editBuffer))
	}
}

// TestSubagentPromptPanelScrolling pins REQ-TUI-035 scrolling: the single
// task prompt is not numbered, the default view starts at its beginning and
// the scroll keys/wheel reach the rest of the text.
func TestSubagentPromptPanelScrolling(t *testing.T) {
	s := newSubagentTestSession(t)
	s.colors = false
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		if i > 1 {
			b.WriteString("\n")
		}
		b.WriteString("task line " + itoa3(i))
	}
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: b.String()})
	s.selectSubagentTab("s1")
	s.togglePromptPanel()
	const cols, rows = 80, 14
	render := func() string {
		t.Helper()
		return promptPanelBetween(t, renderPromptFrame(t, s, cols, rows))
	}

	// Default view starts at the prompt beginning; no numbering line.
	text := render()
	if !strings.Contains(text, "task line 001") {
		t.Errorf("subagent panel default view must start at the prompt beginning: %q", text)
	}
	if strings.Contains(text, "task line 030") {
		t.Errorf("subagent panel default view shows the end: %q", text)
	}
	if strings.Contains(text, "--- 1 ---") {
		t.Errorf("single subagent prompt must not be numbered: %q", text)
	}
	if s.subPrompt.maxScroll() <= 0 {
		t.Fatalf("subagent prompt must overflow at %dx%d (maxScroll=%d)", cols, rows, s.subPrompt.maxScroll())
	}

	// Down scrolls one line; PageDown a page; the transcript scroll is not
	// moved.
	s.setScrollOffset(0)
	s.handleKeyName(context.Background(), "down", 0, nil)
	if s.subPrompt.scroll != 1 {
		t.Errorf("subagent Down scroll = %d, want 1", s.subPrompt.scroll)
	}
	if s.scroll != 0 {
		t.Errorf("subagent panel key moved the transcript scroll: %d", s.scroll)
	}
	page := s.subPrompt.viewport
	s.handleKeyName(context.Background(), "pagedown", 0, nil)
	if s.subPrompt.scroll != 1+page {
		t.Errorf("subagent PageDown scroll = %d, want %d", s.subPrompt.scroll, 1+page)
	}
	text = render()
	if strings.Contains(text, "task line 001") {
		t.Errorf("scrolled subagent panel still shows the start: %q", text)
	}
	s.handleKeyName(context.Background(), "ctrl+end", 0, nil)
	if s.subPrompt.scroll != s.subPrompt.maxScroll() {
		t.Errorf("subagent Ctrl+End scroll = %d, want max %d", s.subPrompt.scroll, s.subPrompt.maxScroll())
	}
	text = render()
	if !strings.Contains(text, "task line 030") {
		t.Errorf("subagent panel end view missing the last line: %q", text)
	}
	// Wheel scrolls the panel and clamps at the top.
	s.handleMouse(64, 1, 1, true, nil)
	if s.subPrompt.scroll != s.subPrompt.maxScroll()-s.scrollStep() {
		t.Errorf("subagent wheel up scroll = %d, want %d", s.subPrompt.scroll, s.subPrompt.maxScroll()-s.scrollStep())
	}
	s.handleKeyName(context.Background(), "ctrl+home", 0, nil)
	if s.subPrompt.scroll != 0 {
		t.Errorf("subagent Ctrl+Home scroll = %d, want 0", s.subPrompt.scroll)
	}
	text = render()
	if !strings.Contains(text, "task line 001") {
		t.Errorf("subagent Ctrl+Home view missing the first line: %q", text)
	}
	// Collapse and expand resets the scroll to the beginning.
	s.handleKeyName(context.Background(), "ctrl+end", 0, nil)
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	if s.subPrompt.scroll != 0 {
		t.Errorf("subagent re-expand kept scroll=%d, want 0", s.subPrompt.scroll)
	}
	// Collapsed panel: PageUp/PageDown still scroll the subagent transcript
	// (not the hidden prompt panel).
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	if s.subPrompt.expanded {
		t.Fatal("subagent Alt+Down did not collapse the prompt panel")
	}
	s.transcript = nil
	for i := 1; i <= 60; i++ {
		s.transcript = append(s.transcript, "history line "+itoa3(i))
	}
	renderPromptFrame(t, s, cols, rows)
	s.setScrollOffset(0)
	panelScroll := s.subPrompt.scroll
	s.handleKeyName(context.Background(), "pageup", 0, nil)
	if s.scroll == 0 {
		t.Errorf("collapsed subagent panel: PageUp must scroll the transcript")
	}
	if s.subPrompt.scroll != panelScroll {
		t.Errorf("collapsed subagent panel scroll changed: %d -> %d", panelScroll, s.subPrompt.scroll)
	}
}
