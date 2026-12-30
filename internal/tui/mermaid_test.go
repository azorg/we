// File: "mermaid_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/pkg/markdown"
)

// TestTranscriptMermaidAssistantRendering checks assistant mermaid blocks
// render as Unicode art in plain mode without leaking raw source.
func TestTranscriptMermaidAssistantRendering(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.beginAssistantGroup()
	s.sayMarkdown("Diagram:\n\n```mermaid\ngraph LR\nA[Start] --> B[Finish]\n```\n\ndone")
	lines, _, _, _ := s.buildTranscriptData(80, false)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"Start", "Finish", "┌", "─▶"} {
		if !strings.Contains(joined, want) {
			t.Errorf("assistant mermaid transcript missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "graph LR") || strings.Contains(joined, "```") {
		t.Errorf("raw mermaid leaked into transcript:\n%s", joined)
	}
	if strings.Contains(joined, "\x1b[") {
		t.Errorf("plain transcript emitted ANSI escapes:\n%q", joined)
	}
	for _, line := range lines {
		if markdown.VisibleWidth(line) > 80 {
			t.Errorf("row wider than 80: %q", line)
		}
	}
}

// TestTranscriptMermaidModes checks off/final/streaming in the transcript.
func TestTranscriptMermaidModes(t *testing.T) {
	block := "```mermaid\ngraph TD\nA-->B\n```"

	s := newTranscriptTestSession(t)
	s.cfg.Markdown.Mermaid = "off"
	joined := strings.Join(s.renderMarkdownLines(block, "assistant"), "\n")
	if !strings.Contains(joined, "[mermaid text fallback]") || !strings.Contains(joined, "A-->B") {
		t.Errorf("off mode transcript = %q", joined)
	}
	if strings.Contains(joined, "┌───┐") {
		t.Errorf("off mode rendered art: %q", joined)
	}

	final := newTranscriptTestSession(t)
	final.cfg.Markdown.Mermaid = "final"
	final.viewCols = 80
	joined = strings.Join(final.renderMarkdownLines(block, "assistant"), "\n")
	if !strings.Contains(joined, "│ A │") {
		t.Errorf("final closed block did not render: %q", joined)
	}

	// While streaming (MermaidStreaming), final keeps the fallback.
	partial := "```mermaid\ngraph TD\nA-->B"
	finalLive := newTranscriptTestSession(t)
	finalLive.cfg.Markdown.Mermaid = "final"
	finalLive.viewCols = 80
	finalLive.streamText = partial
	lines, _, _, _ := finalLive.buildTranscriptData(80, false)
	joined = strings.Join(lines, "\n")
	if !strings.Contains(joined, "[mermaid text fallback]") {
		t.Errorf("final live stream did not fall back:\n%s", joined)
	}
	if strings.Contains(joined, "┌───┐") {
		t.Errorf("final live stream rendered partial art:\n%s", joined)
	}

	// Streaming mode renders the unclosed partial block while streaming.
	streaming := newTranscriptTestSession(t)
	streaming.cfg.Markdown.Mermaid = "streaming"
	streaming.viewCols = 80
	streaming.beginAssistantGroup()
	streaming.streamText = partial
	lines, _, _, _ = streaming.buildTranscriptData(80, false)
	joined = strings.Join(lines, "\n")
	if !strings.Contains(joined, "┌───┐") || strings.Contains(joined, "[mermaid text fallback]") {
		t.Errorf("streaming live partial = %q", joined)
	}
	for _, line := range lines {
		if markdown.VisibleWidth(line) > 80 {
			t.Errorf("live streaming row wider than 80: %q", line)
		}
	}
}

// TestTranscriptMermaidUserText checks user prompts with a mermaid fence
// render the diagram (and keep ordinary prompts unchanged).
func TestTranscriptMermaidUserText(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.viewCols = 80
	s.beginUserGroup("hello\n```mermaid\ngraph LR\nA[Start] --> B[End]\n```")
	lines, _, _, _ := s.buildTranscriptData(80, false)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "Start") || !strings.Contains(joined, "▶") {
		t.Errorf("user mermaid prompt did not render:\n%s", joined)
	}
	if strings.Contains(joined, "graph LR") || strings.Contains(joined, "```") {
		t.Errorf("user mermaid source leaked:\n%s", joined)
	}
	plain := newTranscriptTestSession(t)
	plain.beginUserGroup("plain **prompt**")
	lines, _, _, _ = plain.buildTranscriptData(80, false)
	joined = strings.Join(lines, "\n")
	if len(plain.transcript) < 2 || plain.transcript[len(plain.transcript)-2] != "You:" || plain.transcript[len(plain.transcript)-1] != "plain **prompt**" {
		t.Errorf("ordinary user prompt changed:\n%s", joined)
	}
	off := newTranscriptTestSession(t)
	off.viewCols = 80
	off.cfg.Markdown.Mermaid = "off"
	off.beginUserGroup("```mermaid\ngraph LR\nA --> B\n```")
	lines, _, _, _ = off.buildTranscriptData(80, false)
	joined = strings.Join(lines, "\n")
	if !strings.Contains(joined, "[mermaid text fallback]") || !strings.Contains(joined, "A --> B") {
		t.Errorf("user mermaid off did not fall back:\n%s", joined)
	}
}

// TestTranscriptMermaidThinkingAndWidth checks thinking stays raw and an
// over-wide diagram falls back without overflowing.
func TestTranscriptMermaidThinkingAndWidth(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.viewCols = 80
	thinking := "```mermaid\ngraph TD\nA-->B\n```"
	rows := s.thinkingViewRows(thinking, true, "full", false)
	joined := ""
	for _, r := range rows {
		joined += r.text + "\n"
	}
	if !strings.Contains(joined, "graph TD") || strings.Contains(joined, "┌───┐") {
		t.Errorf("thinking mermaid must stay raw: %q", joined)
	}

	wide := newTranscriptTestSession(t)
	wide.viewCols = 80
	wide.beginAssistantGroup()
	wide.sayMarkdown("```mermaid\ngraph LR\nA[First long node label] --> B[Second long node label] --> C[Third long node label]\n```")
	lines, _, _, _ := wide.buildTranscriptData(80, false)
	joined = strings.Join(lines, "\n")
	if strings.Contains(joined, "[mermaid text fallback]") || strings.Contains(joined, "graph LR") {
		t.Errorf("over-wide horizontal diagram fell back instead of reorienting:\n%s", joined)
	}
	for _, want := range []string{"First long node label", "Second long node label", "Third long node label", "▼"} {
		if !strings.Contains(joined, want) {
			t.Errorf("reoriented diagram missing %q:\n%s", want, joined)
		}
	}
	// Vertical stacking must keep the LR arrow out of the art.
	if strings.Contains(joined, "▶") {
		t.Errorf("reoriented diagram kept LR arrows:\n%s", joined)
	}
	for _, line := range lines {
		if markdown.VisibleWidth(line) > 80 {
			t.Errorf("row wider than 80 after reorientation: %q", line)
		}
	}

	// A diagram that does not fit even vertically still falls back to source.
	tooNarrow := newTranscriptTestSession(t)
	tooNarrow.viewCols = 24
	tooNarrow.beginAssistantGroup()
	tooNarrow.sayMarkdown("```mermaid\ngraph LR\nA[First long node label] --> B[Second long node label]\n```")
	lines, _, _, _ = tooNarrow.buildTranscriptData(24, false)
	joined = strings.Join(lines, "\n")
	if !strings.Contains(joined, "[mermaid text") || !strings.Contains(joined, "fallback]") {
		t.Errorf("too-narrow diagram did not fall back to source:\n%s", joined)
	}
	if strings.Contains(joined, "▼") {
		t.Errorf("too-narrow diagram rendered vertical art:\n%s", joined)
	}
}

// TestTranscriptNestedFenceKeepsMermaidSource checks a mermaid block inside a
// longer code fence stays an indented code block instead of leaking as plain
// source or rendering as a diagram (BUG 0126).
func TestTranscriptNestedFenceKeepsMermaidSource(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.beginAssistantGroup()
	s.sayMarkdown("````\n```mermaid\ngraph LR\nA-->B\n```\n````")
	lines, _, _, _ := s.buildTranscriptData(80, false)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"  ```mermaid", "  graph LR", "  A-->B"} {
		if !strings.Contains(joined, want) {
			t.Errorf("nested fence source missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "┌") || strings.Contains(joined, "▶") {
		t.Errorf("nested mermaid rendered as diagram:\n%s", joined)
	}
}

// EOF: "mermaid_test.go"
