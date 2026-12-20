// File: "permissions_test.go"

package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
)

type approvingClient struct{}

func (approvingClient) Messages(context.Context, llm.Request) (*llm.Response, error) {
	return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}, nil
}

type fakeApprover struct {
	decision ApprovalDecision
	reqs     []ApprovalRequest
}

func (f *fakeApprover) Approve(_ context.Context, req ApprovalRequest) (ApprovalDecision, error) {
	f.reqs = append(f.reqs, req)
	return f.decision, nil
}

func TestRun_DefaultChatDeniesToolsNonInteractive(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "read", Input: json.RawMessage(`{"path":"note.txt"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "m1", Client: fc}, "read")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Text != "done" {
		t.Errorf("text = %q", res.Text)
	}
	if len(fc.reqs) < 2 {
		t.Fatalf("requests = %d", len(fc.reqs))
	}
	results := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)
	if !results[0].IsError || !strings.Contains(results[0].Content, "requires explicit approval") {
		t.Errorf("tool result = %+v, want approval denial", results[0])
	}
	if !strings.Contains(results[0].Content, "--full-access") {
		t.Errorf("denial should mention --full-access: %q", results[0].Content)
	}
}

func TestRun_PermissionRulesAllowAndDeny(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	agentDir := t.TempDir()
	svc, err := perm.NewService(agentDir, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Grant(perm.Project, "read", "note.txt", perm.Allow); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Grant(perm.Project, "bash", "*", perm.Deny); err != nil {
		t.Fatal(err)
	}
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "read", Input: json.RawMessage(`{"path":"note.txt"}`)}}},
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c2", Name: "bash", Input: json.RawMessage(`{"command":"echo hi"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "m1", Client: fc, Permissions: svc}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	first := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)[0]
	if first.IsError || first.Content != "hello" {
		t.Errorf("allowed read result = %+v", first)
	}
	second := fc.reqs[2].Messages[len(fc.reqs[2].Messages)-1].Content.([]llm.ContentBlock)[0]
	if !second.IsError || !strings.Contains(second.Content, "denies bash") {
		t.Errorf("denied bash result = %+v", second)
	}
}

func TestRun_ApproverScopes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	agentDir := t.TempDir()
	svc, err := perm.NewService(agentDir, dir)
	if err != nil {
		t.Fatal(err)
	}
	approver := &fakeApprover{decision: ApprovalProject}
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "read", Input: json.RawMessage(`{"path":"note.txt"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}},
	}}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Client: fc, Permissions: svc, Approver: approver,
	}, "read")
	if err != nil || res.Text != "ok" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if len(approver.reqs) != 1 || approver.reqs[0].Tool != "read" || approver.reqs[0].Resource != "note.txt" {
		t.Errorf("approval requests = %+v", approver.reqs)
	}
	entries, _ := svc.List()
	if len(entries) != 1 || entries[0].Scope != perm.Project || entries[0].Effect != perm.Allow {
		t.Errorf("project grant entries = %+v", entries)
	}
	// A new service instance has the project rule persisted.
	svc2, _ := perm.NewService(agentDir, dir)
	if eff, _, matched := svc2.Decide("read", "note.txt"); !matched || eff != perm.Allow {
		t.Errorf("persisted project rule = %q matched=%v", eff, matched)
	}
}

func TestRun_ApproverGlobalStoresUserRule(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	agentDir := t.TempDir()
	svc, _ := perm.NewService(agentDir, dir)
	approver := &fakeApprover{decision: ApprovalGlobal}
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "read", Input: json.RawMessage(`{"path":"note.txt"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}},
	}}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "m1", Client: fc, Permissions: svc, Approver: approver}, "read")
	if err != nil || res.Text != "ok" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	entries, _ := svc.List()
	foundGlobal := false
	for _, e := range entries {
		if e.Scope == perm.User && e.Tool == "read" && e.Resource == "note.txt" && e.Effect == perm.Allow {
			foundGlobal = true
		}
	}
	if !foundGlobal {
		t.Errorf("global grant not persisted: %+v", entries)
	}
}

func TestRun_ModeDirectiveAliases(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	// read-all alias allows workspace reads like ask without approval.
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "read", Input: json.RawMessage(`{"path":"sub/note.txt"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "note.txt"), []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "m1", Mode: PermissionMode("read-all"), Client: fc}, "read")
	if err != nil || res.Text != "done" {
		t.Fatalf("read-all Run = %q err=%v", res.Text, err)
	}
	result := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)[0]
	if result.IsError || result.Content != "nested" {
		t.Errorf("read-all read result = %+v", result)
	}
	// all alias grants full access including shell commands.
	all := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "bash", Input: json.RawMessage(`{"command":"printf ok"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	res, err = Run(context.Background(), Options{WorkDir: dir, Model: "m1", Mode: PermissionMode("all"), Client: all}, "run")
	if err != nil || res.Text != "done" {
		t.Fatalf("all Run = %q err=%v", res.Text, err)
	}
	result = all.reqs[1].Messages[2].Content.([]llm.ContentBlock)[0]
	if result.IsError || result.Content != "ok" {
		t.Errorf("all bash result = %+v", result)
	}
}

// EOF: "permissions_test.go"
