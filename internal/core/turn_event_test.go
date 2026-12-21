// File: "turn_event_test.go"

package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestTurnEndCarriesToolCallsAndFinalClassification(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{
			{Type: "text", Text: "working on it"},
			{Type: "tool_use", ID: "c1", Name: "write", Input: json.RawMessage(`{"path":"out.txt","content":"x"}`)},
		}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	var turns []Event
	_, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: fc,
		OnEvent: func(ev Event) {
			if ev.Type == EventTurnEnd {
				turns = append(turns, ev)
			}
		},
	}, "do task")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(turns) != 2 {
		t.Fatalf("turn_end events = %d, want 2: %+v", len(turns), turns)
	}
	if !turns[0].HasToolCalls || turns[0].Final {
		t.Errorf("tool turn classification = has_tool_calls:%v final:%v, want true/false", turns[0].HasToolCalls, turns[0].Final)
	}
	if turns[1].HasToolCalls || !turns[1].Final {
		t.Errorf("final turn classification = has_tool_calls:%v final:%v, want false/true", turns[1].HasToolCalls, turns[1].Final)
	}
}

// EOF: "turn_event_test.go"
