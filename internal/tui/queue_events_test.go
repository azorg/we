// File: "queue_events_test.go"

package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

func TestStreamTurnEndAndQueuedUserMessage(t *testing.T) {
	s := &session{mode: core.PermissionChat, rawMode: true, opts: Options{WorkDir: t.TempDir()}}
	s.streamText = "first part"
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "first part"})
	if !s.streamCommitted || s.streamText != "" {
		t.Errorf("turn end did not commit stream: committed=%v stream=%q", s.streamCommitted, s.streamText)
	}
	joined := strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "first part") || !strings.Contains(joined, "Assistant:") {
		t.Errorf("turn end transcript = %q", joined)
	}
	s.handleStreamEvent(core.Event{Type: core.EventUserMessage, Delta: "steer next"})
	joined = strings.Join(s.transcript, "\n")
	if !strings.Contains(joined, "steer next") || !strings.Contains(joined, "You:") {
		t.Errorf("queued user message missing from transcript: %q", joined)
	}
	s.history = []llm.Message{{Role: "assistant", Content: "first part"}}
	s.applyExecResult(context.Background(), core.Result{Text: "first part", Messages: s.history})
	if strings.Count(strings.Join(s.transcript, "\n"), "first part") != 1 {
		t.Errorf("committed streamed text was duplicated: %q", strings.Join(s.transcript, "\n"))
	}
}

// EOF: "queue_events_test.go"
