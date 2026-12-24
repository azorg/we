// File: "tui_queue_test.go"

package cmd

import (
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

func TestTUIAgentQueueLifecycle(t *testing.T) {
	var q tuiAgentQueue
	var current, next core.Agent
	check := func(stage string, read func() ([]string, []string), wantSteer, wantFollow []string) {
		t.Helper()
		steer, follow := read()
		if !slices.Equal(steer, wantSteer) || !slices.Equal(follow, wantFollow) {
			t.Fatalf("%s: steering=%q follow-ups=%q, want %q / %q", stage, steer, follow, wantSteer, wantFollow)
		}
	}

	attachments := []llm.ContentBlock{{Type: "text", Text: "original"}}
	if err := q.Steer("buffered steer", attachments); err != nil {
		t.Fatal(err)
	}
	if err := q.FollowUp("buffered follow", nil); err != nil {
		t.Fatal(err)
	}
	attachments[0].Text = "modified"
	if len(q.steering) != 1 {
		t.Fatalf("buffered steering entries = %d, want 1", len(q.steering))
	}
	if got := q.steering[0].attachments; len(got) != 1 || got[0].Text != "original" {
		t.Fatalf("buffered attachments = %+v, want the original attachment", got)
	}
	check("buffered", q.QueuedPrompts, []string{"buffered steer"}, []string{"buffered follow"})

	q.attach(&current)
	check("flushed to current agent", current.QueuedPrompts, []string{"buffered steer"}, []string{"buffered follow"})
	q.detach(&next) // A stale detach must not disconnect the current agent.
	if err := q.Steer("active steer", nil); err != nil {
		t.Fatal(err)
	}
	if err := q.FollowUp("active follow", nil); err != nil {
		t.Fatal(err)
	}
	for _, enqueue := range []func(string, []llm.ContentBlock) error{q.Steer, q.FollowUp} {
		if err := enqueue(" \t", nil); err == nil || !strings.Contains(err.Error(), "empty queued prompt") {
			t.Fatalf("enqueue blank prompt: error = %v, want empty queued prompt", err)
		}
	}
	wantSteer := []string{"buffered steer", "active steer"}
	wantFollow := []string{"buffered follow", "active follow"}
	check("active queue view", q.QueuedPrompts, wantSteer, wantFollow)
	check("drain active", q.DequeueQueues, wantSteer, wantFollow)
	check("adapter after drain", q.QueuedPrompts, nil, nil)
	check("agent after drain", current.QueuedPrompts, nil, nil)

	q.detach(&current)
	if err := q.Steer("cancelled steer", nil); err != nil {
		t.Fatal(err)
	}
	if err := q.FollowUp("cancelled follow", nil); err != nil {
		t.Fatal(err)
	}
	check("drain detached", q.DequeueQueues, []string{"cancelled steer"}, []string{"cancelled follow"})
	check("adapter after detached drain", q.QueuedPrompts, nil, nil)
	if err := q.Steer("next run", nil); err != nil {
		t.Fatal(err)
	}
	check("old agent unaffected", current.QueuedPrompts, nil, nil)
	q.attach(&next)
	check("next agent", next.QueuedPrompts, []string{"next run"}, nil)
	check("next queue view", q.QueuedPrompts, []string{"next run"}, nil)
}

// EOF: "tui_queue_test.go"
