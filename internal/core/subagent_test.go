// File: "subagent_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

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

// TestRun_SubagentToolSingleToolEnd checks that one agent tool call emits
// exactly one tool_start and one tool_end event, and that tool_end carries the
// measured duration (BUG 0038: the agent tool emitted a second, duration-less
// tool_end from executeTool in addition to the batch-level one).
func TestRun_SubagentToolSingleToolEnd(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "a1", Name: "agent", Input: json.RawMessage(`{"prompt":"work"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	var events []Event
	runner := func(_ context.Context, _ SubagentRequest) (string, error) {
		time.Sleep(3 * time.Millisecond)
		return "sub result", nil
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "parent/model", Mode: PermissionFullAccess, Client: fc, Subagents: runner,
		OnEvent: func(ev Event) { events = append(events, ev) },
	}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	starts, ends := 0, 0
	for _, ev := range events {
		if ev.Tool != "agent" {
			continue
		}
		switch ev.Type {
		case EventToolStart:
			starts++
		case EventToolEnd:
			ends++
			if ev.DurationMs <= 0 {
				t.Errorf("agent tool_end without duration: %+v", ev)
			}
		}
	}
	if starts != 1 || ends != 1 {
		t.Errorf("agent tool events = %d start / %d end, want exactly 1/1", starts, ends)
	}
}

// subagentUsageReport is the usage a stub subagent runner reports to the
// parent session for accounting checks.
var subagentUsageReport = Usage{
	InputTokens: 100, OutputTokens: 50, TotalTokens: 150,
	RequestBytes: 400, ResponseBytes: 250, DurationMs: 700,
	Cost: 0.25, CostKnown: true, Currency: "USD",
}

// reportUsageRunner returns a stub runner that reports u through the request
// usage callback (BUG 0037 regression helper).
func reportUsageRunner(t *testing.T, u Usage) SubagentRunner {
	t.Helper()
	return func(_ context.Context, req SubagentRequest) (string, error) {
		if req.ReportUsage == nil {
			t.Errorf("subagent request has no usage report callback")
			return "sub result", nil
		}
		req.ReportUsage(u)
		return "sub result", nil
	}
}

// TestRun_SubagentUsageFoldedIntoSession checks that usage reported by a
// subagent is folded into the parent Result.Usage and the cumulative agent
// usage, and is counted only once (BUG 0037).
func TestRun_SubagentUsageFoldedIntoSession(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "a1", Name: "agent", Input: json.RawMessage(`{"prompt":"work"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	agent, err := NewAgent(Options{WorkDir: dir, Model: "parent/model", Mode: PermissionFullAccess, Client: fc, Subagents: reportUsageRunner(t, subagentUsageReport)})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	res, err := agent.Run(context.Background(), "go", nil)
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	u := res.Usage
	if u.InputTokens != subagentUsageReport.InputTokens || u.OutputTokens != subagentUsageReport.OutputTokens || u.TotalTokens != subagentUsageReport.TotalTokens {
		t.Errorf("session tokens = %d/%d/%d, want subagent tokens %d/%d/%d", u.InputTokens, u.OutputTokens, u.TotalTokens, subagentUsageReport.InputTokens, subagentUsageReport.OutputTokens, subagentUsageReport.TotalTokens)
	}
	if u.RequestBytes < subagentUsageReport.RequestBytes || u.ResponseBytes < subagentUsageReport.ResponseBytes {
		t.Errorf("session bytes = %d/%d, want at least subagent bytes %d/%d", u.RequestBytes, u.ResponseBytes, subagentUsageReport.RequestBytes, subagentUsageReport.ResponseBytes)
	}
	if u.DurationMs != subagentUsageReport.DurationMs {
		t.Errorf("session duration_ms = %d, want %d", u.DurationMs, subagentUsageReport.DurationMs)
	}
	if !u.CostKnown || u.Cost != subagentUsageReport.Cost || u.Currency != subagentUsageReport.Currency {
		t.Errorf("session cost = %v (known=%v %s), want %v USD", u.Cost, u.CostKnown, u.Currency, subagentUsageReport.Cost)
	}
	if cumulative := agent.Usage(); cumulative.InputTokens != subagentUsageReport.InputTokens || cumulative.Cost != subagentUsageReport.Cost {
		t.Errorf("cumulative agent usage = %+v, want subagent usage included", cumulative)
	}
	// The subagent usage is counted once: a second run without subagents must
	// not re-add the previous report.
	fc.responses = append(fc.responses, &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "second"}}})
	second, err := agent.Run(context.Background(), "again", nil)
	if err != nil || second.Text != "second" {
		t.Fatalf("second Run = %q err=%v", second.Text, err)
	}
	if second.Usage.InputTokens != 0 || second.Usage.Cost != 0 {
		t.Errorf("second run usage = %+v, want no leftover subagent usage", second.Usage)
	}
}

// TestRun_SubagentUsageEnforcesSessionLimits checks that subagent usage is
// held against the parent session token and cost limits (BUG 0037).
func TestRun_SubagentUsageEnforcesSessionLimits(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name  string
		opts  Options
		want  string
		usage Usage
	}{
		{
			name:  "token limit",
			opts:  Options{SessionMaxTokens: 100},
			want:  "session token limit exceeded",
			usage: Usage{InputTokens: 100, OutputTokens: 50, TotalTokens: 150},
		},
		{
			name:  "cost limit",
			opts:  Options{SessionMaxCost: 0.1},
			want:  "session cost limit exceeded",
			usage: Usage{Cost: 0.25, CostKnown: true, Currency: "USD"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fc := &fakeClient{responses: []*llm.Response{
				{Content: []llm.ContentBlock{{Type: "tool_use", ID: "a1", Name: "agent", Input: json.RawMessage(`{"prompt":"work"}`)}}},
				{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
			}}
			opts := tc.opts
			opts.WorkDir, opts.Model, opts.Mode, opts.Client = dir, "parent/model", PermissionFullAccess, fc
			opts.Subagents = reportUsageRunner(t, tc.usage)
			_, err := Run(context.Background(), opts, "go")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run error = %v, want %q", err, tc.want)
			}
		})
	}
}

// EOF: "subagent_test.go"
