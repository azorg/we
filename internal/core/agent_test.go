// File: "agent_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestAgentHooksAndReuse(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "text", Text: "one"}}, Usage: map[string]any{"input_tokens": 2, "output_tokens": 1, "total_tokens": 3}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "two"}}, Usage: map[string]any{"input_tokens": 3, "output_tokens": 2, "total_tokens": 5}},
	}}
	var prepared, transformed, finished int
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: fc, Mode: PermissionChat,
		Hooks: Hooks{
			PrepareRequest: func(_ context.Context, req *llm.Request) error {
				prepared++
				req.System += "\nHOOK-SYSTEM"
				return nil
			},
			TransformContext: func(_ context.Context, msgs []llm.Message) ([]llm.Message, error) {
				transformed++
				return msgs, nil
			},
			FinishTurn: func(_ context.Context, turn Turn) (TurnDecision, error) {
				finished++
				if turn.Assistant.Role != "assistant" {
					t.Errorf("turn assistant role = %q", turn.Assistant.Role)
				}
				return "", nil
			},
		},
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	res1, err := agent.Run(context.Background(), "first", nil)
	if err != nil || res1.Text != "one" {
		t.Fatalf("Run first = %q err=%v", res1.Text, err)
	}
	if !strings.Contains(fc.reqs[0].System, "HOOK-SYSTEM") {
		t.Errorf("PrepareRequest hook did not modify request: %q", fc.reqs[0].System)
	}
	res2, err := agent.Run(context.Background(), "second", nil)
	if err != nil || res2.Text != "two" {
		t.Fatalf("Run second = %q err=%v", res2.Text, err)
	}
	if prepared != 2 || transformed != 2 || finished != 2 {
		t.Errorf("hook counts prepare=%d transform=%d finish=%d, want 2/2/2", prepared, transformed, finished)
	}
	if len(res2.Messages) < 4 || !strings.Contains(strings.Join(messagesText(res2.Messages), " "), "first") {
		t.Errorf("stateful history lost first prompt: %+v", res2.Messages)
	}
	if got := agent.Usage(); got.TotalTokens != 8 || res2.Usage.TotalTokens != 5 {
		t.Errorf("usage cumulative=%+v run2=%+v, want 8 and 5", got, res2.Usage)
	}
}

func TestAgentToolHooksAndSteering(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "ls", Input: json.RawMessage(`{"path":"."}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	var before, after int
	var agent *Agent
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: fc, Mode: PermissionFullAccess,
		OnEvent: func(ev Event) {
			if ev.Type == EventToolStart && ev.Tool == "ls" {
				if err := agent.Steer("steer now", nil); err != nil {
					t.Errorf("Steer: %v", err)
				}
			}
		},
		Hooks: Hooks{
			BeforeToolCall: func(_ context.Context, _ llm.ContentBlock) error {
				before++
				return nil
			},
			AfterToolCall: func(_ context.Context, _, _ llm.ContentBlock) {
				after++
			},
		},
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	res, err := agent.Run(context.Background(), "start", nil)
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if before != 1 || after != 1 {
		t.Errorf("tool hooks before=%d after=%d, want 1/1", before, after)
	}
	if len(fc.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(fc.reqs))
	}
	second := strings.Join(messagesText(fc.reqs[1].Messages), " ")
	if !strings.Contains(second, "steer now") {
		t.Errorf("steering prompt not delivered before next request: %q", second)
	}
	if steering, follow := agent.QueuedPrompts(); len(steering) != 0 || len(follow) != 0 {
		t.Errorf("queues not drained: steering=%v follow=%v", steering, follow)
	}
}

func TestAgentFollowUpRunsAfterTurn(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "text", Text: "first"}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "second"}}},
	}}
	agent, err := NewAgent(Options{WorkDir: dir, Model: "m1", Client: fc, Mode: PermissionChat})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	if err := agent.FollowUp("next task", nil); err != nil {
		t.Fatalf("FollowUp: %v", err)
	}
	res, err := agent.Run(context.Background(), "start", nil)
	if err != nil || res.Text != "second" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if len(fc.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(fc.reqs))
	}
	if strings.Contains(strings.Join(messagesText(fc.reqs[0].Messages), " "), "next task") {
		t.Errorf("follow-up delivered before first turn ended")
	}
	if !strings.Contains(strings.Join(messagesText(fc.reqs[1].Messages), " "), "next task") {
		t.Errorf("follow-up missing from second request")
	}
}

func TestAgentFinishTurnEndStopsAfterToolBatch(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "ls", Input: json.RawMessage(`{"path":"."}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "should not run"}}},
	}}
	var seenResults int
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: fc, Mode: PermissionFullAccess,
		Hooks: Hooks{FinishTurn: func(_ context.Context, turn Turn) (TurnDecision, error) {
			seenResults = len(turn.ToolResults)
			return TurnEnd, nil
		}},
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	res, err := agent.Run(context.Background(), "start", nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(fc.reqs) != 1 {
		t.Errorf("FinishTurn End still made next request: %d", len(fc.reqs))
	}
	if seenResults != 1 || len(res.Messages) != 3 {
		t.Errorf("seenResults=%d messages=%d, want 1/3", seenResults, len(res.Messages))
	}
}

