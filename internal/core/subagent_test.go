// File: "subagent_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestRun_SubagentToolAndModelPriority(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "a1", Name: "agent", Input: json.RawMessage(`{"prompt":"review this","role":"helper","model":"other/model"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	var gotReq SubagentRequest
	runner := func(_ context.Context, req SubagentRequest) (string, error) {
		gotReq = req
		return "sub result", nil
	}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "parent/model", Mode: PermissionFullAccess, Client: fc, Subagents: runner}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if gotReq.Prompt != "review this" || gotReq.Role != "helper" || gotReq.Model != "other/model" || gotReq.ParentModel != "parent/model" {
		t.Errorf("subagent request = %+v", gotReq)
	}
	if len(fc.reqs[0].Tools) == 0 || fc.reqs[0].Tools[len(fc.reqs[0].Tools)-1].Name != "agent" {
		t.Errorf("agent tool not offered: %+v", fc.reqs[0].Tools)
	}
	results := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)
	if results[0].IsError || results[0].Content != "sub result" {
		t.Errorf("subagent tool result = %+v", results[0])
	}
}

func TestRun_SubagentToolDeniedInChat(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "a1", Name: "agent", Input: json.RawMessage(`{"prompt":"x"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "m", Mode: PermissionChat, Client: fc, Subagents: func(context.Context, SubagentRequest) (string, error) {
		t.Errorf("subagent runner must not run without approval in chat mode")
		return "", nil
	}}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	results := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)
	if !results[0].IsError || !strings.Contains(results[0].Content, "requires explicit approval") {
		t.Errorf("denied result = %+v", results[0])
	}
}

// EOF: "subagent_test.go"
