// File: "agent_outcome_test.go"

package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestRunOutcomeEventsAndCounters(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "ls", Input: json.RawMessage(`{"path":"."}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	var checkpoint map[string]any
	var settled map[string]any
	var checkpoints int
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: 1, Client: fc,
		OnEvent: func(ev Event) {
			if ev.Type == EventStepCheckpoint {
				checkpoints++
			}
		},
		ExtensionEvent: func(name string, payload map[string]any) {
			switch name {
			case "step_checkpoint":
				checkpoint = payload
			case "agent_settled":
				settled = payload
			}
		},
	}, "loop")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v, want done", res.Text, err)
	}
	if checkpoints != 1 {
		t.Errorf("EventStepCheckpoint count = %d, want 1", checkpoints)
	}
	if checkpoint == nil || checkpoint["window"] != 2 || checkpoint["steps"] != 1 || checkpoint["checkpoint_steps"] != 1 {
		t.Errorf("step_checkpoint payload = %+v, want window=2 steps=1 checkpoint_steps=1", checkpoint)
	}
	if settled == nil || settled["reason"] != "completed" || settled["steps"] != 2 || settled["windows"] != 2 || settled["tool_calls"] != 1 {
		t.Errorf("agent_settled payload = %+v, want completed steps=2 windows=2 tool_calls=1", settled)
	}
}

// EOF: "agent_outcome_test.go"