func TestAgentBuiltInCompactionBetweenRequests(t *testing.T) {
	dir := t.TempDir()
	history := make([]llm.Message, 0, 10)
	for i := 0; i < 10; i++ {
		history = append(history, llm.Message{Role: "user", Content: strings.Repeat("long-context ", 20)})
	}
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}},
	}}
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: fc, Mode: PermissionChat, History: history,
		CompactionEnabled: true, ContextWindow: 100, CompactionReserveTokens: 10,
		CompactionKeepRecentTokens: 20,
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	res, err := agent.Run(context.Background(), "continue", nil)
	if err != nil || res.Text != "ok" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if len(fc.reqs) != 1 {
		t.Fatalf("requests = %d, want 1", len(fc.reqs))
	}
	if len(fc.reqs[0].Messages) >= len(history)+1 {
		t.Errorf("compaction did not reduce context: got %d messages, history %d", len(fc.reqs[0].Messages), len(history))
	}
	joined := strings.Join(messagesText(fc.reqs[0].Messages), " ")
	if !strings.Contains(joined, "[Compacted earlier conversation") {
		t.Errorf("compacted summary missing from request: %q", joined)
	}
}

func messagesText(msgs []llm.Message) []string {
	out := make([]string, 0, len(msgs))
	for _, m := range msgs {
		switch c := m.Content.(type) {
		case string:
			out = append(out, c)
		default:
			if data, err := json.Marshal(c); err == nil {
				out = append(out, string(data))
			}
		}
	}
	return out
}

func TestAgentDequeueQueues(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}}}
	agent, err := NewAgent(Options{WorkDir: dir, Model: "m1", Client: fc, Mode: PermissionChat})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	if err := agent.Steer("steer one", nil); err != nil {
		t.Fatal(err)
	}
	if err := agent.FollowUp("follow one", nil); err != nil {
		t.Fatal(err)
	}
	steering, followUps := agent.DequeueQueues()
	if len(steering) != 1 || steering[0] != "steer one" || len(followUps) != 1 || followUps[0] != "follow one" {
		t.Fatalf("DequeueQueues = %v / %v", steering, followUps)
	}
	if s, f := agent.QueuedPrompts(); len(s) != 0 || len(f) != 0 {
		t.Errorf("queues not empty after dequeue: %v / %v", s, f)
	}
}

func TestAgentExtensionEventsCoverage(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "ls", Input: json.RawMessage(`{"path":"."}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	var names []string
	seen := map[string]int{}
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: fc, Mode: PermissionFullAccess,
		ExtensionEvent: func(name string, payload map[string]any) {
			names = append(names, name)
			seen[name]++
			if payload == nil {
				t.Errorf("event %s payload nil", name)
			}
		},
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	if _, err := agent.Run(context.Background(), "hi", nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, want := range []string{
		"input", "before_agent_start", "agent_start", "turn_start", "context",
		"context_with_system", "before_provider_request", "after_provider_response",
		"message_start", "message_end", "turn_end", "tool_call",
		"tool_execution_start", "tool_execution_update", "tool_result",
		"tool_execution_end", "agent_end", "agent_settled",
	} {
		if seen[want] == 0 {
			t.Errorf("missing extension event %q (got %v)", want, names)
		}
	}
	if len(names) < 2 || names[len(names)-2] != "agent_end" || names[len(names)-1] != "agent_settled" {
		t.Errorf("final extension events = %v, want ... agent_end, agent_settled", names)
	}
}

// EOF: "agent_test.go"
