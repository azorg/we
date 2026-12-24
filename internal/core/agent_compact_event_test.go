// File: "agent_compact_event_test.go"

package core

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestAgentCompactionEmitsEvent(t *testing.T) {
	dir := t.TempDir()
	history := make([]llm.Message, 0, 10)
	for i := 0; i < 10; i++ {
		history = append(history, llm.Message{Role: "user", Content: strings.Repeat("long-context ", 20)})
	}
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}},
	}}
	var events []Event
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: fc, Mode: PermissionChat, History: history,
		CompactionEnabled: true, ContextWindow: 100, CompactionReserveTokens: 10,
		CompactionKeepRecentTokens: 20,
		OnEvent:                    func(ev Event) { events = append(events, ev) },
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	if _, err := agent.Run(context.Background(), "continue", nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var compact *Event
	for i := range events {
		if events[i].Type == EventCompact {
			compact = &events[i]
		}
	}
	if compact == nil {
		t.Fatalf("no EventCompact emitted: %+v", events)
	}
	if compact.Delta != "auto" || compact.ContextTokens <= 0 {
		t.Errorf("EventCompact = %+v, want reason auto and positive ContextTokens", *compact)
	}
}

func TestAgentOverflowCompactionEmitsEvent(t *testing.T) {
	dir := t.TempDir()
	history := make([]llm.Message, 0, 8)
	for i := 0; i < 8; i++ {
		history = append(history, llm.Message{Role: "user", Content: strings.Repeat("old context ", 20)})
	}
	client := &overflowClient{err: &llm.HTTPError{StatusCode: 400, Body: "maximum context length exceeded"}}
	var events []Event
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: client, Mode: PermissionChat, History: history,
		CompactionEnabled: true, ContextWindow: 100000, CompactionKeepRecentTokens: 10,
		OnEvent: func(ev Event) { events = append(events, ev) },
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	if _, err := agent.Run(context.Background(), "continue", nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var compact *Event
	for i := range events {
		if events[i].Type == EventCompact {
			compact = &events[i]
		}
	}
	if compact == nil {
		t.Fatalf("no EventCompact emitted: %+v", events)
	}
	if compact.Delta != "overflow" || compact.ContextTokens <= 0 {
		t.Errorf("EventCompact = %+v, want reason overflow and positive ContextTokens", *compact)
	}
}

// EOF: "agent_compact_event_test.go"
