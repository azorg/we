// File: "managed_policy_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/policy"
)

func TestRun_ManagedPolicyDeniesEvenFullAccess(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "t1", Name: "write", Input: json.RawMessage(`{"path":"x.txt","content":"x"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	mp := &policy.Policy{Version: 1, DenyTools: []string{"write"}}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "m", Mode: PermissionFullAccess, Client: fc, ManagedPolicy: mp}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	results := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)
	if !results[0].IsError || !strings.Contains(results[0].Content, "managed policy") {
		t.Errorf("managed deny result = %+v", results[0])
	}
}

func TestRun_ManagedHookFailClosed(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "t1", Name: "bash", Input: json.RawMessage(`{"command":"echo hi"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	mp := &policy.Policy{Version: 1, ToolCallBefore: &policy.HookConfig{Command: `grep -q '"tool":"write"'`, TimeoutSeconds: 2}}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "m", Mode: PermissionFullAccess, Client: fc, ManagedPolicy: mp}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	results := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)
	if !results[0].IsError || !strings.Contains(results[0].Content, "managed policy hook denied") {
		t.Errorf("managed hook result = %+v", results[0])
	}
}

// EOF: "managed_policy_test.go"
