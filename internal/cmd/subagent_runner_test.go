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
	"testing"
	"time"

	"github.com/azorg/we/internal/agent"
	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	welog "github.com/azorg/we/internal/log"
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
	defer rec.Close()
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, roles, true, true, logger, rec)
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
	runner = makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, roles, true, true, nil, nil)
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
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, roles, true, true, nil, nil)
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
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, roles, true, true, nil, nil)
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
	runner := makeSubagentRunner(cfg, ws, core.PermissionChat, nil, nil, roles, true, true, nil, nil)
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

// EOF: "subagent_runner_test.go"
