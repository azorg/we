// File: "parallel_subagent_test.go"

package core

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
)

func TestRun_ParallelSubagents(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{
			{Type: "tool_use", ID: "a1", Name: "agent", Input: json.RawMessage(`{"prompt":"one"}`)},
			{Type: "tool_use", ID: "a2", Name: "agent", Input: json.RawMessage(`{"prompt":"two"}`)},
		}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	var concurrent, maxSeen, started int32
	both := make(chan struct{})
	runner := func(_ context.Context, req SubagentRequest) (string, error) {
		n := atomic.AddInt32(&concurrent, 1)
		for {
			m := atomic.LoadInt32(&maxSeen)
			if n <= m || atomic.CompareAndSwapInt32(&maxSeen, m, n) {
				break
			}
		}
		if atomic.AddInt32(&started, 1) == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-time.After(2 * time.Second):
			atomic.AddInt32(&concurrent, -1)
			return "", errors.New("subagents did not run concurrently")
		}
		atomic.AddInt32(&concurrent, -1)
		return "res:" + req.Prompt, nil
	}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "parent/m", Mode: PermissionFullAccess, Client: fc, Subagents: runner, MaxParallelSubagents: 2}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if maxSeen < 2 {
		t.Errorf("max concurrent subagents = %d, want 2", maxSeen)
	}
	results := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)
	if len(results) != 2 || results[0].Content != "res:one" || results[1].Content != "res:two" {
		t.Errorf("parallel results order = %+v", results)
	}
}

// serialApprover records concurrent Approve calls to verify parallel batches
// serialize authorization before launching workers.
type serialApprover struct {
	active    int32
	maxActive int32
	calls     int32
	delay     time.Duration
}

func (a *serialApprover) Approve(_ context.Context, _ ApprovalRequest) (ApprovalDecision, error) {
	n := atomic.AddInt32(&a.active, 1)
	for {
		m := atomic.LoadInt32(&a.maxActive)
		if n <= m || atomic.CompareAndSwapInt32(&a.maxActive, m, n) {
			break
		}
	}
	time.Sleep(a.delay)
	atomic.AddInt32(&a.active, -1)
	atomic.AddInt32(&a.calls, 1)
	return ApprovalOnce, nil
}

func TestRun_ParallelSubagentsWithApprover(t *testing.T) {
	dir := t.TempDir()
	newClient := func() *fakeClient {
		return &fakeClient{responses: []*llm.Response{
			{Content: []llm.ContentBlock{
				{Type: "tool_use", ID: "a1", Name: "agent", Input: json.RawMessage(`{"prompt":"one"}`)},
				{Type: "tool_use", ID: "a2", Name: "agent", Input: json.RawMessage(`{"prompt":"two"}`)},
			}},
			{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
		}}
	}
	run := func(t *testing.T, mode PermissionMode, approver Approver) (map[string]string, int32, *serialApprover) {
		t.Helper()
		var concurrent, maxSeen int32
		var mu sync.Mutex
		ids := map[string]string{}
		runner := func(_ context.Context, req SubagentRequest) (string, error) {
			n := atomic.AddInt32(&concurrent, 1)
			for {
				m := atomic.LoadInt32(&maxSeen)
				if n <= m || atomic.CompareAndSwapInt32(&maxSeen, m, n) {
					break
				}
			}
			time.Sleep(80 * time.Millisecond)
			atomic.AddInt32(&concurrent, -1)
			mu.Lock()
			ids[req.Prompt] = req.ID
			mu.Unlock()
			if req.Emit != nil {
				req.Emit(Event{Type: EventTextDelta, Delta: req.Prompt, AgentRole: "helper"})
			}
			return "res:" + req.Prompt, nil
		}
		sa, _ := approver.(*serialApprover)
		res, err := Run(context.Background(), Options{
			WorkDir: dir, Model: "parent/m", Mode: mode, Client: newClient(), Subagents: runner,
			Approver: approver, MaxParallelSubagents: 2,
			SubagentEvents: func(Event) {},
		}, "go")
		if err != nil || res.Text != "done" {
			t.Fatalf("Run = %q err=%v", res.Text, err)
		}
		return ids, maxSeen, sa
	}

	// Full access needs no approval; a non-nil approver must not disable
	// parallelism, and ids are assigned in tool-call order before launch.
	neverCalled := &serialApprover{}
	ids, maxSeen, _ := run(t, PermissionFullAccess, neverCalled)
	if maxSeen < 2 {
		t.Errorf("full-access parallel max concurrent subagents = %d, want 2", maxSeen)
	}
	if atomic.LoadInt32(&neverCalled.calls) != 0 {
		t.Errorf("full-access approver called %d times, want 0", neverCalled.calls)
	}
	if ids["one"] != "s1" || ids["two"] != "s2" {
		t.Errorf("parallel subagent ids by prompt = %v, want one=s1 two=s2", ids)
	}

	// Chat mode asks for each approval sequentially, then runs the approved
	// subagents concurrently.
	approver := &serialApprover{delay: 20 * time.Millisecond}
	ids, maxSeen, _ = run(t, PermissionChat, approver)
	if got := atomic.LoadInt32(&approver.calls); got != 2 {
		t.Errorf("chat approver calls = %d, want 2", got)
	}
	if got := atomic.LoadInt32(&approver.maxActive); got > 1 {
		t.Errorf("approvals ran concurrently: max active = %d", got)
	}
	if maxSeen < 2 {
		t.Errorf("approved parallel subagents max concurrent = %d, want 2", maxSeen)
	}
	if ids["one"] != "s1" || ids["two"] != "s2" {
		t.Errorf("chat parallel subagent ids by prompt = %v, want one=s1 two=s2", ids)
	}
}

// EOF: "parallel_subagent_test.go"
