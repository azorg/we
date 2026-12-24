// File: "filter_test.go"

package core

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/redact"
)

func testFilter(action string) ToolFilter {
	return ToolFilter{Name: "test", Check: func(context.Context, string, string, string) string { return action }}
}

func TestToolFilterDecisions(t *testing.T) {
	ctx := context.Background()
	call := llm.ContentBlock{Name: "read", ID: "r"}
	a := &fakeApprover{decision: ApprovalOnce}
	opts := Options{Mode: PermissionAsk, Approver: a, Permissions: perm.NewSessionService(t.TempDir())}
	check := func(filters ...ToolFilter) authOutcome {
		opts.ToolFilters = filters
		return authorizeToolDetailed(ctx, opts, nil, call, "note.txt")
	}
	ask, block := testFilter("ask"), testFilter("block")
	for _, pair := range [][]ToolFilter{{ask, block}, {block, ask}, {testFilter("unknown")}, {{Name: "missing"}}} {
		if out := check(pair...); out.allowed || out.code == "" || len(a.reqs) != 0 {
			t.Fatalf("unexpected result: %+v", out)
		}
	}
	if out := check(ask, ask); !out.allowed || out.policy != tools.StrictPolicy() || len(a.reqs) != 1 || !a.reqs[0].OnceOnly {
		t.Fatalf("ask widened policy: %+v", out)
	}
	opts.Mode = PermissionChat
	if out := check(ask, ask); !out.allowed || len(a.reqs) != 2 {
		t.Fatalf("expected one combined prompt: %+v", out)
	}
	a.decision = ApprovalProject
	if out := check(ask); out.allowed {
		t.Fatal("accepted persistent approval")
	}
	if _, _, ok := opts.Permissions.Decide("read", "note.txt"); ok {
		t.Fatal("saved rule")
	}
	opts.Approver = nil
	if out := check(testFilter("pass")); out.allowed {
		t.Fatal("pass granted permission")
	}
	if _, err := opts.Permissions.Grant(perm.Session, "read", "note.txt", perm.Deny); err != nil {
		t.Fatal(err)
	}
	if out := check(ask); out.code != "rule_deny" {
		t.Fatalf("rule ignored: %+v", out)
	}
	reg := tools.NewBuiltins()
	reg.SetAvailability(func(string) (bool, string) { return false, "disabled" })
	if out := authorizeToolDetailed(ctx, opts, reg, call, "note.txt"); out.code != "tool_disabled" {
		t.Fatalf("disabled: %+v", out)
	}
}

func TestToolFilterParallelAudit(t *testing.T) {
	dir := t.TempDir()
	rec, err := audit.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rec.Close() }()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "a1", Name: "agent", Input: []byte(`{"prompt":"one"}`)}, {Type: "tool_use", ID: "a2", Name: "agent", Input: []byte(`{"prompt":"two"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	filter := ToolFilter{Name: "limit", Check: func(_ context.Context, id, tool, resource string) string {
		if id == "a1" {
			return "block"
		}
		return "pass"
	}}
	runner := func(_ context.Context, r SubagentRequest) (string, error) {
		if r.Prompt != "two" || len(r.ToolFilters) != 1 {
			t.Error("unexpected worker or missing filter")
		}
		return "ran", nil
	}
	_, err = Run(context.Background(), Options{WorkDir: dir, Client: fc, Model: "m", Mode: PermissionFullAccess, Audit: rec, ToolFilters: []ToolFilter{filter}, MaxParallelSubagents: 2, Subagents: runner}, "go")
	if err != nil {
		t.Fatal(err)
	}
	results := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)
	if len(results) != 2 || !results[0].IsError || results[0].ToolUseID != "a1" || results[1].Content != "ran" {
		t.Fatalf("results: %+v", results)
	}
	entries, err := audit.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	denied := audit.Filter(entries, "tool_call", "agent", "deny", 0)
	if len(denied) != 1 || denied[0].Code != "filter_blocked" || denied[0].Rule != "filter:limit" || denied[0].CallIDDigest != audit.Digest("a1") {
		t.Fatalf("audit: %+v", entries)
	}
}

func TestToolFilterMaskedAndCanceled(t *testing.T) {
	calls := 0
	filter := ToolFilter{Name: "guard", Check: func(_ context.Context, id, tool, target string) string {
		calls++
		if strings.Contains(target, "alice@example.com") {
			t.Error("unmasked address")
		}
		return "pass"
	}}
	opts := Options{Mode: PermissionFullAccess, Redaction: redact.NewDefault(), ToolFilters: []ToolFilter{filter}}
	opts.Redaction.SetEnabled(false)
	ctx, cancel := context.WithCancel(context.Background())
	call := llm.ContentBlock{Name: "bash"}
	if !authorizeToolDetailed(ctx, opts, nil, call, "echo alice@example.com").allowed {
		t.Error("pass rejected")
	}
	cancel()
	if authorizeToolDetailed(ctx, opts, nil, call, "echo hi").allowed || calls != 1 {
		t.Error("canceled check did not fail closed")
	}
}

// EOF: "filter_test.go"
