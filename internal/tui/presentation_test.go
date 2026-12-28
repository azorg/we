// File: "presentation_test.go"

package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/redact"
)

func TestResponsePresented(t *testing.T) {
	for _, regular := range []bool{false, true} {
		f, err := os.CreateTemp(t.TempDir(), "frame-*")
		if err != nil {
			t.Fatal(err)
		}
		theme, _ := LookupTheme("dark")
		s := &session{cfg: config.Default(), rawMode: true, regularMode: regular, theme: theme, redaction: redact.NewDefault(), out: f, opts: Options{WorkDir: t.TempDir()}}
		count := 0
		s.opts.ExtensionEvent = func(name string, p map[string]any) {
			if name != "response_presented" {
				return
			}
			count++
			data, err := os.ReadFile(f.Name())
			if err != nil || !strings.Contains(string(data), "visible") || p["text"] != "visible" {
				t.Errorf("signal before frame: %v", err)
			}
		}
		res := core.Result{Text: "visible", Outcome: core.Outcome{Reason: core.FinishCompleted}}
		s.applyExecResult(t.Context(), res)
		if count != 0 {
			t.Fatal("premature signal")
		}
		s.renderRawAt(f, nil, 80, 24)
		s.renderRawAt(f, nil, 75, 22)
		if count != 1 {
			t.Fatalf("regular=%v: got %d signals", regular, count)
		}
		ctx, cancel := context.WithCancel(t.Context())
		s.applyExecResult(ctx, res)
		cancel()
		s.renderRawAt(f, nil, 80, 24)
		if count != 1 {
			t.Fatal("presentation after cancellation")
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		s.applyExecResult(t.Context(), res)
		s.renderRawAt(f, nil, 80, 24)
		if count != 1 {
			t.Fatal("signal on failed frame")
		}
	}
}

func TestAssistantMarkdown(t *testing.T) {
	for _, tc := range []struct {
		output, want string
		err          error
	}{
		{"**shown**", "shown", nil}, {"", "original", nil}, {"unwanted", "original", errors.New("render failed")}, {"\x1b[2J", "original", nil},
	} {
		h := NewUIHost()
		calls := 0
		if err := h.RegisterMessageRenderer("assistant_markdown", "", func(context.Context, any) (string, error) { calls++; return tc.output, tc.err }); err != nil {
			t.Fatal(err)
		}
		s := &session{ui: h, cfg: config.Default(), out: io.Discard}
		s.sayMarkdown("original")
		el := s.elements[len(s.elements)-1]
		if el.Markdown != "original" {
			t.Fatal("source changed")
		}
		for _, width := range []int{20, 80} {
			rows := s.elementViewRowsAt(el, false, width)
			if len(rows) == 0 || !strings.Contains(rows[0].text, tc.want) {
				t.Fatalf("unexpected rows %v", rows)
			}
		}
		s.chatGroup = "intermediate"
		s.sayMarkdown("tool message")
		if calls != 1 {
			t.Fatalf("transform called %d times", calls)
		}
	}
}

func TestAssistantMarkdownDiagram(t *testing.T) {
	const begin = "<!-- voice-v1:say -->\n"
	const end = "<!-- voice-v1:end -->\n"
	const diagram = "```mermaid\nsequenceDiagram\n    Client->>Bot: Request\n    Bot-->>Client: Reply\n```\n"
	raw := begin + "Diagram D-1.\n" + end + diagram + "\n**D-1. Round trip**"
	h := NewUIHost()
	if err := h.RegisterMessageRenderer("assistant_markdown", "", func(_ context.Context, input any) (string, error) {
		source := input.(map[string]any)["text"].(string)
		return strings.ReplaceAll(strings.ReplaceAll(source, begin, ""), end, ""), nil
	}); err != nil {
		t.Fatal(err)
	}
	s := &session{ui: h, cfg: config.Default(), out: io.Discard}
	s.sayMarkdown(raw)
	el := s.elements[len(s.elements)-1]
	if el.Markdown != raw || !strings.Contains(el.DisplayMarkdown, diagram) {
		t.Fatal("lost original or diagram")
	}
	for _, width := range []int{78, 66, 78} {
		var text strings.Builder
		for _, row := range s.elementViewRowsAt(el, false, width) {
			text.WriteString(row.text)
		}
		rendered := text.String()
		if strings.Contains(rendered, "voice-v1:") || !strings.Contains(rendered, "Client") || !strings.Contains(rendered, "Bot") || !strings.Contains(rendered, "Round trip") {
			t.Fatalf("invalid rendered diagram at %d: %q", width, rendered)
		}
	}
}

// EOF: "presentation_test.go"
