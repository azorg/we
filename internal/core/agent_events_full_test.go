// File: "agent_events_full_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

type streamEventsClient struct {
	calls int
}

func (c *streamEventsClient) Messages(_ context.Context, _ llm.Request) (*llm.Response, error) {
	return c.next(nil)
}

func (c *streamEventsClient) MessagesStream(_ context.Context, _ llm.Request, onDelta llm.DeltaHandler) (*llm.Response, error) {
	return c.next(onDelta)
}

func (c *streamEventsClient) next(onDelta llm.DeltaHandler) (*llm.Response, error) {
	c.calls++
	if c.calls == 1 {
		if onDelta != nil {
			onDelta(llm.Delta{Type: "thinking", Text: "plan"})
		}
		return &llm.Response{
			Content: []llm.ContentBlock{{
				Type: "tool_use", ID: "t1", Name: "ls", Input: json.RawMessage(`{"path":"."}`),
			}},
			StopReason: "tool_use",
		}, nil
	}
	if onDelta != nil {
		onDelta(llm.Delta{Type: "text", Text: "done"})
	}
	return &llm.Response{
		Content:    []llm.ContentBlock{{Type: "text", Text: "done"}},
		StopReason: "end_turn",
	}, nil
}

func TestAgentExtensionEventsStreamingAndTools(t *testing.T) {
	dir := t.TempDir()
	client := &streamEventsClient{}
	seen := map[string]int{}
	var order []string
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: client, Mode: PermissionFullAccess,
		ExtensionEvent: func(name string, payload map[string]any) {
			seen[name]++
			order = append(order, name)
			if payload == nil {
				t.Errorf("event %q payload is nil", name)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agent.Run(context.Background(), "hi", nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []string{
		"input", "before_agent_start", "agent_start", "turn_start",
		"context", "context_with_system", "before_provider_request",
		"provider_stream_event", "message_update", "after_provider_response",
		"message_start", "message_start", "message_end", "turn_end",
		"tool_call", "tool_execution_start", "tool_execution_update",
		"tool_result", "tool_execution_end", "provider_stream_event",
		"message_update", "message_end", "turn_end", "agent_end",
		"agent_settled",
	}
	for _, name := range want {
		if seen[name] == 0 {
			t.Errorf("missing event %q (got %s)", name, strings.Join(order, ","))
		}
	}
	if seen["message_update"] < 2 || seen["provider_stream_event"] < 2 {
		t.Errorf("streaming events = message_update:%d provider_stream_event:%d, want >=2", seen["message_update"], seen["provider_stream_event"])
	}
	if seen["message_start"] != 2 || seen["message_end"] != 2 {
		t.Errorf("message events = start:%d end:%d, want 2 each", seen["message_start"], seen["message_end"])
	}
	if seen["tool_call"] != 1 || seen["tool_result"] != 1 {
		t.Errorf("tool events = call:%d result:%d, want 1 each", seen["tool_call"], seen["tool_result"])
	}
	if len(order) < 2 || order[len(order)-2] != "agent_end" || order[len(order)-1] != "agent_settled" {
		t.Errorf("final events = %v, want ... agent_end, agent_settled", order)
	}
}

func TestAgentExtensionEventPanicIsolated(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{{
		Content: []llm.ContentBlock{{Type: "text", Text: "ok"}},
	}}}
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: fc, Mode: PermissionFullAccess,
		ExtensionEvent: func(name string, _ map[string]any) {
			panic("handler panic: " + name)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := agent.Run(context.Background(), "hi", nil)
	if err != nil || res.Text != "ok" {
		t.Fatalf("Run with panicking handler = %q err=%v", res.Text, err)
	}
}

// EOF: "agent_events_full_test.go"
