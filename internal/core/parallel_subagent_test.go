// File: "parallel_subagent_test.go"

package core

import (
	"context"
	"encoding/json"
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
	var concurrent, maxSeen int32
	runner := func(_ context.Context, req SubagentRequest) (string, error) {
		n := atomic.AddInt32(&concurrent, 1)
		for {
			m := atomic.LoadInt32(&maxSeen)
			if n <= m || atomic.CompareAndSwapInt32(&maxSeen, m, n) {
				break
			}
		}
		time.Sleep(120 * time.Millisecond)
		atomic.AddInt32(&concurrent, -1)
		return "res:" + req.Prompt, nil
	}
	start := time.Now()
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "parent/m", Mode: PermissionFullAccess, Client: fc, Subagents: runner, MaxParallelSubagents: 2}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if elapsed := time.Since(start); elapsed > 210*time.Millisecond {
		t.Errorf("subagents ran sequentially: %s", elapsed)
	}
	if maxSeen < 2 {
		t.Errorf("max concurrent subagents = %d, want 2", maxSeen)
	}
	results := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)
	if len(results) != 2 || results[0].Content != "res:one" || results[1].Content != "res:two" {
		t.Errorf("parallel results order = %+v", results)
	}
}

// EOF: "parallel_subagent_test.go"
