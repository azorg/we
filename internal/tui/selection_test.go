// File: "selection_test.go"

package tui

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/pkg/redact"
)

func TestPromptMarkersNavigationHalfPageAndSelection(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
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
	// Selection copy-on-select via screen coordinates. The clipboard stays
	// headless (no display, no clipboard utility), so copy emits OSC 52.
	clipboardEnvIsolate(t)
	t.Setenv("PATH", t.TempDir())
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

func TestSoftwareCursorAndScrollbarDrag(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	th, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = false
	var many []string
	for i := 0; i < 30; i++ {
		many = append(many, "line")
	}
	s := &session{
		out: f, cfg: cfg, colors: true, rawMode: true, mode: "chat", modelRef: "m",
		themeName: "dark", theme: th, redaction: redact.NewDefault(),
		opts: Options{WorkDir: t.TempDir()}, transcript: many,
	}
	s.scrollbarMode = "always"
	s.renderRawAt(f, []rune("abc"), 80, 24)
	if !s.scrollbarShown {
		t.Fatalf("expected overflow scrollbar for long transcript")
	}
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	if !strings.Contains(text, "\x1b[7m") || !strings.Contains(text, "\x1b[?25l") {
		t.Errorf("software cursor/hidden hardware cursor missing: %q", text)
	}
	s.renderedAll = make([]string, 100)
	s.renderedVisible = 20
	s.jumpScrollbar(1)
	if s.scroll == 0 {
		t.Errorf("scrollbar drag to top did not scroll")
	}
	s.jumpScrollbar(20)
	if s.scroll != 0 {
		t.Errorf("scrollbar drag to bottom scroll=%d, want 0", s.scroll)
	}
	// Regular mode suppresses full-width rules and alternate-screen scrollbar.
	s.regularMode = true
	s.transcript = []string{"regular transcript"}
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.renderRawAt(f, []rune("x"), 80, 24)
	data, _ = os.ReadFile(f.Name())
	if strings.Contains(string(data), strings.Repeat("─", 80)) || s.scrollbarShown {
		t.Errorf("regular mode still draws fullscreen rules/scrollbar: %q", string(data))
	}
}
