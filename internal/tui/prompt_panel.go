// File: "prompt_panel.go"

package tui

import (
	"fmt"
	"strings"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/markdown"
)

// Labels of the unified prompt panel rules (REQ-TUI-035, REQ-TUI-042). The
// expand/hide labels carry the hotkey hint of the currently assigned
// keybinding for app.subagent.prompt (formatted like "Alt+Down"), like the
// Alt+W:close hint of the observation footer; on the collapsed main tab the
// hint is shown only while the agent is working (in normal input mode the
// panel is a hidden easter egg).
const (
	promptPanelLabelExpand = "expand"
	promptPanelLabelHide   = "hide"
	promptPanelLabelPrompt = "prompt"

	// promptPanelToggleAction is the keybinding action toggling the prompt
	// panel of the active tab.
	promptPanelToggleAction = "app.subagent.prompt"
)

// promptPanelToggleLabel returns the expand/hide label with the hotkey hint
// appended when a hint is available (empty hint returns the bare label).
func promptPanelToggleLabel(label, hint string) string {
	hint = strings.TrimSpace(hint)
	if hint == "" {
		return label
	}
	return label + " " + hint
}

// promptPanelToggleHintText returns the display hint for the keybinding
// currently assigned to app.subagent.prompt, e.g. "Alt+Down"; multiple
// assigned combinations are joined by "/" and a disabled action returns ""
// (no hint, REQ-TUI-035, REQ-TUI-042).
func (s *session) promptPanelToggleHintText() string {
	keys := defaultKeybindings[promptPanelToggleAction]
	if s.bindings != nil {
		if bound, ok := s.bindings.Bindings[promptPanelToggleAction]; ok {
			keys = bound
		}
	}
	var labels []string
	for _, key := range keys {
		if label := formatKeyHint(key); label != "" {
			labels = append(labels, label)
		}
	}
	return strings.Join(labels, "/")
}

// formatKeyHint formats a normalized key combination ("alt+down",
// "ctrl+shift+p") for display in hotkey hints ("Alt+Down", "Ctrl+Shift+P").
func formatKeyHint(combo string) string {
	combo = strings.TrimSpace(combo)
	if combo == "" {
		return ""
	}
	parts := strings.Split(combo, "+")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(strings.ToLower(part))
		if part == "" {
			continue
		}
		out = append(out, keyHintToken(part))
	}
	return strings.Join(out, "+")
}

// keyHintToken formats one key or modifier token of a key combination.
func keyHintToken(token string) string {
	switch token {
	case "ctrl", "control":
		return "Ctrl"
	case "alt", "meta", "option":
		return "Alt"
	case "shift":
		return "Shift"
	case "super", "cmd", "command":
		return "Super"
	case "up":
		return "Up"
	case "down":
		return "Down"
	case "left":
		return "Left"
	case "right":
		return "Right"
	case "pageup":
		return "PageUp"
	case "pagedown":
		return "PageDown"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "enter", "return":
		return "Enter"
	case "escape", "esc":
		return "Esc"
	case "tab":
		return "Tab"
	case "space":
		return "Space"
	case "backspace":
		return "Backspace"
	case "delete", "del":
		return "Delete"
	case "insert", "ins":
		return "Insert"
	}
	if len(token) >= 2 && token[0] == 'f' && token[1] >= '1' && token[1] <= '9' {
		return "F" + strings.ToUpper(token[1:])
	}
	if runes := []rune(token); len(runes) == 1 {
		return strings.ToUpper(token)
	}
	return token
}

// Synthetic user messages that are not prompts typed by the user and must not
// appear in the session prompt history restored from the session file
// (REQ-TUI-042).
const (
	truncatedContinuePrefix = "Your previous response was truncated by the provider output token limit."
	branchSummaryPrefix     = "[Branch summary]"
	shellOutputPrefix       = "Shell output:\n"
)

// promptPanel is the state of one prompt panel slot: the main tab
// (REQ-TUI-042) or the observed subagent tab (REQ-TUI-035).
type promptPanel struct {
	// expanded reports whether the panel is expanded.
	expanded bool

	// ruleRow is the 1-based terminal row of the lower toggle rule; 0 when
	// the rule is not rendered.
	ruleRow int

	// scroll is the first visible content line (0 = the start of the chat,
	// the default after expanding).
	scroll int

	// viewport is the number of content lines visible in the panel.
	viewport int

	// total is the total number of content lines in the panel.
	total int
}

// maxScroll returns the largest valid scroll offset.
func (p *promptPanel) maxScroll() int {
	max := p.total - p.viewport
	if max < 0 {
		max = 0
	}
	return max
}

// scrollBy scrolls the panel content by delta lines, clamped to the content.
func (p *promptPanel) scrollBy(delta int) {
	p.scroll += delta
	if p.scroll < 0 {
		p.scroll = 0
	}
	if max := p.maxScroll(); p.scroll > max {
		p.scroll = max
	}
}

