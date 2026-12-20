// File: "turn_end_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
)

func TestTurnEndEmptyDeltaDiscardsStreamedToolCallMarkup(t *testing.T) {
	s := &session{mode: core.PermissionChat, rawMode: true, opts: Options{WorkDir: t.TempDir()}}
	s.beginUserGroup("task")
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, Delta: `<tool_calls><tool_invoke name="write">`})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: ""})
	if s.streamText != "" || s.streamCommitted {
		t.Errorf("empty turn_end must discard streamed markup: stream=%q committed=%v", s.streamText, s.streamCommitted)
	}
	joined := strings.Join(s.transcript, "\n")
	if strings.Contains(joined, "<tool_calls") {
		t.Errorf("streamed textual tool call leaked into transcript: %q", joined)
	}
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, Tool: "write", Input: `{"path":"out.txt"}`})
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, Tool: "write", Output: "ok"})
	s.flushToolEntries()
	joined = strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "[tool] write") {
		t.Errorf("recovered tool entry missing after discarded markup: %q", joined)
	}
}

// EOF: "turn_end_test.go"
