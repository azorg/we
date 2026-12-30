// File: "run_display.go"

package cmd

import (
	"context"
	"io"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/pkg/markdown"
)

// cliDisplayMargin reserves columns for terminal padding around rendered
// Markdown, matching the TUI transcript width calculation.
const cliDisplayMargin = 2

// validAssistantDisplay reports whether an assistant_markdown renderer result
// is safe to display. It mirrors the TUI display validation.
func validAssistantDisplay(text string) bool {
	return text != "" && len(text) <= 1<<20 && strings.TrimSpace(text) != "" && utf8.ValidString(text) &&
		strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) < 0
}

// renderAssistantMarkdown applies the registered message:assistant_markdown
// renderer to the final CLI answer for display only. The original answer is
// never modified; errors, invalid results and unchanged output fall back to
// the source text.
func (h *extHost) renderAssistantMarkdown(ctx context.Context, text string) string {
	if h == nil || text == "" {
		return text
	}
	h.renderersMu.Lock()
	var invoke func(context.Context, any) (any, error)
	for _, spec := range h.renderers {
		if spec.Kind == "message" && spec.Name == "assistant_markdown" && spec.Invoke != nil {
			invoke = spec.Invoke
			break
		}
	}
	h.renderersMu.Unlock()
	if invoke == nil {
		return text
	}
	timeout := h.timeout
	if timeout <= 0 {
		timeout = DefaultExtensionTimeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	raw, err := invoke(callCtx, map[string]any{"role": "assistant", "text": text})
	if err != nil || callCtx.Err() != nil {
		return text
	}
	out, ok := raw.(string)
	if !ok || out == text || !validAssistantDisplay(out) {
		return text
	}
	return out
}

// cliMarkdownDisplay reports whether w is a terminal that can display the
// rendered Markdown and Mermaid Unicode art.
func cliMarkdownDisplay(w io.Writer) (*os.File, bool) {
	f, ok := w.(*os.File)
	if !ok || !cliui.IsTerminal(f) {
		return nil, false
	}
	return f, true
}

// cliMarkdownColors selects ANSI styling for terminal output, honoring
// NO_COLOR and TERM=dumb like the TUI and redact renderer.
func cliMarkdownColors() bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb")
}

// cliPresentationWait bounds how long the one-shot CLI keeps the extension
// timer and task host alive after response_presented, so work started by that
// event (for example local voice playback) can finish before the process exits.
const cliPresentationWait = 5 * time.Minute

// extensionWorkActive reports whether the host still has a running session
// task for the active scope.
func (h *extHost) extensionWorkActive() bool {
	return h != nil && h.timers != nil && h.timers.RunningTasks()
}

// waitForExtensionPresentation keeps the CLI alive while an extension task
// started by response_presented (for example local voice playback) is still
// running. It returns when no task remains, when ctx is canceled, or after max
// elapses. Pending timers alone never extend the wait.
func waitForExtensionPresentation(ctx context.Context, host *extHost, max time.Duration) {
	if host == nil || host.timers == nil || max <= 0 || !host.extensionWorkActive() {
		return
	}
	deadline := time.NewTimer(max)
	defer deadline.Stop()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for host.extensionWorkActive() {
		select {
		case <-ctx.Done():
			return
		case <-deadline.C:
			return
		case <-tick.C:
		}
	}
}

// renderCLIAnswer renders the final CLI answer as Markdown for a terminal,
// including Mermaid diagrams per mermaidMode. Non-terminal output and empty
// text are returned unchanged.
func renderCLIAnswer(w io.Writer, text, mermaidMode string) string {
	f, ok := cliMarkdownDisplay(w)
	if !ok || strings.TrimSpace(text) == "" {
		return text
	}
	cols, _ := cliui.TermSize(f)
	width := cols - cliDisplayMargin
	if width < 20 {
		width = 20
	}
	return renderCLIMarkdown(text, width, cliMarkdownColors(), mermaidMode)
}

// renderCLIMarkdown renders Markdown with the given terminal width, color flag
// and mermaid.mermaid mode. Empty or unrenderable text is returned unchanged.
func renderCLIMarkdown(text string, width int, colors bool, mermaidMode string) string {
	if strings.TrimSpace(text) == "" {
		return text
	}
	style := markdown.DefaultStyle(colors)
	style.Width = width
	style.Mermaid = mermaidMode
	style.MermaidStreaming = false
	lines := markdown.Render(text, style)
	if len(lines) == 0 {
		return text
	}
	return strings.Join(lines, "\n")
}

// EOF: "run_display.go"
