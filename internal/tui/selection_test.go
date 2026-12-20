// File: "selection_test.go"

package tui

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/pkg/markdown"
)

func TestPromptMarkersNavigationHalfPageAndSelection(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	th, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.FullscreenCopyOnSelect = true
	var clip bytes.Buffer
	s := &session{
		out: f, cfg: cfg, colors: true, rawMode: true, mode: "chat", modelRef: "m",
		themeName: "dark", theme: th, redaction: redact.NewDefault(),
		opts: Options{WorkDir: t.TempDir()},
		transcript: []string{
			"You:", "first question", "Assistant:", "first answer",
			"You:", "second question", "Assistant:", "second answer",
			"You:", "third question", "Assistant:", "third answer",
		},
	}
	s.renderRawAt(f, nil, 80, 12)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	if !strings.Contains(text, markdown.OSC133A) || !strings.Contains(text, markdown.OSC133C) {
		t.Errorf("OSC 133 markers missing: %q", text)
	}
	if len(s.renderedPromptLines) != 3 {
		t.Fatalf("prompt lines = %v", s.renderedPromptLines)
	}
	// Scroll up and jump between prompt boundaries.
	s.scroll = len(s.renderedAll)
	s.renderRawAt(f, nil, 80, 12)
	s.promptJump(1)
	if s.scroll >= len(s.renderedAll) {
		t.Errorf("next prompt did not move view: scroll=%d", s.scroll)
	}
	before := s.scroll
	s.scrollHalfUp()
	if s.scroll <= before {
		t.Errorf("half page up did not increase scroll: %d -> %d", before, s.scroll)
	}
	before = s.scroll
	s.scrollHalfDown()
	if s.scroll >= before {
		t.Errorf("half page down did not decrease scroll: %d -> %d", before, s.scroll)
	}
	// Selection copy-on-select via screen coordinates.
	s.selection = textSelection{}
	s.renderedAll = []string{"  hello world", "  second line"}
	s.renderedStart = 0
	s.renderedVisible = 2
	s.startSelection(3, 1)  // column 3 is 'h'
	s.extendSelection(7, 1) // through 'o'
	got := s.selectedText()
	if got != "hello" {
		t.Errorf("selected text = %q, want hello", got)
	}
	s.out = &clip
	if text := s.finishSelection(); text != "hello" {
		t.Errorf("finish selection = %q", text)
	}
	if !strings.Contains(clip.String(), "\x1b]52;c;") {
		t.Errorf("copy-on-select did not emit OSC 52: %q", clip.String())
	}
	// Selection highlight is applied without dropping content.
	hl := s.highlightSelectionLine("hello world", 0)
	if !strings.Contains(hl, "\x1b[7m") || !strings.Contains(string(visibleLineRunes(hl)), "hello") {
		t.Errorf("highlight = %q", hl)
	}
	// OSC 8 URL lookup.
	link := "\x1b]8;;https://example.com\x1b\\docs\x1b]8;;\x1b\\"
	if got := linkAt(link, 2); got != "https://example.com" {
		t.Errorf("linkAt = %q", got)
	}
	if got := linkAt(link, 10); got != "" {
		t.Errorf("linkAt outside = %q", got)
	}
}

// EOF: "selection_test.go"
