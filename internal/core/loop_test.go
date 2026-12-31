// File: "loop_test.go"

package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/tools"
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

// erroredClient answers scripted requests and returns scripted errors by
// request index (used for finalization failure regressions).
type erroredClient struct {
	responses []*llm.Response
	errs      map[int]error
	reqs      []llm.Request
}

func (c *erroredClient) Messages(_ context.Context, req llm.Request) (*llm.Response, error) {
	c.reqs = append(c.reqs, req)
	i := len(c.reqs) - 1
	if err := c.errs[i]; err != nil {
		return nil, err
	}
	if i < len(c.responses) {
		return c.responses[i], nil
	}
	return nil, context.Canceled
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

func TestRun_StepCheckpointContinuesWithoutFinalization(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "read", Input: json.RawMessage(`{"path":"missing"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "final summary"}}},
	}}
	var checkpoints []Event
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", MaxSteps: 1, Client: fc,
		OnEvent: func(ev Event) {
			if ev.Type == EventStepCheckpoint {
				checkpoints = append(checkpoints, ev)
			}
		},
	}, "loop")
	if err != nil {
		t.Fatalf("Run error = %v, want completed checkpoint continuation", err)
	}
	if res.Text != "final summary" {
		t.Errorf("final text = %q, want final summary", res.Text)
	}
	if len(fc.reqs) != 2 {
		t.Fatalf("provider requests = %d, want 2 (tool step + continued window)", len(fc.reqs))
	}
	if len(fc.reqs[1].Tools) == 0 {
		t.Errorf("continued window exposed no tools")
	}
	if strings.Contains(fc.reqs[1].System, "budget is exhausted") {
		t.Errorf("continued window unexpectedly used finalization instruction")
	}
	if len(checkpoints) != 1 || checkpoints[0].Window != 2 || checkpoints[0].Step != 1 || checkpoints[0].MaxSteps != 1 {
		t.Errorf("step_checkpoint events = %+v, want one window=2 step=1 max_steps=1", checkpoints)
	}
	if res.Outcome.Reason != FinishCompleted || res.Outcome.Windows != 2 || res.Outcome.Steps != 2 || res.Outcome.ToolCalls != 1 {
		t.Errorf("outcome = %+v, want completed windows=2 steps=2 tool_calls=1", res.Outcome)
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
		t.Fatalf("err = %v, want completed checkpoint continuation", err)
	}
	if res.Usage.TotalTokens != 22 || res.Usage.InputTokens != 16 || res.Usage.OutputTokens != 6 {
		t.Errorf("usage = %+v, want 16/6/22", res.Usage)
	}
	if len(res.Messages) != 4 {
		t.Errorf("messages = %d, want 4", len(res.Messages))
	}
	if res.Outcome.Reason != FinishCompleted || res.Outcome.Windows != 2 {
		t.Errorf("outcome = %+v, want completed windows=2", res.Outcome)
	}
}

func TestRun_MaxStepsCheckpointAutoContinuesProductiveTask(t *testing.T) {
	dir := t.TempDir()
	var responses []*llm.Response
	for i := 0; i < 5; i++ {
		responses = append(responses, &llm.Response{Content: []llm.ContentBlock{{
			Type: "tool_use", ID: fmt.Sprintf("call_%d", i), Name: "ls",
			Input: json.RawMessage(fmt.Sprintf(`{"path":"dir%d"}`, i)),
		}}})
	}
	responses = append(responses, &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}})
	fc := &fakeClient{responses: responses}
	var checkpoints int
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: 2, Client: fc,
		OnEvent: func(ev Event) {
			if ev.Type == EventStepCheckpoint {
				checkpoints++
			}
		},
	}, "loop")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v, want done", res.Text, err)
	}
	if len(fc.reqs) != 6 {
		t.Fatalf("provider requests = %d, want 6 (5 tool steps + final text)", len(fc.reqs))
	}
	if checkpoints != 2 {
		t.Errorf("checkpoints = %d, want 2", checkpoints)
	}
	if res.Outcome.Reason != FinishCompleted || res.Outcome.Windows != 3 || res.Outcome.Steps != 6 || res.Outcome.ToolCalls != 5 {
		t.Errorf("outcome = %+v, want completed windows=3 steps=6 tool_calls=5", res.Outcome)
	}
}

func TestRun_RepeatedIdenticalToolCallsTriggerProgressGuard(t *testing.T) {
	dir := t.TempDir()
	const maxSteps = 10
	responses := make([]*llm.Response, 0, maxSteps+1)
	for i := 0; i <= maxSteps; i++ {
		responses = append(responses, &llm.Response{
			Content: []llm.ContentBlock{{
				Type: "tool_use", ID: fmt.Sprintf("call_%d", i), Name: "ls",
				Input: json.RawMessage(`{"path":"."}`),
			}},
			Usage: map[string]any{"input_tokens": 3, "output_tokens": 1, "total_tokens": 4},
		})
	}
	fc := &fakeClient{responses: responses}
	var fallbacks []map[string]any
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: maxSteps, Client: fc,
		ExtensionEvent: func(name string, payload map[string]any) {
			if name == "finalization_fallback" {
				fallbacks = append(fallbacks, payload)
			}
		},
	}, "loop")
	if err != nil {
		t.Fatalf("err = %v, want explicit stall status (no execution error)", err)
	}
	if len(fc.reqs) != progressStallRepeatLimit {
		t.Fatalf("provider requests = %d, want %d (progress guard stops before max-steps=%d)", len(fc.reqs), progressStallRepeatLimit, maxSteps)
	}
	for _, want := range []string{"Stopped early", "progress stall", "ls", "continue"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("stall status = %q, want substring %q", res.Text, want)
		}
	}
	if res.Usage.TotalTokens != progressStallRepeatLimit*4 {
		t.Errorf("usage total tokens = %d, want %d", res.Usage.TotalTokens, progressStallRepeatLimit*4)
	}
	if want := progressStallRepeatLimit*2 + 2; len(res.Messages) != want {
		t.Errorf("messages = %d, want %d (partial tool history plus stall status)", len(res.Messages), want)
	}
	if last := res.Messages[len(res.Messages)-1]; last.Role != "assistant" {
		t.Errorf("last message role = %q, want assistant stall status", last.Role)
	}
	if len(fallbacks) != 1 || fallbacks[0]["reason"] != finalizationReasonProgressStall {
		t.Errorf("finalization_fallback payloads = %+v, want one progress_stall", fallbacks)
	}
	if res.Outcome.Reason != FinishProgressStall || res.Outcome.Windows != 1 || res.Outcome.ToolCalls != progressStallRepeatLimit {
		t.Errorf("outcome = %+v, want progress_stall windows=1 tool_calls=%d", res.Outcome, progressStallRepeatLimit)
	}
}

func TestRun_RepeatedToolCallsWithChangingResultsDoNotStall(t *testing.T) {
	dir := t.TempDir()
	var calls int32
	reg := tools.NewRegistry()
	reg.Register(tools.Tool{
		Name: "poll", Description: "returns a fresh value on each call",
		Schema: map[string]any{"type": "object"},
		Handler: func(context.Context, string, json.RawMessage, tools.Policy) (tools.Result, error) {
			return tools.Result{Output: fmt.Sprintf("value-%d", atomic.AddInt32(&calls, 1))}, nil
		},
	})
	const toolSteps = 5
	fc := &fakeClient{}
	for i := 0; i < toolSteps; i++ {
		fc.responses = append(fc.responses, &llm.Response{Content: []llm.ContentBlock{{
			Type: "tool_use", ID: fmt.Sprintf("call_%d", i), Name: "poll", Input: json.RawMessage(`{}`),
		}}})
	}
	fc.responses = append(fc.responses, &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}})
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: 10, Client: fc, Registry: reg,
	}, "poll")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v, want done without a false stall", res.Text, err)
	}
	if len(fc.reqs) != toolSteps+1 {
		t.Errorf("provider requests = %d, want %d (identical calls with changing results are legitimate)", len(fc.reqs), toolSteps+1)
	}
}

func TestRun_ProviderErrorOutcome(t *testing.T) {
	dir := t.TempDir()
	client := &erroredClient{
		responses: []*llm.Response{
			{Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "ls", Input: json.RawMessage(`{"path":"."}`)}}},
		},
		errs: map[int]error{1: errors.New("provider unavailable")},
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: 1, Client: client,
	}, "loop")
	if err == nil || !strings.Contains(err.Error(), "provider unavailable") {
		t.Fatalf("err = %v, want provider unavailable", err)
	}
	if len(client.reqs) != 2 || len(client.reqs[1].Tools) == 0 {
		t.Fatalf("requests = %d, second tools = %d, want 2 requests with tools in continued window", len(client.reqs), len(client.reqs[1].Tools))
	}
	if res.Outcome.Reason != FinishProviderError || !strings.Contains(res.Outcome.Error, "provider unavailable") {
		t.Errorf("outcome = %+v, want provider_error with masked cause", res.Outcome)
	}
	if res.Outcome.Windows != 2 || res.Outcome.Steps != 2 || res.Outcome.ToolCalls != 1 {
		t.Errorf("outcome counters = %+v, want windows=2 steps=2 tool_calls=1", res.Outcome)
	}
	if len(res.Messages) != 3 || res.Messages[2].Role != "user" {
		t.Errorf("messages = %d, want user, tool_use, tool_result (no synthetic fallback)", len(res.Messages))
	}
}

func TestRun_StepCheckpointSurvivesManyProductiveSteps(t *testing.T) {
	dir := t.TempDir()
	var calls int32
	reg := tools.NewRegistry()
	reg.Register(tools.Tool{
		Name: "poll", Description: "returns a fresh value on each call",
		Schema: map[string]any{"type": "object"},
		Handler: func(context.Context, string, json.RawMessage, tools.Policy) (tools.Result, error) {
			return tools.Result{Output: fmt.Sprintf("value-%d", atomic.AddInt32(&calls, 1))}, nil
		},
	})
	const toolSteps = 250
	fc := &fakeClient{}
	for i := 0; i < toolSteps; i++ {
		fc.responses = append(fc.responses, &llm.Response{Content: []llm.ContentBlock{{
			Type: "tool_use", ID: fmt.Sprintf("call_%d", i), Name: "poll", Input: json.RawMessage(`{}`),
		}}})
	}
	fc.responses = append(fc.responses, &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}})
	var checkpoints int
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: 100, Client: fc, Registry: reg,
		OnEvent: func(ev Event) {
			if ev.Type == EventStepCheckpoint {
				checkpoints++
			}
		},
	}, "long productive task")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v, want done without stopping at max-steps", res.Text, err)
	}
	if len(fc.reqs) != toolSteps+1 {
		t.Errorf("requests = %d, want %d", len(fc.reqs), toolSteps+1)
	}
	if checkpoints != 2 {
		t.Errorf("checkpoints = %d, want 2 (at 100 and 200 productive steps)", checkpoints)
	}
	if res.Outcome.Reason != FinishCompleted || res.Outcome.Steps != toolSteps+1 ||
		res.Outcome.ToolCalls != toolSteps || res.Outcome.Windows != 3 {
		t.Errorf("outcome = %+v, want completed steps=%d tool_calls=%d windows=3", res.Outcome, toolSteps+1, toolSteps)
	}
}

func TestRun_UserAbortedOutcome(t *testing.T) {
	dir := t.TempDir()
	client := &erroredClient{errs: map[int]error{0: context.Canceled}}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "m1", Client: client}, "loop")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if res.Outcome.Reason != FinishUserAborted {
		t.Errorf("outcome = %+v, want user_aborted", res.Outcome)
	}
}

func TestRun_ParallelSubagentRepeatedBatchTriggersProgressGuard(t *testing.T) {
	dir := t.TempDir()
	const maxSteps = 8
	responses := make([]*llm.Response, 0, maxSteps+1)
	for i := 0; i <= maxSteps; i++ {
		responses = append(responses, &llm.Response{Content: []llm.ContentBlock{
			{Type: "tool_use", ID: fmt.Sprintf("a%d", i), Name: "agent", Input: json.RawMessage(`{"prompt":"one"}`)},
			{Type: "tool_use", ID: fmt.Sprintf("b%d", i), Name: "agent", Input: json.RawMessage(`{"prompt":"two"}`)},
		}})
	}
	fc := &fakeClient{responses: responses}
	runner := func(_ context.Context, req SubagentRequest) (string, error) {
		return "res:" + req.Prompt, nil
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "parent/m", Mode: PermissionFullAccess, MaxSteps: maxSteps,
		Client: fc, Subagents: runner, MaxParallelSubagents: 2,
	}, "go")
	if err != nil {
		t.Fatalf("err = %v, want stall status", err)
	}
	if len(fc.reqs) != progressStallRepeatLimit {
		t.Fatalf("provider requests = %d, want %d (parallel batch guard)", len(fc.reqs), progressStallRepeatLimit)
	}
	if !strings.Contains(res.Text, "progress stall") || !strings.Contains(res.Text, "agent") {
		t.Errorf("stall status = %q, want progress stall for agent tool", res.Text)
	}
	if want := progressStallRepeatLimit*2 + 2; len(res.Messages) != want {
		t.Errorf("messages = %d, want %d", len(res.Messages), want)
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

func TestRun_ThinkingOnlyResponseRecoversViaBoundedRetry(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{
			Content:    []llm.ContentBlock{{Type: "thinking", Thinking: "final answer hidden in reasoning"}},
			StopReason: "end_turn",
			Usage:      map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
		},
		{
			Content:    []llm.ContentBlock{{Type: "text", Text: "visible final answer"}},
			StopReason: "end_turn",
			Usage:      map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
		},
	}}
	var turns []Event
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionChat, Client: fc,
		OnEvent: func(ev Event) {
			if ev.Type == EventTurnEnd {
				turns = append(turns, ev)
			}
		},
	}, "question")
	if err != nil {
		t.Fatalf("Run error = %v, want bounded thinking-only recovery", err)
	}
	if res.Text != "visible final answer" {
		t.Errorf("final text = %q, want visible final answer", res.Text)
	}
	if len(fc.reqs) != 2 {
		t.Fatalf("provider requests = %d, want 2", len(fc.reqs))
	}
	if res.Outcome.Reason != FinishCompleted || res.Outcome.Steps != 2 {
		t.Errorf("outcome = %+v, want completed steps=2", res.Outcome)
	}
	msgs := fc.reqs[1].Messages
	if len(msgs) < 3 {
		t.Fatalf("retry request messages = %d, want thinking-only turn + retry prompt: %+v", len(msgs), msgs)
	}
	last := msgs[len(msgs)-1]
	if last.Role != "user" || last.Content != thinkingOnlyRetryPrompt {
		t.Errorf("retry prompt = role %q content %#v, want user %q", last.Role, last.Content, thinkingOnlyRetryPrompt)
	}
	if len(turns) != 1 || !turns[0].Final || turns[0].Delta != "visible final answer" {
		t.Errorf("turn_end events = %+v, want one final visible answer", turns)
	}
}

func TestRun_ThinkingOnlyResponseExhaustsBoundedRetry(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{}
	for i := 0; i <= maxThinkingOnlyRetries; i++ {
		fc.responses = append(fc.responses, &llm.Response{
			Content:    []llm.ContentBlock{{Type: "thinking", Thinking: fmt.Sprintf("reasoning attempt %d", i+1)}},
			StopReason: "end_turn",
		})
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionChat, Client: fc,
	}, "question")
	if err == nil || !strings.Contains(err.Error(), "model returned no text content") {
		t.Fatalf("err = %v, want explicit no-text-content protocol error", err)
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%d thinking-only attempts", maxThinkingOnlyRetries+1)) {
		t.Errorf("err = %v, want thinking-only attempt count", err)
	}
	if len(fc.reqs) != maxThinkingOnlyRetries+1 {
		t.Errorf("provider requests = %d, want %d", len(fc.reqs), maxThinkingOnlyRetries+1)
	}
	if res.Outcome.Reason != FinishProtocolError {
		t.Errorf("outcome = %+v, want protocol_error", res.Outcome)
	}
}

func TestRun_TrulyEmptyResponseStillFailsImmediately(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{{StopReason: "end_turn"}}}
	_, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionChat, Client: fc,
	}, "question")
	if err == nil || !strings.Contains(err.Error(), "model returned no text content") {
		t.Fatalf("err = %v, want no-text-content error", err)
	}
	if len(fc.reqs) != 1 {
		t.Errorf("provider requests = %d, want 1 (empty response without thinking is not retried)", len(fc.reqs))
	}
}

func TestRun_MaxTokensPartialTextContinuesInSameRun(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{
			Content:    []llm.ContentBlock{{Type: "text", Text: "first half "}},
			StopReason: "max_tokens",
			Usage:      map[string]any{"input_tokens": 50, "output_tokens": 2048, "total_tokens": 2098},
		},
		{
			Content: []llm.ContentBlock{{Type: "text", Text: "second half"}},
			Usage:   map[string]any{"input_tokens": 60, "output_tokens": 20, "total_tokens": 80},
		},
	}}
	var events []Event
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", MaxTokens: 2048, Mode: PermissionChat, Client: fc,
		OnEvent: func(ev Event) { events = append(events, ev) },
	}, "answer")
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if res.Text != "first half second half" {
		t.Errorf("result text = %q, want combined continuation", res.Text)
	}
	if len(fc.reqs) != 2 {
		t.Fatalf("provider requests = %d, want 2", len(fc.reqs))
	}
	if len(fc.reqs[1].Tools) != 0 {
		t.Errorf("continuation request exposed tools: %d", len(fc.reqs[1].Tools))
	}
	msgs := fc.reqs[1].Messages
	if len(msgs) != 3 || msgs[1].Role != "assistant" || msgs[2].Role != "user" {
		t.Fatalf("continuation messages = %+v, want user, assistant partial, continuation prompt", msgs)
	}
	partial, ok := msgs[1].Content.([]llm.ContentBlock)
	if !ok || len(partial) != 1 || partial[0].Text != "first half " {
		t.Errorf("partial assistant message = %+v", msgs[1].Content)
	}
	cont, _ := msgs[2].Content.(string)
	if !strings.Contains(cont, "truncated") || !strings.Contains(cont, "Continue") {
		t.Errorf("continuation prompt = %q", cont)
	}
	if res.Usage.TotalTokens != 2178 {
		t.Errorf("usage total = %d, want 2178", res.Usage.TotalTokens)
	}
	turnEnds := 0
	for _, ev := range events {
		if ev.Type == EventTurnEnd {
			turnEnds++
			if ev.Delta != "first half second half" {
				t.Errorf("turn_end delta = %q, want combined text", ev.Delta)
			}
		}
	}
	if turnEnds != 1 {
		t.Errorf("turn_end events = %d, want 1 combined turn", turnEnds)
	}
}

func TestRun_MaxTokensContinuationBudgetBounded(t *testing.T) {
	dir := t.TempDir()
	responses := make([]*llm.Response, 0, maxTruncatedContinuations+2)
	for i := 0; i < maxTruncatedContinuations+2; i++ {
		responses = append(responses, &llm.Response{
			Content:    []llm.ContentBlock{{Type: "text", Text: fmt.Sprintf("chunk%d ", i)}},
			StopReason: "max_tokens",
		})
	}
	fc := &fakeClient{responses: responses}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", MaxTokens: 100, Mode: PermissionChat, Client: fc,
	}, "answer")
	if err == nil || !strings.Contains(err.Error(), "max-tokens limit (100)") || !strings.Contains(err.Error(), "continuation limit") {
		t.Fatalf("err = %v, want bounded continuation error", err)
	}
	if len(fc.reqs) != maxTruncatedContinuations+1 {
		t.Errorf("provider requests = %d, want %d", len(fc.reqs), maxTruncatedContinuations+1)
	}
	if !strings.Contains(res.Text, "chunk0 ") || !strings.Contains(res.Text, fmt.Sprintf("chunk%d ", maxTruncatedContinuations)) {
		t.Errorf("partial text not preserved across bounded continuations: %q", res.Text)
	}
	if len(res.Messages) != 2*(maxTruncatedContinuations+1) {
		t.Errorf("messages = %d, want preserved user/assistant/continuation turns", len(res.Messages))
	}
	if last := res.Messages[len(res.Messages)-1]; last.Role != "assistant" {
		t.Errorf("last message role = %q, want assistant partial", last.Role)
	}
}

func TestRun_MaxTokensTruncatedToolCallReturnsToolErrorAndContinues(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{
			Content: []llm.ContentBlock{
				{Type: "text", Text: "writing file "},
				{Type: "tool_use", ID: "call_partial", Name: "write", Input: json.RawMessage(`{"path":"out.txt","content":"partial`)},
			},
			StopReason: "max_tokens",
		},
		{
			Content: []llm.ContentBlock{{Type: "tool_use", ID: "call_ok", Name: "write", Input: json.RawMessage(`{"path":"out.txt","content":"ok"}`)}},
		},
		{
			Content: []llm.ContentBlock{{Type: "text", Text: "done"}},
		},
	}}
	var events []Event
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", MaxTokens: 2048, Mode: PermissionFullAccess, Client: fc,
		OnEvent: func(ev Event) { events = append(events, ev) },
	}, "write file")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v, want done", res.Text, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "out.txt"))
	if err != nil || string(data) != "ok" {
		t.Errorf("written file = %q err=%v, want re-issued tool content", data, err)
	}
	if len(fc.reqs) != 3 {
		t.Fatalf("provider requests = %d, want 3", len(fc.reqs))
	}
	if len(fc.reqs[1].Tools) == 0 {
		t.Errorf("retry request exposed no tools; model cannot re-issue tool call")
	}
	msgs := fc.reqs[1].Messages
	if len(msgs) != 3 || msgs[1].Role != "assistant" || msgs[2].Role != "user" {
		t.Fatalf("retry messages = %+v, want user, assistant truncated, tool error", msgs)
	}
	blocks, ok := msgs[1].Content.([]llm.ContentBlock)
	if !ok || len(blocks) != 2 || blocks[1].Type != "tool_use" || blocks[1].ID != "call_partial" {
		t.Fatalf("replayed assistant message = %+v", msgs[1].Content)
	}
	if !json.Valid(blocks[1].Input) {
		t.Errorf("replayed truncated tool input is not valid JSON: %s", blocks[1].Input)
	}
	results, ok := msgs[2].Content.([]llm.ContentBlock)
	if !ok || len(results) != 1 || results[0].Type != "tool_result" || results[0].ToolUseID != "call_partial" || !results[0].IsError {
		t.Fatalf("truncated tool result = %+v", msgs[2].Content)
	}
	if !strings.Contains(results[0].Content, "output token limit") || !strings.Contains(results[0].Content, "Re-issue") {
		t.Errorf("truncated tool result content = %q", results[0].Content)
	}
	sawTruncatedError := false
	for _, ev := range events {
		if ev.Type == EventToolEnd && ev.Tool == "write" && ev.IsError {
			sawTruncatedError = true
		}
	}
	if !sawTruncatedError {
		t.Errorf("events missing truncated write error: %+v", events)
	}
}

