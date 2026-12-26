// File: "regular_boundary_test.go"

package tui

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
)

func TestRegularTranscriptSemanticStyles(t *testing.T) {
	s := &session{theme: Theme{
		Accent: "36", Error: "31", Warning: "33", Success: "32", Muted: "90", Header: "35",
		ToolOutput: "34", ToolErrorBg: "41", ToolPendingBg: "43", ToolSuccessBg: "42",
	}}
	for _, tc := range []struct {
		line, role, code string
	}{
		{" [tool] read (error)", roleToolHeader, "31;41"},
		{" [tool] read (running)", roleToolHeader, "36;43"},
		{" [tool] read (ok)", roleToolHeader, "36;42"},
		{" missing file", roleToolErrorBody, "31"},
		{" result", roleToolBody, "34"},
		{" thought", roleThinking, "90"},
		{" heading", roleHeader, "35"},
		{" error: failure", rolePlain, "31"},
		{" warning", roleWarning, "33"},
		{" steering", roleSteering, "33"},
		{" success", roleSuccess, "32"},
		{" hint", roleMuted, "90"},
	} {
		got, bg := s.styleTranscriptLine(tc.line, viewRow{role: tc.role}, "", 40)
		if want := "\x1b[" + tc.code + "m" + tc.line + "\x1b[0m"; got != want || bg != "" {
			t.Errorf("style for %q = %q, bg %q; want %q, no bg", tc.line, got, bg, want)
		}
	}
}

func TestRegularRenderClippedEditorAndExtensionFooter(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "regular-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s := &session{busy: true, colors: true, theme: Theme{Text: "37", Footer: "36"}}
	s.cfg.ShowHardwareCursor = true
	s.cfg.Output.Level = "normal"
	s.renderRegularRawAt(f, []rune("old\nmiddle\nlast"), 15, 10, 4, uiSnapshot{
		footer: "extension-footer", status: "status", workingIndicator: "*", workingMessage: "running",
	}, nil)
	first, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if want := "\x1b[?2026h\r\x1b[37mmiddle\x1b[0m\r\n\x1b[37mlast\x1b[0m\r\n\x1b[36mextension-\x1b[0m\r\n\x1b[36m status\x1b[0m\r\x1b[2A\x1b[4C\x1b[?25h\x1b[?2026l"; string(first) != want {
		t.Errorf("first redraw = %q, want %q", first, want)
	}
	if !s.regularStarted || s.regularBottomRows != 4 || s.regularEditorIndex != 1 || s.editorTop != 1 || s.editorCol != 5 || s.scrollbarShown {
		t.Errorf("regular cursor/bottom = %d/%d, top %d, size %d, scrollbar = %t", s.regularEditorIndex, s.editorCol, s.editorTop, s.regularBottomRows, s.scrollbarShown)
	}
	s.renderRegularRawAt(f, nil, 0, 10, 4, uiSnapshot{
		footer: "custom", status: "status", workingIndicator: "*", workingMessage: "running",
	}, nil)
	all, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if want := "\x1b[?2026h\x1b[1A\r\x1b[J\r\n\x1b[36mcustom\x1b[0m\r\n\x1b[36m status\x1b[0m\r\n\x1b[36m * running\x1b[0m\r\x1b[3A\x1b[?25h\x1b[?2026l"; string(all[len(first):]) != want {
		t.Errorf("second redraw = %q, want %q", all[len(first):], want)
	}
}

func TestRegularHistoryWaitsForRunningToolBeforeAppending(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.say("before tool")
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, Tool: "read", Input: `{"path":"a.txt"}`})
	if got := s.regularNewHistory(80); !slices.Equal(got, []string{" before tool", "", " Intermediate:"}) {
		t.Fatalf("history with running tool = %q", got)
	}
	if got := s.regularNewHistory(80); len(got) != 0 {
		t.Fatalf("running tool or printed history was appended again: %q", got)
	}
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, Tool: "read", Output: "contents"})
	s.say("after tool")
	got := s.regularNewHistory(80)
	if text := strings.Join(got, "\n"); !strings.Contains(text, "contents") || !strings.HasSuffix(text, " after tool") || strings.Contains(text, "before tool") {
		t.Fatalf("finalized history = %q", got)
	}
	// Rewinding the index during a redraw must not replay already printed entries.
	s.regularElementIdx = len(s.elements) + 1
	if got := s.regularNewHistory(80); len(got) != 0 || s.regularElementIdx != len(s.elements) {
		t.Errorf("redraw replayed history or left a stale index: %q, index %d/%d", got, s.regularElementIdx, len(s.elements))
	}
}

// EOF: "regular_boundary_test.go"
