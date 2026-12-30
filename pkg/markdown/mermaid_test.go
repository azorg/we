// File: "mermaid_test.go"

package markdown

import (
	"strings"
	"testing"
)

// mermaidFence builds a fenced mermaid block.
func mermaidFence(src string) string {
	return "before\n\n```mermaid\n" + src + "\n```\n\nafter"
}

// TestRenderMermaidModes checks off/final/streaming semantics and the default.
func TestRenderMermaidModes(t *testing.T) {
	src := mermaidFence("graph TD\nA-->B")
	// Default (empty) is streaming: closed block renders as Unicode art.
	got := strings.Join(Render(src, DefaultStyle(false)), "\n")
	if !strings.Contains(got, "┌───┐") || !strings.Contains(got, "│ A │") {
		t.Fatalf("default mermaid render missing art:\n%s", got)
	}
	if strings.Contains(got, "[mermaid text fallback]") || strings.Contains(got, "graph TD") || strings.Contains(got, "A-->B") {
		t.Errorf("rendered fence kept raw source or fallback:\n%s", got)
	}
	if !strings.Contains(got, "  ┌───┐") {
		t.Errorf("art not indented like code blocks:\n%s", got)
	}

	// off keeps the labelled fallback with source.
	off := DefaultStyle(false)
	off.Mermaid = "off"
	got = strings.Join(Render(src, off), "\n")
	if !strings.Contains(got, "[mermaid text fallback]") || !strings.Contains(got, "A-->B") || strings.Contains(got, "┌───┐") {
		t.Errorf("off mode = %q", got)
	}

	// final renders closed blocks in completed text.
	final := DefaultStyle(false)
	final.Mermaid = "final"
	got = strings.Join(Render(src, final), "\n")
	if !strings.Contains(got, "│ A │") || strings.Contains(got, "[mermaid text fallback]") {
		t.Errorf("final closed = %q", got)
	}

	// final keeps the fallback while the text is still streaming.
	finalStreaming := final
	finalStreaming.MermaidStreaming = true
	got = strings.Join(Render(src, finalStreaming), "\n")
	if !strings.Contains(got, "[mermaid text fallback]") || strings.Contains(got, "│ A │") {
		t.Errorf("final streaming = %q", got)
	}

	// An unclosed fence at EOF (partial streamed block) renders only in
	// streaming mode.
	partial := "```mermaid\ngraph TD\nA-->B"
	streaming := DefaultStyle(false)
	streaming.Mermaid = "streaming"
	got = strings.Join(Render(partial, streaming), "\n")
	if !strings.Contains(got, "│ A │") || strings.Contains(got, "[mermaid text fallback]") {
		t.Errorf("streaming partial = %q", got)
	}
	got = strings.Join(Render(partial, final), "\n")
	if !strings.Contains(got, "[mermaid text fallback]") || strings.Contains(got, "│ A │") {
		t.Errorf("final partial = %q", got)
	}
}