func TestRun_MaxTokensTruncatedToolCallBudgetBounded(t *testing.T) {
	dir := t.TempDir()
	responses := make([]*llm.Response, 0, maxTruncatedContinuations+2)
	for i := 0; i < maxTruncatedContinuations+2; i++ {
		responses = append(responses, &llm.Response{
			Content: []llm.ContentBlock{{
				Type:  "tool_use",
				ID:    fmt.Sprintf("call_%d", i),
				Name:  "write",
				Input: json.RawMessage(`{"path":"out.txt","content":"partial`),
			}},
			StopReason: "max_tokens",
		})
	}
	fc := &fakeClient{responses: responses}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", MaxTokens: 100, Mode: PermissionFullAccess, Client: fc,
	}, "write file")
	if err == nil || !strings.Contains(err.Error(), "max-tokens limit (100)") || !strings.Contains(err.Error(), "continuation limit") {
		t.Fatalf("err = %v, want bounded continuation error", err)
	}
	if len(fc.reqs) != maxTruncatedContinuations+1 {
		t.Errorf("provider requests = %d, want %d", len(fc.reqs), maxTruncatedContinuations+1)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "out.txt")); !os.IsNotExist(statErr) {
		t.Errorf("truncated tool call was executed: stat err=%v", statErr)
	}
	if len(res.Messages) < 2 || res.Messages[len(res.Messages)-1].Role != "user" {
		t.Errorf("partial tool error history not preserved: %d messages", len(res.Messages))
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

func TestRun_AlternatingFailureClassTriggersProgressGuard(t *testing.T) {
	dir := t.TempDir()
	reg := tools.NewRegistry()
	reg.Register(tools.Tool{
		Name:        "probe",
		Description: "returns a deterministic guard failure for the target",
		Schema:      map[string]any{"type": "object"},
		Handler: func(_ context.Context, _ string, raw json.RawMessage, _ tools.Policy) (tools.Result, error) {
			var in struct {
				Target string `json:"target"`
			}
			_ = json.Unmarshal(raw, &in)
			return tools.Result{
				Output:  fmt.Sprintf("secret path: access to %s is denied", in.Target),
				IsError: true,
			}, nil
		},
	})
	const maxSteps = 20
	fc := &fakeClient{}
	for i := 0; i <= maxSteps; i++ {
		target := "one.key"
		if i%2 == 1 {
			target = "two.pem"
		}
		input, _ := json.Marshal(map[string]string{"target": target})
		fc.responses = append(fc.responses, &llm.Response{Content: []llm.ContentBlock{{
			Type: "tool_use", ID: fmt.Sprintf("call_%d", i), Name: "probe", Input: input,
		}}})
	}
	var fallbacks []map[string]any
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: maxSteps,
		Client: fc, Registry: reg,
		ExtensionEvent: func(name string, payload map[string]any) {
			if name == "finalization_fallback" {
				fallbacks = append(fallbacks, payload)
			}
		},
	}, "alternating failures")
	if err != nil {
		t.Fatalf("err = %v, want stall status", err)
	}
	if len(fc.reqs) != progressStallRepeatLimit {
		t.Fatalf("provider requests = %d, want %d (alternating failure guard)", len(fc.reqs), progressStallRepeatLimit)
	}
	for _, want := range []string{"Stopped early", "progress stall", "guard:path", "probe"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("stall status = %q, want substring %q", res.Text, want)
		}
	}
	if res.Outcome.Reason != FinishProgressStall || res.Outcome.ToolCalls != progressStallRepeatLimit {
		t.Errorf("outcome = %+v, want progress_stall tool_calls=%d", res.Outcome, progressStallRepeatLimit)
	}
	if len(fallbacks) != 1 || fallbacks[0]["reason"] != finalizationReasonProgressStall ||
		fallbacks[0]["failure_class"] != "guard:path" || fallbacks[0]["repeats"] != progressStallRepeatLimit {
		t.Errorf("finalization_fallback payloads = %+v, want one progress_stall guard:path", fallbacks)
	}
}

