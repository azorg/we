// File: "subagent_runner_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azorg/we/internal/agent"
	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	welog "github.com/azorg/we/internal/log"
	"github.com/azorg/we/pkg/redact"
)

func TestSubagentRunnerBudgetsDepthAndLogs(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	slow := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slow {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"sub done"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"mock": {API: "openai-completions", BaseURL: srv.URL + "/v1", Models: map[string]config.Model{"m1": {}}},
	}
	cfg.DefaultModel = "mock/m1"
	cfg.SubagentMaxDepth = 1
	roles := []agent.Role{{Name: "helper", MaxDurationSeconds: 5}}
	var logBuf bytes.Buffer
	logger := welog.New("debug", &logBuf)
	auditDir := t.TempDir()
	rec, err := audit.Open(auditDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rec.Close() }()
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, nil, roles, true, true, logger, rec)
	res, err := runner(context.Background(), core.SubagentRequest{Role: "helper", Prompt: "SECRET-PROMPT", ParentModel: "mock/m1"})
	if err != nil || res != "sub done" {
		t.Fatalf("subagent = %q err=%v", res, err)
	}
	logs := logBuf.String()
	for _, want := range []string{"subagent start", "subagent finish", "role=helper", "model=mock/m1"} {
		if !strings.Contains(logs, want) {
			t.Errorf("subagent logs missing %q: %q", want, logs)
		}
	}
	if strings.Contains(logs, "SECRET-PROMPT") {
		t.Errorf("subagent logs leaked prompt: %q", logs)
	}
	entries, _ := audit.Read(auditDir)
	if len(entries) < 2 {
		t.Errorf("subagent audit entries = %+v", entries)
	} else {
		foundStart, foundFinish := false, false
		for _, e := range entries {
			if e.Kind == "subagent" && e.Actor == "helper" && e.Code == "start" {
				foundStart = true
			}
			if e.Kind == "subagent" && e.Actor == "helper" && e.Code == "finish" {
				foundFinish = true
			}
		}
		if !foundStart || !foundFinish {
			t.Errorf("subagent audit entries missing start/finish: %+v", entries)
		}
	}
	// Recursion limit: at depth >= max-depth the runner refuses nested calls.
	deep := context.WithValue(context.Background(), subagentDepthKey{}, 1)
	if _, err := runner(deep, core.SubagentRequest{Role: "helper", Prompt: "x", ParentModel: "mock/m1"}); err == nil || !strings.Contains(err.Error(), "recursion limit") {
		t.Errorf("recursion limit error = %v", err)
	}
	// Per-role wall-clock budget cancels the subagent.
	slow = true
	roles = []agent.Role{{Name: "slow", MaxDurationSeconds: 1}}
	runner = makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, nil, roles, true, true, nil, nil)
	if _, err := runner(context.Background(), core.SubagentRequest{Role: "slow", Prompt: "x", ParentModel: "mock/m1"}); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("timeout error = %v", err)
	}
}

func TestSubagentRunnerInheritsBareParentModel(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	var mu sync.Mutex
	gotModel := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		gotModel = body.Model
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"sub done"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"mock":   {API: "openai-completions", BaseURL: srv.URL + "/v1", Models: map[string]config.Model{"m1": {}}},
		"second": {API: "openai-completions", BaseURL: srv.URL + "/v1", Models: map[string]config.Model{"m2": {}}},
	}
	cfg.DefaultModel = "last"
	cfg.LastModel = "second/m2"
	cfg.SubagentMaxDepth = 1
	roles := []agent.Role{{Name: "helper"}}
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, nil, roles, true, true, nil, nil)
	// core.Run passes the bare core.Options.Model identifier as ParentModel.
	res, err := runner(context.Background(), core.SubagentRequest{Role: "helper", Prompt: "x", ParentModel: "m1"})
	if err != nil || res != "sub done" {
		t.Fatalf("subagent = %q err=%v", res, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if gotModel != "m1" {
		t.Errorf("subagent model = %q, want m1 (parent model inherited)", gotModel)
	}
	if _, err := runner(context.Background(), core.SubagentRequest{Role: "helper", Prompt: "x", ParentModel: "ghost"}); err == nil {
		t.Error("unknown bare parent model must fail instead of falling back to the default model")
	}
}

// TestSubagentRunnerReportsUsage checks that the subagent runner reports the
// subagent's own token/byte/duration usage through SubagentRequest.ReportUsage
// so the parent session accounts for it (BUG 0037).
func TestSubagentRunnerReportsUsage(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"sub done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}}`))
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"mock": {API: "openai-completions", BaseURL: srv.URL + "/v1", Models: map[string]config.Model{"m1": {}}},
	}
	cfg.DefaultModel = "mock/m1"
	cfg.SubagentMaxDepth = 1
	roles := []agent.Role{{Name: "helper"}}
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, nil, roles, true, true, nil, nil)
	reported := 0
	var got core.Usage
	res, err := runner(context.Background(), core.SubagentRequest{
		Role: "helper", Prompt: "x", ParentModel: "mock/m1",
		ReportUsage: func(u core.Usage) { reported++; got = u },
	})
	if err != nil || res != "sub done" {
		t.Fatalf("subagent = %q err=%v", res, err)
	}
	if reported != 1 {
		t.Fatalf("usage reports = %d, want 1", reported)
	}
	if got.InputTokens != 11 || got.OutputTokens != 7 || got.TotalTokens != 18 {
		t.Errorf("reported tokens = %d/%d/%d, want 11/7/18", got.InputTokens, got.OutputTokens, got.TotalTokens)
	}
	if got.RequestBytes <= 0 || got.ResponseBytes <= 0 {
		t.Errorf("reported bytes = %d/%d, want > 0", got.RequestBytes, got.ResponseBytes)
	}
}

