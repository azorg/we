// File: "order_test.go"

package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
)

func TestToolEntriesPrecedeAssistantAnswer(t *testing.T) {
	s := &session{mode: core.PermissionChat, rawMode: true, opts: Options{WorkDir: t.TempDir()}}
	s.beginUserGroup("Hi")
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, Tool: "bash", Input: `{"command":"echo tool"}`})
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, Tool: "bash", Output: "tool-ok"})
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, Delta: "FINAL-ANSWER"})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "FINAL-ANSWER"})
	s.flushToolEntries()
	joined := strings.Join(s.transcript, "\n")
	order := []string{"You:", "Intermediate:", "[tool] bash", "Assistant:", "FINAL-ANSWER"}
	last := -1
	for _, want := range order {
		idx := strings.Index(joined, want)
		if idx < 0 {
			t.Fatalf("transcript missing %q:\n%s", want, joined)
		}
		if idx <= last {
			t.Fatalf("transcript order wrong around %q:\n%s", want, joined)
		}
		last = idx
	}
}

func TestFinishExecDrainsQueuedEventsInOrder(t *testing.T) {
	s := &session{mode: core.PermissionChat, opts: Options{WorkDir: t.TempDir()}}
	s.beginUserGroup("Hi")
	events := make(chan core.Event, 8)
	events <- core.Event{Type: core.EventToolStart, Tool: "bash", Input: `{"command":"echo tool"}`}
	events <- core.Event{Type: core.EventToolEnd, Tool: "bash", Output: "tool-ok"}
	events <- core.Event{Type: core.EventTextDelta, Delta: "FINAL-ANSWER"}
	events <- core.Event{Type: core.EventTurnEnd, Delta: "FINAL-ANSWER"}
	s.execEvents = events
	s.finishExec(context.Background(), execOutcome{res: core.Result{Text: "FINAL-ANSWER"}})
	joined := strings.Join(s.transcript, "\n")
	order := []string{"You:", "Intermediate:", "[tool] bash", "Assistant:", "FINAL-ANSWER"}
	last := -1
	for _, want := range order {
		idx := strings.Index(joined, want)
		if idx < 0 {
			t.Fatalf("transcript missing %q:\n%s", want, joined)
		}
		if idx <= last {
			t.Fatalf("transcript order wrong around %q:\n%s", want, joined)
		}
		last = idx
	}
	if strings.Count(joined, "FINAL-ANSWER") != 1 {
		t.Fatalf("final answer duplicated:\n%s", joined)
	}
}

// EOF: "order_test.go"