func TestRun_SuccessResetsFailureClassStreak(t *testing.T) {
	dir := t.TempDir()
	reg := tools.NewRegistry()
	reg.Register(tools.Tool{
		Name:        "probe",
		Description: "returns failure or success based on mode",
		Schema:      map[string]any{"type": "object"},
		Handler: func(_ context.Context, _ string, raw json.RawMessage, _ tools.Policy) (tools.Result, error) {
			var in struct {
				Mode string `json:"mode"`
			}
			_ = json.Unmarshal(raw, &in)
			if in.Mode == "ok" {
				return tools.Result{Output: "progress"}, nil
			}
			return tools.Result{Output: "secret path: access to one.key is denied", IsError: true}, nil
		},
	})
	fc := &fakeClient{}
	for i, mode := range []string{"fail", "fail", "ok", "fail", "fail"} {
		input, _ := json.Marshal(map[string]string{"mode": mode})
		fc.responses = append(fc.responses, &llm.Response{Content: []llm.ContentBlock{{
			Type: "tool_use", ID: fmt.Sprintf("call_%d", i), Name: "probe", Input: input,
		}}})
	}
	fc.responses = append(fc.responses, &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}})
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, MaxSteps: 10,
		Client: fc, Registry: reg,
	}, "failure class reset")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v, want done without a false stall", res.Text, err)
	}
	if len(fc.reqs) != 6 || res.Outcome.Reason != FinishCompleted || res.Outcome.ToolCalls != 5 {
		t.Errorf("requests=%d outcome=%+v, want 6 completed tool_calls=5", len(fc.reqs), res.Outcome)
	}
}

// EOF: "loop_test.go"