// TestRenderMermaidFallbackAndWidth checks fallback on unsupported input,
// render failure and over-wide art.
func TestRenderMermaidFallbackAndWidth(t *testing.T) {
	unsupported := mermaidFence("gantt\n  title X")
	got := strings.Join(Render(unsupported, DefaultStyle(false)), "\n")
	if !strings.Contains(got, "[mermaid text fallback]") || !strings.Contains(got, "title X") {
		t.Errorf("unsupported fallback = %q", got)
	}
	empty := mermaidFence("   ")
	got = strings.Join(Render(empty, DefaultStyle(false)), "\n")
	if !strings.Contains(got, "[mermaid text fallback]") {
		t.Errorf("empty block fallback = %q", got)
	}
	// The A->B diagram art is 6 columns wide.
	wide := mermaidFence("graph TD\nA-->B")
	narrow := DefaultStyle(false)
	narrow.Width = 5
	got = strings.Join(Render(wide, narrow), "\n")
	if !strings.Contains(got, "[mermaid text fallback]") || strings.Contains(got, "┌───┐") {
		t.Errorf("narrow width did not fall back: %q", got)
	}
	fits := DefaultStyle(false)
	fits.Width = 6
	got = strings.Join(Render(wide, fits), "\n")
	if !strings.Contains(got, "┌───┐") || strings.Contains(got, "[mermaid text fallback]") {
		t.Errorf("fitting width fell back: %q", got)
	}

	// A horizontal diagram that does not fit reorients to vertical (TD)
	// instead of falling back; the LR arrow disappears and the art fits.
	lr := mermaidFence("graph LR\nA[First long node label] --> B[Second long node label]")
	reorient := DefaultStyle(false)
	reorient.Width = 30
	got = strings.Join(Render(lr, reorient), "\n")
	if strings.Contains(got, "[mermaid text fallback]") || strings.Contains(got, "graph LR") {
		t.Errorf("over-wide horizontal diagram fell back: %q", got)
	}
	for _, want := range []string{"First long node label", "Second long node label", "▼"} {
		if !strings.Contains(got, want) {
			t.Errorf("reoriented diagram missing %q: %q", want, got)
		}
	}
	if strings.Contains(got, "▶") {
		t.Errorf("reoriented diagram kept LR arrows: %q", got)
	}
	for _, line := range strings.Split(got, "\n") {
		if VisibleWidth(line) > 30 {
			t.Errorf("reoriented row wider than 30: %q", line)
		}
	}

	// When even the vertical layout does not fit, the source fallback remains.
	tooNarrow := DefaultStyle(false)
	tooNarrow.Width = 10
	got = strings.Join(Render(lr, tooNarrow), "\n")
	if !strings.Contains(got, "[mermaid text fallback]") || !strings.Contains(got, "graph LR") {
		t.Errorf("too-narrow diagram did not fall back: %q", got)
	}

	// Already-vertical diagrams never reorient and keep the old fallback.
	td := mermaidFence("graph TD\nA[First long node label] --> B[Second long node label]")
	tdNarrow := DefaultStyle(false)
	tdNarrow.Width = 10
	got = strings.Join(Render(td, tdNarrow), "\n")
	if !strings.Contains(got, "[mermaid text fallback]") || strings.Contains(got, "▼") {
		t.Errorf("vertical over-wide diagram changed layout: %q", got)
	}
}

// TestRenderMermaidWarnings checks pi semantics for finished diagrams with
// warnings and streaming tolerance.
func TestRenderMermaidWarnings(t *testing.T) {
	src := mermaidFence("graph TD\nA-->B\njunk ???")
	got := strings.Join(Render(src, DefaultStyle(false)), "\n")
	if !strings.Contains(got, "[mermaid text fallback]") || !strings.Contains(got, "Mermaid diagram not rendered:") {
		t.Fatalf("finished warnings did not fall back with warning:\n%s", got)
	}
	if strings.Contains(got, "┌───┐") {
		t.Errorf("art rendered despite warnings:\n%s", got)
	}
	streaming := DefaultStyle(false)
	streaming.Mermaid = "streaming"
	streaming.MermaidStreaming = true
	got = strings.Join(Render(src, streaming), "\n")
	if !strings.Contains(got, "┌───┐") || strings.Contains(got, "Mermaid diagram not rendered:") {
		t.Errorf("streaming warnings should render partial art:\n%s", got)
	}
}

// TestRenderMermaidColorsAndLinks checks colored/plain output and OSC 8.
func TestRenderMermaidColorsAndLinks(t *testing.T) {
	src := mermaidFence("graph LR\nA[Alpha]:::hot --> B\nclassDef hot fill:#f96,stroke:#333\nclick A \"https://example.com\"")
	plain := strings.Join(Render(src, DefaultStyle(false)), "\n")
	if strings.Contains(plain, "\x1b[") || strings.Contains(plain, "\x1b]") {
		t.Errorf("plain mermaid emitted escapes: %q", plain)
	}
	colored := DefaultStyle(true)
	got := strings.Join(Render(src, colored), "\n")
	if !strings.Contains(got, "\x1b[") {
		t.Errorf("colored mermaid emitted no ANSI: %q", got)
	}
	if strings.Contains(got, "\x1b]8;;") {
		t.Errorf("hyperlinks disabled but OSC 8 emitted: %q", got)
	}
	colored.Hyperlinks = true
	got = strings.Join(Render(src, colored), "\n")
	if !strings.Contains(got, "\x1b]8;;https://example.com") {
		t.Errorf("hyperlinks enabled but OSC 8 missing: %q", got)
	}
}

// TestRenderMermaidFenceInfo checks that info words after mermaid are accepted.
func TestRenderMermaidFenceInfo(t *testing.T) {
	got := strings.Join(Render("```mermaid title=x\ngraph TD\nA-->B\n```", DefaultStyle(false)), "\n")
	if !strings.Contains(got, "│ A │") {
		t.Errorf("mermaid fence with info did not render: %q", got)
	}
}

// EOF: "mermaid_test.go"
