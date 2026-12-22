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

// TestMainPromptPanelToggleMouseAndLayout pins REQ-TUI-042: the session
// prompt history panel on the main tab, its expand/hide rules with the
// Alt+Down hint, mouse and Alt+Down toggling, the preserved editor draft and
// the independent state of the subagent prompt panel.
func TestMainPromptPanelToggleMouseAndLayout(t *testing.T) {
	s := newSubagentTestSession(t)
	s.colors = false
	s.editBuffer = []rune("draft text")
	s.cursor = len(s.editBuffer)
	s.recordPrompt("first prompt about alpha")
	s.recordPrompt("second prompt\nwith two lines")

	frame := renderPromptFrame(t, s, 80, 24)
	rules := subagentRuleRows(frame, 80)
	if len(rules) != 2 || rules[0] != 19 || rules[1] != 21 {
		t.Fatalf("collapsed main rules = %v, want editor rules [19 21]: %q", rules, frame)
	}
	if frame[rules[0]] != strings.Repeat("─", 80) {
		t.Errorf("main top editor rule changed: %q", frame[rules[0]])
	}
	if frame[rules[1]] != promptPanelRuleLine(80, promptPanelLabelExpand) {
		t.Errorf("collapsed main bottom rule = %q, want expand rule with Alt+Down hint", frame[rules[1]])
	}
	if !strings.Contains(frame[rules[1]], "Alt+Down") {
		t.Errorf("collapsed main rule misses the Alt+Down hint: %q", frame[rules[1]])
	}
	if s.mainPrompt.ruleRow != rules[1]+1 {
		t.Errorf("main prompt rule hit row = %d, want %d", s.mainPrompt.ruleRow, rules[1]+1)
	}
	if s.mainPromptPanelActive() {
		t.Error("collapsed main panel must not own the editor")
	}
	if joined := strings.Join(frame, "\n"); strings.Contains(joined, "first prompt about alpha") {
		t.Errorf("collapsed main panel leaked prompt text: %q", frame)
	}

	// Alt+Down expands the main prompt history panel (REQ-TUI-042).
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
	if !strings.HasPrefix(frame[hideIdx], "─ hide  Alt+Down ") {
		t.Errorf("expanded main bottom rule = %q, want hide rule with Alt+Down hint", frame[hideIdx])
	}
	if strings.Contains(frame[promptIdx], "Alt+Down") {
		t.Errorf("expanded prompt rule must not carry the hint: %q", frame[promptIdx])
	}
	rules = subagentRuleRows(frame, 80)
	if len(rules) != 2 || rules[0] != promptIdx || rules[1] != hideIdx {
		t.Errorf("expanded main rules = %v, want [%d %d] (editor hidden): %q", rules, promptIdx, hideIdx, frame)
	}
	if hideIdx >= 22 {
		t.Errorf("expanded main panel shifted the footer: hide row = %d: %q", hideIdx, frame)
	}
	if !strings.HasPrefix(frame[22], "dir:") {
		t.Errorf("main footer line 1 moved: %q", frame[22])
	}
	between := strings.Join(frame[promptIdx+1:hideIdx], "\n")
	for _, want := range []string{"> first prompt about alpha", "> second prompt", "  with two lines"} {
		if !strings.Contains(between, want) {
			t.Errorf("expanded main panel missing %q between rules: %q", want, between)
		}
	}
	if s.mainPrompt.ruleRow != hideIdx+1 {
		t.Errorf("expanded main prompt rule hit row = %d, want %d", s.mainPrompt.ruleRow, hideIdx+1)
	}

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
	if len(rules) != 2 || frame[rules[1]] != promptPanelRuleLine(80, promptPanelLabelExpand) {
		t.Errorf("collapsed main panel after click = %v: %q", rules, frame)
	}
	if string(s.editBuffer) != "draft text" {
		t.Errorf("editor draft lost after collapsing the panel: %q", string(s.editBuffer))
	}
	if findFrameRow(frame, "draft text") < 0 {
		t.Errorf("editor draft not rendered after collapse: %q", frame)
	}

	// The main panel state is independent of the subagent prompt panel.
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
	s.selectSubagentTab("")
	frame = renderPromptFrame(t, s, 80, 24)
	if !strings.Contains(strings.Join(frame, "\n"), "first prompt about alpha") {
		t.Errorf("main panel lost its session prompts after tab roundtrip: %q", frame)
	}

	// Overlays hide the main panel and drop the bottom rule label.
	s.searchOpen = true
	frame = renderPromptFrame(t, s, 80, 24)
	if strings.Contains(strings.Join(frame, "\n"), "first prompt about alpha") {
		t.Errorf("overlay did not hide the main prompt panel: %q", frame)
	}
	if strings.Contains(strings.Join(frame, "\n"), "─ expand  Alt+Down ") {
		t.Errorf("overlay kept the prompt panel toggle label: %q", frame)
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

// TestMainPromptHistorySourceAndOverflow pins the content rules of
// REQ-TUI-042: session prompt history extraction (tool results and synthetic
// prompts are skipped), redaction masking, the empty placeholder and the
// tail overflow indicator.
func TestMainPromptHistorySourceAndOverflow(t *testing.T) {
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
	if !strings.Contains(strings.Join(frame, "\n"), "(no prompts)") {
		t.Errorf("empty main prompt panel missing placeholder: %q", frame)
	}

	// Overflow keeps the freshest lines and marks the dropped ones.
	s.promptHistory = nil
	for i := 1; i <= 40; i++ {
		s.recordPrompt("prompt number " + itoa3(i))
	}
	frame = renderPromptFrame(t, s, 80, 18)
	promptIdx := findFrameRow(frame, "─ prompt ")
	hideIdx := findFrameRow(frame, "─ hide ")
	if promptIdx < 0 || hideIdx < 0 {
		t.Fatalf("overflow frame missing panel rules: %q", frame)
	}
	between := frame[promptIdx+1 : hideIdx]
	if len(between) == 0 || !strings.HasPrefix(between[0], "… +") || !strings.Contains(between[0], "more lines") {
		t.Errorf("overflow first line = %q, want … +N more lines", between)
	}
	joined := strings.Join(between, "\n")
	if !strings.Contains(joined, "prompt number 040") {
		t.Errorf("overflow tail missing the freshest prompt: %q", between)
	}
	if strings.Contains(joined, "prompt number 001") {
		t.Errorf("overflow prefix kept the oldest prompt instead of the tail: %q", between)
	}
	for _, ln := range between {
		if markdown.VisibleWidth(ln) > 80 {
			t.Errorf("prompt panel line wider than cols: %q", ln)
		}
	}
}
