// File: "audit_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/llm"
)

func TestRun_AuditRecordsDeniedAndAllowedToolCalls(t *testing.T) {
	dir := t.TempDir()
	auditDir := t.TempDir()
	rec, err := audit.Open(auditDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rec.Close() }()

	// chat mode without approver denies the write and records the denial.
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "t1", Name: "write", Input: json.RawMessage(`{"path":"out.txt","content":"SECRET-ARG"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	if _, err := Run(context.Background(), Options{WorkDir: dir, Model: "m", Mode: PermissionChat, Client: fc, Audit: rec, AuditActor: "main", SessionID: "s1"}, "go"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	entries, err := audit.Read(auditDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("Read = %d err=%v", len(entries), err)
	}
	e := entries[0]
	if e.Kind != "tool_call" || e.Tool != "write" || e.Decision != "deny" || e.Mode != "chat" || e.Code != "approval_required" || e.Actor != "main" || e.Session != "s1" {
		t.Errorf("denied entry = %+v", e)
	}
	if e.ArgsDigest == "" || e.ResourceDigest == "" || strings.Contains(e.ArgsDigest, "SECRET") {
		t.Errorf("digests = %+v", e)
	}

	// full-access runs the tool and records an ok decision with approver.
	fc2 := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "t2", Name: "write", Input: json.RawMessage(`{"path":"out.txt","content":"ok"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	if _, err := Run(context.Background(), Options{WorkDir: dir, Model: "m", Mode: PermissionFullAccess, Client: fc2, Audit: rec}, "go"); err != nil {
		t.Fatalf("Run full: %v", err)
	}
	entries, _ = audit.Read(auditDir)
	if len(entries) != 2 || entries[1].Decision != "ok" || entries[1].Approver != "full-access" || entries[1].Rule != "mode:full-access" {
		t.Fatalf("allowed entry = %+v", entries)
	}
}

// EOF: "audit_test.go"
