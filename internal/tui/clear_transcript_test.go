// File: "clear_transcript_test.go"

package tui

import (
	"context"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	sessionpkg "github.com/azorg/we/internal/session"
)

func TestClearTranscriptKeepsConversation(t *testing.T) {
	s := goldenBaseSession()
	s.rawMode = true
	s.sess = &sessionpkg.Session{Header: sessionpkg.Header{ID: "kept-session"}}
	stored := s.sess
	s.history = []llm.Message{{Role: "user", Content: "remember this"}}
	before := append([]llm.Message(nil), s.history...)
	s.lastResp = "remember this answer"
	s.sayService("old output to hide")
	s.setScrollOffset(5)
	s.searchQuery = "old output"
	s.searchMatches = []int{0}
	s.editBuffer = []rune("/cl")
	s.cursor = len(s.editBuffer)
	if got := atValues(s.computeCompletions()); !slices.Contains(got, "/clr") {
		t.Fatalf("completion = %v", got)
	}
	for _, command := range []string{"/help clr", "/clr --help"} {
		if got := s.handleCommand(command); !strings.Contains(got, "/clr") || len(s.transcript) == 0 {
			t.Fatalf("help cleared transcript or is unavailable: %q", got)
		}
	}
	for _, command := range []string{"/clr unexpected", "/clr"} {
		s.busy = command == "/clr"
		if got := s.handleCommand(command); got == "" || len(s.transcript) == 0 {
			t.Fatalf("%s cleared transcript without permission: %q", command, got)
		}
	}
	s.busy = false
	s.submit(context.Background(), "/clr")
	if len(s.transcript) != 0 || len(s.elements) != 0 || s.scroll != 0 || s.followPaused || s.searchQuery != "" || len(s.searchMatches) != 0 {
		t.Fatalf("clear did not reset transcript view: %v, scroll %d, search %q", s.transcript, s.scroll, s.searchQuery)
	}
	if s.sess != stored || !reflect.DeepEqual(s.history, before) || s.lastResp != "remember this answer" {
		t.Fatal("clear changed conversation or session")
	}
	s.sayService("new output to show")
	if screen := renderGoldenScreen(t, s, 80, 24); strings.Contains(screen, "old output to hide") || !strings.Contains(screen, "new output to show") {
		t.Fatalf("unexpected screen after clear:\n%s", screen)
	}
}

func TestClearTranscriptRegularAndLine(t *testing.T) {
	s := goldenBaseSession()
	s.rawMode, s.regularMode = true, true
	s.sayService("old regular output")
	if got := s.regularNewHistory(80); len(got) == 0 {
		t.Fatal("no initial regular output")
	}
	s.regularStarted = true
	if got := s.handleCommand("/clr"); got != "" {
		t.Fatal(got)
	}
	s.sayService("new regular output")
	for i := 0; i < 2; i++ {
		f, err := os.CreateTemp(t.TempDir(), "regular-*")
		if err != nil {
			t.Fatal(err)
		}
		s.renderRawAt(f, nil, 80, 24)
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		output := string(data)
		if strings.Contains(output, "\x1b[3J") || strings.Contains(output, "old regular output") ||
			strings.Contains(output, "\x1b[2J") != (i == 0) || strings.Contains(output, "new regular output") != (i == 0) {
			t.Fatalf("frame %d after clear: %q", i, output)
		}
	}
	s = goldenBaseSession()
	s.sayService("line output")
	if got := s.handleCommand("/clr"); got != "" || len(s.transcript) != 0 {
		t.Fatalf("line clear: %q, %v", got, s.transcript)
	}
}

// EOF: "clear_transcript_test.go"