// TestSubagentRunnerReportsPricedUsage checks that a subagent running on a
// model with a configured tariff reports cost/energy in the same units as the
// main agent (REQ-AGENT-004: cost of the subagent is part of session usage).
func TestSubagentRunnerReportsPricedUsage(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"sub done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}}`))
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"mock": {API: "openai-completions", BaseURL: srv.URL + "/v1", Models: map[string]config.Model{
			"m1": {InputCost: 1.0, OutputCost: 2.0, Currency: "USD"},
		}},
	}
	cfg.DefaultModel = "mock/m1"
	cfg.SubagentMaxDepth = 1
	roles := []agent.Role{{Name: "helper"}}
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, nil, roles, true, true, nil, nil)
	var got core.Usage
	if _, err := runner(context.Background(), core.SubagentRequest{
		Role: "helper", Prompt: "x", ParentModel: "mock/m1",
		ReportUsage: func(u core.Usage) { got = u },
	}); err != nil {
		t.Fatalf("subagent error: %v", err)
	}
	// (11 input tokens * $1.0 + 7 output tokens * $2.0) / 1e6 = $0.000025.
	const wantCost = 0.000025
	if !got.CostKnown || got.Currency != "USD" {
		t.Fatalf("reported cost known=%v currency=%q, want known USD", got.CostKnown, got.Currency)
	}
	if diff := got.Cost - wantCost; diff > 1e-12 || diff < -1e-12 {
		t.Errorf("reported cost = %.9f, want %.9f", got.Cost, wantCost)
	}
}

// TestSubagentRunnerEmitsEvents checks that the subagent runner reports the
// subagent lifecycle and transcript events through SubagentRequest.Emit so a
// frontend can observe subagents (REQ-AGENT-005, ADR-0026).
func TestSubagentRunnerEmitsEvents(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"sub done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}}`))
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"mock": {API: "openai-completions", BaseURL: srv.URL + "/v1", Models: map[string]config.Model{"m1": {}}},
	}
	cfg.DefaultModel = "mock/m1"
	cfg.SubagentMaxDepth = 1
	roles := []agent.Role{{Name: "helper"}}
	red := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask})
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, red, nil, roles, true, true, nil, nil)
	var events []core.Event
	rawPrompt := "check alice@example.com"
	if _, err := runner(context.Background(), core.SubagentRequest{
		Role: "helper", Prompt: rawPrompt, ParentModel: "mock/m1", ID: "s1",
		Emit: func(ev core.Event) { events = append(events, ev) },
	}); err != nil {
		t.Fatalf("subagent error: %v", err)
	}
	if len(events) == 0 {
		t.Fatal("subagent emitted no events")
	}
	var start, end *core.SubagentInfo
	startAt, endAt, turnEnds := -1, -1, 0
	for i, ev := range events {
		if ev.AgentID != "s1" || ev.AgentRole != "helper" {
			t.Errorf("event %s identity = %q/%q, want s1/helper", ev.Type, ev.AgentID, ev.AgentRole)
		}
		switch ev.Type {
		case core.EventSubagentStart:
			start, startAt = ev.Subagent, i
		case core.EventSubagentEnd:
			end, endAt = ev.Subagent, i
		case core.EventTurnEnd:
			turnEnds++
		}
	}
	if start == nil || end == nil {
		t.Fatalf("missing lifecycle events: start=%v end=%v", start, end)
	}
	if startAt != 0 || endAt != len(events)-1 {
		t.Errorf("lifecycle events at %d/%d, want first/last of %d", startAt, endAt, len(events))
	}
	if turnEnds == 0 {
		t.Errorf("no transcript events tagged with the subagent identity: %+v", events)
	}
	if start.ID != "s1" || start.ParentID != "" || start.Role != "helper" || start.Prompt == rawPrompt ||
		start.Prompt == "" || strings.Contains(start.Prompt, "alice@example.com") || start.Model != "mock/m1" {
		t.Errorf("subagent_start = %+v, want redacted prompt task", start)
	}
	if start.Status != "running" || start.Depth != 1 || start.Step != 0 || start.MaxSteps <= 0 {
		t.Errorf("subagent_start state = %+v, want running/depth 1/step 0/max-steps > 0", start)
	}
	if end.ID != "s1" || end.Status != "done" || end.Depth != 1 || end.MaxSteps <= 0 {
		t.Errorf("subagent_end = %+v, want done at depth 1", end)
	}
	if end.Step < 1 {
		t.Errorf("subagent_end step = %d, want >= 1", end.Step)
	}
	if end.Usage.InputTokens != 11 || end.Usage.OutputTokens != 7 {
		t.Errorf("subagent_end usage = %+v, want 11/7 tokens", end.Usage)
	}
	// Without an event sink the runner stays silent and must not panic.
	if _, err := runner(context.Background(), core.SubagentRequest{
		Role: "helper", Prompt: "x", ParentModel: "mock/m1", ID: "s2",
	}); err != nil {
		t.Fatalf("subagent without event sink error: %v", err)
	}
}

