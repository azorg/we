// File: "prompt_panel.go"

package tui

import (
	"fmt"
	"strings"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/markdown"
)

// Labels of the unified prompt panel rules (REQ-TUI-035, REQ-TUI-042). The
// expand/hide labels carry the Alt+Down hotkey hint like the Alt+W:close hint
// of the observation footer.
const (
	promptPanelLabelExpand = "expand  Alt+Down"
	promptPanelLabelHide   = "hide  Alt+Down"
	promptPanelLabelPrompt = "prompt"
)

// Synthetic user messages that are not prompts typed by the user and must not
// appear in the session prompt history restored from the session file
// (REQ-TUI-042).
const (
	truncatedContinuePrefix = "Your previous response was truncated by the provider output token limit."
	branchSummaryPrefix     = "[Branch summary]"
	shellOutputPrefix       = "Shell output:\n"
)

// promptPanel is the expansion state of one prompt panel slot: the main tab
// (REQ-TUI-042) or the observed subagent tab (REQ-TUI-035).
type promptPanel struct {
	// expanded reports whether the panel is expanded.
	expanded bool

	// ruleRow is the 1-based terminal row of the lower toggle rule; 0 when
	// the rule is not rendered.
	ruleRow int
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

// mainPromptPanelContentLines renders the session prompt history for the
// expanded prompt panel on the main tab (REQ-TUI-042). Prompts are listed in
// chronological order; every prompt starts with a "> " marker and its
// continuation lines are indented by two spaces. On overflow the freshest
// lines are kept and the first line is "… +N more lines".
func (s *session) mainPromptPanelContentLines(cols, maxLines int) []string {
	if cols < 1 {
		cols = 1
	}
	width := cols - 2
	if width < 1 {
		width = 1
	}
	var lines []string
	for _, prompt := range s.promptHistory {
		wrapped := promptPanelWrapLines(prompt, width)
		if len(wrapped) == 0 {
			continue
		}
		for i, wl := range wrapped {
			if i == 0 {
				lines = append(lines, markdown.Truncate("> "+wl, cols))
			} else {
				lines = append(lines, markdown.Truncate("  "+wl, cols))
			}
		}
	}
	if len(lines) == 0 {
		lines = []string{"(no prompts)"}
	}
	if maxLines > 0 && len(lines) > maxLines {
		if maxLines == 1 {
			return []string{fmt.Sprintf("… +%d more lines", len(lines))}
		}
		drop := len(lines) - (maxLines - 1)
		out := append([]string{fmt.Sprintf("… +%d more lines", drop)}, lines[drop:]...)
		return out
	}
	return lines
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
// prompt history (REQ-TUI-042); the text is masked by the redaction engine.
func (s *session) recordPrompt(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	if s.redaction != nil {
		line = s.redaction.Mask(line)
	}
	s.promptHistory = append(s.promptHistory, line)
}

// syncPromptHistory rebuilds the session prompt history from the current
// session messages (restored sessions, /resume, /import, /fork; REQ-TUI-042).
func (s *session) syncPromptHistory() {
	s.promptHistory = nil
	for _, prompt := range extractUserPrompts(s.history) {
		if s.redaction != nil {
			prompt = s.redaction.Mask(prompt)
		}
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
// subagent observation tab (REQ-TUI-035).
func (s *session) togglePromptPanel() {
	if s.observing != "" {
		s.subPrompt.expanded = !s.subPrompt.expanded
		return
	}
	if s.regularMode {
		return
	}
	s.mainPrompt.expanded = !s.mainPrompt.expanded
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
	if s.wizard || s.energyWizard || s.trustPrompt || s.trustMenu != nil ||
		s.cfgMenu != nil || s.modelMenu != nil || s.picker != "" ||
		s.pendingApproval != nil || s.pendingRedaction != nil || s.searchOpen {
		return true
	}
	return s.ui != nil && s.ui.hasDialog()
}

// activePromptRuleRow returns the 1-based row of the active tab's prompt
// panel lower toggle rule, or 0 when it is not rendered.
func (s *session) activePromptRuleRow() int {
	if s.observing != "" {
		return s.subPrompt.ruleRow
	}
	return s.mainPrompt.ruleRow
}
