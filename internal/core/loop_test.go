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

func TestRun_MaxSteps(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "read", Input: json.RawMessage(`{"path":"missing"}`)}}},
	}}
	_, err := Run(context.Background(), Options{WorkDir: dir, Model: "m1", MaxSteps: 1, Client: fc}, "loop")
	if err == nil || !strings.Contains(err.Error(), "step limit") {
		t.Errorf("err = %v, want step limit", err)
	}
}

// EOF: "loop_test.go"
