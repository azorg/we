// File: "render_hint_test.go"

package tui

import (
	"context"
	"strings"
	"testing"
)

func TestRenderHintRequestPrompt(t *testing.T) {
	s := newTranscriptTestSession(t)
	got := RenderHintFrom(s.requestContext(context.Background()))
	for _, want := range []string{"Terminal rendering:", "Mermaid diagrams", "```mermaid"} {
		if !strings.Contains(got, want) {
			t.Errorf("rendering hint missing %q: %q", want, got)
		}
	}
	for _, notWant := range []string{"Markdown", "LaTeX"} {
		if strings.Contains(got, notWant) {
			t.Errorf("rendering hint adds redundant %q: %q", notWant, got)
		}
	}

	s.cfg.Markdown.Mermaid = "off"
	if got := RenderHintFrom(s.requestContext(context.Background())); got != "" {
		t.Errorf("rendering hint with Mermaid disabled: %q", got)
	}

	s.cfg.Markdown.Mermaid = "final"
	if got := RenderHintFrom(s.requestContext(context.Background())); !strings.Contains(got, "Mermaid diagrams") {
		t.Errorf("final-mode rendering hint lacks Mermaid: %q", got)
	}
	if got := RenderHintFrom(context.Background()); got != "" {
		t.Errorf("rendering hint outside a TUI request: %q", got)
	}
}

func TestRenderHintTerminalWidth(t *testing.T) {
	s := newTranscriptTestSession(t)

	s.viewCols = 118
	got := RenderHintFrom(s.requestContext(context.Background()))
	for _, want := range []string{"Terminal width: 118 columns", "(LR)"} {
		if !strings.Contains(got, want) {
			t.Errorf("wide-terminal hint missing %q: %q", want, got)
		}
	}
	if strings.Contains(got, "(TD)") {
		t.Errorf("wide-terminal hint suggests vertical layout: %q", got)
	}

	s.viewCols = diagramLRMinCols
	got = RenderHintFrom(s.requestContext(context.Background()))
	if !strings.Contains(got, "(LR)") {
		t.Errorf("boundary-width hint lacks horizontal layout: %q", got)
	}

	s.viewCols = 84
	got = RenderHintFrom(s.requestContext(context.Background()))
	for _, want := range []string{"Terminal width: 84 columns", "(TD)", "short labels"} {
		if !strings.Contains(got, want) {
			t.Errorf("narrow-terminal hint missing %q: %q", want, got)
		}
	}
	if strings.Contains(got, "(LR)") {
		t.Errorf("narrow-terminal hint suggests horizontal layout: %q", got)
	}

	s.viewCols = 0
	got = RenderHintFrom(s.requestContext(context.Background()))
	if strings.Contains(got, "Terminal width") {
		t.Errorf("hint mentions width without known size: %q", got)
	}
}

// EOF: "render_hint_test.go"
