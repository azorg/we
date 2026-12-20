// File: "loop_test.go"

package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

type fakeClient struct {
	responses []*llm.Response
	reqs      []llm.Request
}

func (f *fakeClient) Messages(_ context.Context, req llm.Request) (*llm.Response, error) {
	f.reqs = append(f.reqs, req)
	if len(f.reqs) > len(f.responses) {
		return nil, context.Canceled
	}
	return f.responses[len(f.reqs)-1], nil
}

func TestRun_ToolLoopWrite(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("PROJECT-MARKER"), 0o644)
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{
			Type:  "tool_use",
			ID:    "call_1",
			Name:  "write",
			Input: json.RawMessage(`{"path":"out.txt","content":"hello"}`),
		}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	var events []Event
	res, err := Run(context.Background(), Options{
		WorkDir: dir,
		Model:   "m1",
		Mode:    PermissionFullAccess,
		Client:  fc,
		OnEvent: func(ev Event) { events = append(events, ev) },
	}, "write file")
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if res.Text != "done" {
		t.Errorf("final text = %q, want done", res.Text)
	}
	if len(res.Messages) < 3 {
		t.Errorf("result messages = %d, want >=3", len(res.Messages))
	}
	data, err := os.ReadFile(filepath.Join(dir, "out.txt"))
	if err != nil || string(data) != "hello" {
		t.Errorf("written file = %q err=%v", data, err)
	}
	if !strings.Contains(fc.reqs[0].System, "PROJECT-MARKER") {
		t.Errorf("system prompt missing AGENTS.md context")
	}
	if len(fc.reqs[0].Tools) == 0 {
		t.Errorf("first request has no tools")
	}
	if len(fc.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(fc.reqs))
	}
	msgs := fc.reqs[1].Messages
	if len(msgs) != 3 || msgs[2].Role != "user" {
		t.Fatalf("second request messages = %+v", msgs)
	}
	results, ok := msgs[2].Content.([]llm.ContentBlock)
	if !ok || len(results) != 1 || results[0].Type != "tool_result" || results[0].ToolUseID != "call_1" {
		t.Errorf("tool result content = %#v", msgs[2].Content)
	}
	sawStart := false
	for _, ev := range events {
		if ev.Type == EventToolStart && ev.Tool == "write" {
			sawStart = true
		}
	}
	if !sawStart {
		t.Errorf("events = %+v, want tool_start write", events)
	}
}

func TestRun_PermissionDenied(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{
			Type:  "tool_use",
			ID:    "call_1",
			Name:  "write",
			Input: json.RawMessage(`{"path":"out.txt","content":"hello"}`),
		}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "denied"}}},
	}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionAsk, Client: fc,
	}, "write file")
	if err != nil || res.Text != "denied" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "out.txt")); !os.IsNotExist(err) {
		t.Errorf("file was created despite permission denial")
	}
	results := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)
	if !results[0].IsError || !strings.Contains(results[0].Content, "permission denied") {
		t.Errorf("tool result = %+v", results[0])
	}
}