// window records the content size and viewport and returns the visible line
// range [start, end) clamped to the content and the scroll bounds.
func (p *promptPanel) window(total, viewport int) (int, int) {
	if viewport < 1 {
		viewport = 1
	}
	p.total = total
	p.viewport = viewport
	p.scrollBy(0)
	start := p.scroll
	end := start + viewport
	if end > total {
		end = total
	}
	if start > total {
		start = total
	}
	return start, end
}

// promptPanelRuleLine builds a full-width horizontal rule with an optional
// left label (REQ-TUI-035, REQ-TUI-042).
func promptPanelRuleLine(cols int, label string) string {
	if cols < 1 {
		return ""
	}
	if label == "" {
		return strings.Repeat("─", cols)
	}
	prefix := "─ " + label + " "
	if markdown.VisibleWidth(prefix) >= cols {
		return markdown.Truncate(prefix, cols)
	}
	return prefix + strings.Repeat("─", cols-markdown.VisibleWidth(prefix))
}

// promptPanelWrapLines wraps one prompt text into visual lines bounded by
// width, preserving line breaks and sanitizing control sequences.
func promptPanelWrapLines(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	var lines []string
	for _, part := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		part = sanitize(part)
		if part == "" {
			lines = append(lines, "")
			continue
		}
		wrapped := markdown.Wrap(part, width)
		if len(wrapped) == 0 {
			lines = append(lines, "")
			continue
		}
		for _, wl := range wrapped {
			lines = append(lines, markdown.Truncate(wl, width))
		}
	}
	return lines
}

// promptPanelHistoryLines renders the prompts of the prompt panel (REQ-TUI-035,
// REQ-TUI-042). Prompts are listed in chronological order; every prompt starts
// with a "> " marker and its continuation lines are indented by two spaces.
// When there is more than one prompt, each prompt is preceded by a
// "--- N ---" numbering line; a single prompt has no number.
func promptPanelHistoryLines(prompts []string, cols int) []string {
	if cols < 1 {
		cols = 1
	}
	width := cols - 2
	if width < 1 {
		width = 1
	}
	numbered := len(prompts) > 1
	var lines []string
	for i, prompt := range prompts {
		if numbered {
			lines = append(lines, markdown.Truncate(fmt.Sprintf("--- %d ---", i+1), cols))
		}
		wrapped := promptPanelWrapLines(prompt, width)
		for j, wl := range wrapped {
			if j == 0 {
				lines = append(lines, markdown.Truncate("> "+wl, cols))
			} else {
				lines = append(lines, markdown.Truncate("  "+wl, cols))
			}
		}
	}
	return lines
}

// mainPromptPanelContentLines renders the session prompt history for the
// expanded prompt panel on the main tab (REQ-TUI-042). The full history is
// returned (scrolling happens in the panel window); the default view starts
// at the beginning of the chat.
func (s *session) mainPromptPanelContentLines(cols int) []string {
	if len(s.promptHistory) == 0 {
		return []string{"(no prompts)"}
	}
	return promptPanelHistoryLines(s.promptHistory, cols)
}

// extractUserPrompts returns the user prompts of a session history in
// chronological order (REQ-TUI-042): string prompts and text content blocks
// only; tool_result batches and synthetic prompts are skipped.
func extractUserPrompts(msgs []llm.Message) []string {
	var prompts []string
	for _, msg := range msgs {
		if msg.Role != "user" {
			continue
		}
		text, ok := userPromptText(msg.Content)
		if !ok {
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" || strings.HasPrefix(text, truncatedContinuePrefix) ||
			strings.HasPrefix(text, branchSummaryPrefix) ||
			strings.HasPrefix(text, shellOutputPrefix) {
			continue
		}
		prompts = append(prompts, text)
	}
	return prompts
}

// userPromptText extracts the prompt text from one user message content; it
// reports false for tool_result batches and other non-prompt content.
func userPromptText(content any) (string, bool) {
	switch v := content.(type) {
	case string:
		return v, true
	case []llm.ContentBlock:
		for _, b := range v {
			if b.Type == "tool_result" {
				return "", false
			}
		}
		for _, b := range v {
			if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
				return b.Text, true
			}
		}
		return "", false
	default:
		return "", false
	}
}

// recordPrompt appends one user prompt sent to the model to the session
// prompt history (REQ-TUI-042). The history keeps the prompt as the user
// entered it: the prompt panel is a local view of the user's own input and
// shows it decoded (D-172), while masking applies to what leaves the process.
func (s *session) recordPrompt(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	s.promptHistory = append(s.promptHistory, line)
}

// syncPromptHistory rebuilds the session prompt history from the current
// session messages (restored sessions, /resume, /import, /fork; REQ-TUI-042).
// Session messages store masked text (REQ-SEC-045); known substitutions are
// restored for local display (D-172) and unknown placeholders stay as stored.
func (s *session) syncPromptHistory() {
	s.promptHistory = nil
	for _, prompt := range extractUserPrompts(s.history) {
		prompt = s.unmaskForDisplay(prompt)
		prompt = strings.TrimSpace(prompt)
		if prompt == "" {
			continue
		}
		s.promptHistory = append(s.promptHistory, prompt)
	}
}