// TestSubagentRunnerEmitsEventStatus checks the subagent_end status for a
// failed and for an aborted subagent run (REQ-AGENT-005: running, done,
// error, timeout, aborted).
func TestSubagentRunnerEmitsEventStatus(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"mock": {API: "openai-completions", BaseURL: srv.URL + "/v1", Models: map[string]config.Model{"m1": {}}},
	}
	cfg.DefaultModel = "mock/m1"
	cfg.SubagentMaxDepth = 1
	roles := []agent.Role{{Name: "helper"}}
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, nil, roles, true, true, nil, nil)
	cases := []struct {
		name string
		ctx  func() context.Context
		want string
	}{
		{
			name: "provider error",
			ctx:  func() context.Context { return context.Background() },
			want: "error",
		},
		{
			name: "canceled",
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
			want: "aborted",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var events []core.Event
			_, err := runner(tc.ctx(), core.SubagentRequest{
				Role: "helper", Prompt: "x", ParentModel: "mock/m1", ID: "s1",
				Emit: func(ev core.Event) { events = append(events, ev) },
			})
			if err == nil {
				t.Fatal("subagent error = nil, want failure")
			}
			var end *core.SubagentInfo
			for _, ev := range events {
				if ev.Type == core.EventSubagentEnd {
					end = ev.Subagent
				}
			}
			if end == nil {
				t.Fatalf("no subagent_end event: %+v", events)
			}
			if end.Status != tc.want {
				t.Errorf("subagent_end status = %q, want %q", end.Status, tc.want)
			}
			if end.ID != "s1" || end.Role != "helper" {
				t.Errorf("subagent_end = %+v", end)
			}
		})
	}
}

// TestSubagentRunnerEmitsNestedEvents checks that events of a nested subagent
// reach the parent stream under "<parent id>.<N>" with its own parent link
// (REQ-AGENT-005, ADR-0026 §3.1).
func TestSubagentRunnerEmitsNestedEvents(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch atomic.AddInt32(&calls, 1) {
		case 1:
			// The top-level subagent asks for a nested subagent.
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"c1","type":"function","function":{"name":"agent","arguments":"{\"prompt\":\"nested\",\"role\":\"helper\"}"}}]},"finish_reason":"tool_calls"}]}`))
		case 2:
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"nested done"},"finish_reason":"stop"}]}`))
		default:
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"sub done"},"finish_reason":"stop"}]}`))
		}
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"mock": {API: "openai-completions", BaseURL: srv.URL + "/v1", Models: map[string]config.Model{"m1": {}}},
	}
	cfg.DefaultModel = "mock/m1"
	cfg.SubagentMaxDepth = 2
	roles := []agent.Role{{Name: "helper"}}
	runner := makeSubagentRunner(cfg, ws, core.PermissionFullAccess, nil, nil, nil, roles, true, true, nil, nil)
	var events []core.Event
	res, err := runner(context.Background(), core.SubagentRequest{
		Role: "helper", Prompt: "x", ParentModel: "mock/m1", ID: "s1",
		Emit: func(ev core.Event) { events = append(events, ev) },
	})
	if err != nil || res != "sub done" {
		t.Fatalf("subagent = %q err=%v", res, err)
	}
	var nestedStart, nestedEnd *core.SubagentInfo
	nestedTagged := 0
	for _, ev := range events {
		switch {
		case ev.Type == core.EventSubagentStart && ev.AgentID == "s1.1":
			nestedStart = ev.Subagent
		case ev.Type == core.EventSubagentEnd && ev.AgentID == "s1.1":
			nestedEnd = ev.Subagent
		case ev.AgentID == "s1.1":
			nestedTagged++
		}
	}
	if nestedStart == nil || nestedEnd == nil {
		t.Fatalf("no nested lifecycle events: %+v", events)
	}
	if nestedStart.ID != "s1.1" || nestedStart.ParentID != "s1" || nestedStart.Depth != 2 || nestedStart.Role != "helper" {
		t.Errorf("nested subagent_start = %+v", nestedStart)
	}
	if nestedEnd.Status != "done" {
		t.Errorf("nested subagent_end status = %q, want done", nestedEnd.Status)
	}
	if nestedTagged == 0 {
		t.Errorf("no nested transcript events tagged s1.1: %+v", events)
	}
}

// EOF: "subagent_runner_test.go"