func TestRun_MaxStepsFinalizesWithoutTools(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "read", Input: json.RawMessage(`{"path":"missing"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "final summary"}}},
	}}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "m1", MaxSteps: 1, Client: fc}, "loop")
	if err != nil {
		t.Fatalf("Run error = %v, want graceful finalization", err)
	}
	if res.Text != "final summary" {
		t.Errorf("final text = %q, want final summary", res.Text)
	}
	if len(fc.reqs) != 2 {
		t.Fatalf("provider requests = %d, want 2 (one tool step + finalization)", len(fc.reqs))
	}
	if len(fc.reqs[1].Tools) != 0 {
		t.Errorf("finalization request exposed tools: %d", len(fc.reqs[1].Tools))
	}
	if !strings.Contains(fc.reqs[1].System, "budget is exhausted") || !strings.Contains(fc.reqs[1].System, "Do not call any tools") {
		t.Errorf("finalization system prompt missing instruction: %q", fc.reqs[1].System)
	}
	if len(res.Messages) != 4 || res.Messages[3].Role != "assistant" {
		t.Errorf("messages = %d, want user, tool_use, tool_result, final assistant", len(res.Messages))
	}
}

func TestRun_MaxStepsPreservesUsage(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{
			Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "ls", Input: json.RawMessage(`{"path":"."}`)}},
			Usage:   map[string]any{"input_tokens": 11, "output_tokens": 4, "total_tokens": 15},
		},
		{
			Content: []llm.ContentBlock{{Type: "text", Text: "done"}},
			Usage:   map[string]any{"input_tokens": 5, "output_tokens": 2, "total_tokens": 7},
		},
	}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: 1, Client: fc,
	}, "loop")
	if err != nil {
		t.Fatalf("err = %v, want graceful finalization", err)
	}
	if res.Usage.TotalTokens != 22 || res.Usage.InputTokens != 16 || res.Usage.OutputTokens != 6 {
		t.Errorf("usage = %+v, want 16/6/22", res.Usage)
	}
	if len(res.Messages) != 4 {
		t.Errorf("messages = %d, want 4", len(res.Messages))
	}
}

func TestRun_MaxStepsFallbackWhenFinalizationEmpty(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "ls", Input: json.RawMessage(`{"path":"."}`)}}},
		{Content: []llm.ContentBlock{{Type: "thinking", Thinking: "no text"}}},
	}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: 1, Client: fc,
	}, "loop")
	if err != nil {
		t.Fatalf("err = %v, want graceful fallback", err)
	}
	if !strings.Contains(res.Text, "Stopped at the step limit (1)") || !strings.Contains(res.Text, "continue") {
		t.Errorf("fallback text = %q", res.Text)
	}
	if len(fc.reqs) != 2 || len(fc.reqs[1].Tools) != 0 {
		t.Errorf("finalization requests = %d tools=%d", len(fc.reqs), len(fc.reqs[1].Tools))
	}
	if len(res.Messages) != 4 {
		t.Errorf("messages = %d, want 4 including fallback status", len(res.Messages))
	}
}

func TestRun_MaxTokensTruncatedThinkingOnlyReportsLimit(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{{
		Content:    []llm.ContentBlock{{Type: "thinking", Thinking: "partial reasoning"}},
		StopReason: "max_tokens",
		Usage:      map[string]any{"input_tokens": 100, "output_tokens": 2048, "total_tokens": 2148},
	}}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", MaxTokens: 2048, Mode: PermissionChat, Client: fc,
	}, "close TD-001")
	if err == nil || !strings.Contains(err.Error(), "max-tokens limit (2048)") || !strings.Contains(err.Error(), "increase max-tokens") {
		t.Fatalf("err = %v, want actionable max-tokens truncation error", err)
	}
	if len(res.Messages) != 1 {
		t.Errorf("partial messages = %d, want 1 (only user prompt; truncated thinking turn dropped)", len(res.Messages))
	}
	if res.Usage.TotalTokens != 2148 {
		t.Errorf("usage total = %d, want 2148", res.Usage.TotalTokens)
	}
}

func TestRun_MaxTokensPartialTextReportsLimit(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{{
		Content:    []llm.ContentBlock{{Type: "text", Text: "partial answer"}},
		StopReason: "max_tokens",
		Usage:      map[string]any{"input_tokens": 50, "output_tokens": 2048, "total_tokens": 2098},
	}}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", MaxTokens: 2048, Mode: PermissionChat, Client: fc,
	}, "answer")
	if err == nil || !strings.Contains(err.Error(), "max-tokens limit (2048)") {
		t.Fatalf("err = %v, want max-tokens truncation error", err)
	}
	if len(res.Messages) != 2 || res.Messages[1].Role != "assistant" {
		t.Errorf("partial messages = %+v, want user + partial assistant text", res.Messages)
	}
	if res.Usage.TotalTokens != 2098 {
		t.Errorf("usage total = %d, want 2098", res.Usage.TotalTokens)
	}
}

func TestRun_MaxTokensTruncatedToolCallNotExecuted(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{{
		Content: []llm.ContentBlock{{
			Type:  "tool_use",
			ID:    "call_partial",
			Name:  "write",
			Input: json.RawMessage(`{"path":"out.txt","content":"partial"}`),
		}},
		StopReason: "max_tokens",
	}}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", MaxTokens: 2048, Mode: PermissionFullAccess, Client: fc,
	}, "write file")
	if err == nil || !strings.Contains(err.Error(), "max-tokens limit (2048)") {
		t.Fatalf("err = %v, want max-tokens truncation error", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "out.txt")); !os.IsNotExist(statErr) {
		t.Errorf("truncated tool call was executed: stat err=%v", statErr)
	}
	if len(res.Messages) != 1 {
		t.Errorf("partial messages = %d, want 1 (only user prompt; truncated tool turn dropped)", len(res.Messages))
	}
}

type failingClient struct {
	calls int
}

func (f *failingClient) Messages(_ context.Context, _ llm.Request) (*llm.Response, error) {
	f.calls++
	if f.calls == 1 {
		return &llm.Response{
			Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "ls", Input: json.RawMessage(`{"path":"."}`)}},
			Usage:   map[string]any{"input_tokens": 5, "output_tokens": 2, "total_tokens": 7},
		}, nil
	}
	return nil, context.Canceled
}

func TestRun_ProviderErrorPreservesPartialMessages(t *testing.T) {
	dir := t.TempDir()
	fc := &failingClient{}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: 5, Client: fc,
	}, "loop")
	if err == nil {
		t.Fatal("Run error = nil, want provider error")
	}
	if len(res.Messages) != 3 {
		t.Errorf("partial messages = %d, want 3", len(res.Messages))
	}
	if res.Usage.TotalTokens != 7 {
		t.Errorf("usage total = %d, want 7", res.Usage.TotalTokens)
	}
}

// EOF: "loop_test.go"