// resetMainPromptPanel collapses the main prompt panel and drops its hit row
// (session switch: /new, /resume, /import, /fork, /tree; REQ-TUI-042).
func (s *session) resetMainPromptPanel() {
	s.mainPrompt = promptPanel{}
}

// togglePromptPanel toggles the prompt panel of the active tab: the session
// prompt history on the main tab (REQ-TUI-042) or the task prompt on a
// subagent observation tab (REQ-TUI-035). Expanding resets the panel scroll
// to the start of the chat.
func (s *session) togglePromptPanel() {
	if s.observing != "" {
		if !s.subPrompt.expanded {
			s.subPrompt.scroll = 0
		}
		s.subPrompt.expanded = !s.subPrompt.expanded
		return
	}
	if s.regularMode {
		return
	}
	if !s.mainPrompt.expanded {
		s.mainPrompt.scroll = 0
	}
	s.mainPrompt.expanded = !s.mainPrompt.expanded
}

// activePromptPanel returns the prompt panel that currently owns the editor
// area, or nil when no panel is expanded on the active tab.
func (s *session) activePromptPanel() *promptPanel {
	if s.observing != "" {
		if s.subPrompt.expanded {
			return &s.subPrompt
		}
		return nil
	}
	if s.mainPrompt.expanded && !s.regularMode && !s.editorModalOpen() {
		return &s.mainPrompt
	}
	return nil
}

// scrollPromptPanelAction applies a scroll key action to the expanded prompt
// panel (REQ-TUI-035, REQ-TUI-042). It reports false when the action is not a
// panel scroll action or no panel is expanded.
func (s *session) scrollPromptPanelAction(action string) bool {
	p := s.activePromptPanel()
	if p == nil {
		return false
	}
	page := p.viewport
	if page < 1 {
		page = 1
	}
	switch action {
	case "tui.editor.cursorUp", "tui.select.up", "tui.altScreen.lineUp":
		p.scrollBy(-1)
	case "tui.editor.cursorDown", "tui.select.down", "tui.altScreen.lineDown":
		p.scrollBy(1)
	case "tui.altScreen.pageUp":
		p.scrollBy(-page)
	case "tui.altScreen.pageDown":
		p.scrollBy(page)
	case "tui.altScreen.halfPageUp":
		p.scrollBy(-(page / 2))
	case "tui.altScreen.halfPageDown":
		p.scrollBy(page / 2)
	case "app.scroll.top":
		p.scroll = 0
	case "app.scroll.bottom":
		p.scroll = p.maxScroll()
	default:
		return false
	}
	return true
}

// mainPromptPanelActive reports whether the expanded main prompt panel owns
// the editor area: the editor is hidden and typed input is not buffered
// (REQ-TUI-042).
func (s *session) mainPromptPanelActive() bool {
	if s.observing != "" || !s.mainPrompt.expanded || s.regularMode {
		return false
	}
	return !s.editorModalOpen()
}

// editorModalOpen reports whether a transient modal prompt or overlay owns
// the editor area; the prompt panels are hidden while it is open.
func (s *session) editorModalOpen() bool {
	if s.wizard || s.energyWizard || s.trustPrompt || s.initPrompt != nil || s.trustMenu != nil ||
		s.cfgMenu != nil || s.modelMenu != nil || s.picker != "" ||
		s.pendingApproval != nil || s.pendingRedaction != nil || s.searchOpen {
		return true
	}
	return s.ui != nil && s.ui.hasDialog()
}

// promptPanelScrollbarLines draws the panel scrollbar in the last column of
// the visible content rows (REQ-TUI-035, REQ-TUI-042): the track is "│"
// (muted), the thumb is "┃" (accent) using the pi-parity geometry of the
// transcript scrollbar (REQ-TUI-041). It returns fresh lines (the input slice
// is not modified); when the content fits the view the lines are returned
// unchanged.
func (s *session) promptPanelScrollbarLines(lines []string, start, view, total, cols int) []string {
	if total <= view || view <= 0 || cols < 2 {
		return lines
	}
	out := make([]string, 0, len(lines))
	for i, ln := range lines {
		if i >= view {
			out = append(out, ln)
			continue
		}
		text := ln
		if markdown.VisibleWidth(text) > cols-1 {
			text = markdown.Truncate(text, cols-1)
		}
		if s.colors && text != "" {
			text = Paint(text, s.theme.Text, true)
		}
		if gap := cols - 1 - markdown.VisibleWidth(text); gap > 0 {
			text += strings.Repeat(" ", gap)
		}
		glyph := s.scrollbarGlyph(i, view, total, start)
		color := s.theme.Muted
		if glyph == "┃" {
			color = s.theme.Accent
		}
		out = append(out, text+Paint(glyph, color, s.colors))
	}
	return out
}

// activePromptRuleRow returns the 1-based row of the active tab's prompt
// panel lower toggle rule, or 0 when it is not rendered.
func (s *session) activePromptRuleRow() int {
	if s.observing != "" {
		return s.subPrompt.ruleRow
	}
	return s.mainPrompt.ruleRow
}

// EOF: "prompt_panel.go"
