// File: "agent_overflow_test.go"

package core

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

type overflowClient struct {
	calls int
	reqs  []llm.Request
	err   error
}

func (c *overflowClient) Messages(_ context.Context, req llm.Request) (*llm.Response, error) {
	c.calls++
	c.reqs = append(c.reqs, req)
	if c.calls == 1 && c.err != nil {
		return nil, c.err
	}
	return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "recovered"}}}, nil
}

func TestAgentOverflowRecoveryCompactsAndRetriesOnce(t *testing.T) {
	dir := t.TempDir()
	history := make([]llm.Message, 0, 8)
	for i := 0; i < 8; i++ {
		history = append(history, llm.Message{Role: "user", Content: strings.Repeat("old context ", 20)})
	}
	client := &overflowClient{err: &llm.HTTPError{StatusCode: 400, Body: "maximum context length exceeded"}}
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: client, Mode: PermissionChat, History: history,
		CompactionEnabled: true, ContextWindow: 100000, CompactionKeepRecentTokens: 10,
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	res, err := agent.Run(context.Background(), "continue", nil)
	if err != nil || res.Text != "recovered" {
		t.Fatalf("Run = %q err=%v, want recovered", res.Text, err)
	}
	if client.calls != 2 {
		t.Fatalf("provider calls = %d, want 2 (overflow + retry)", client.calls)
	}
	if len(client.reqs[1].Messages) >= len(client.reqs[0].Messages) {
		t.Errorf("overflow recovery did not compact context: before=%d after=%d", len(client.reqs[0].Messages), len(client.reqs[1].Messages))
	}
	joined := strings.Join(messagesText(client.reqs[1].Messages), " ")
	if !strings.Contains(joined, "[Compacted earlier conversation") {
		t.Errorf("overflow retry missing compaction summary: %q", joined)
	}
}

func TestAgentOverflowRecoveryStopsAfterOneRetry(t *testing.T) {
	dir := t.TempDir()
	history := make([]llm.Message, 0, 8)
	for i := 0; i < 8; i++ {
		history = append(history, llm.Message{Role: "user", Content: strings.Repeat("old context ", 20)})
	}
	client := &alwaysOverflowClient{}
	agent, err := NewAgent(Options{
		WorkDir: dir, Model: "m1", Client: client, Mode: PermissionChat, History: history,
		CompactionEnabled: true, ContextWindow: 100000, CompactionKeepRecentTokens: 10,
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	_, err = agent.Run(context.Background(), "continue", nil)
	if err == nil {
		t.Fatal("Run error = nil, want overflow error after one retry")
	}
	if client.calls != 2 {
		t.Errorf("provider calls = %d, want 2 (one overflow retry only)", client.calls)
	}
}

type alwaysOverflowClient struct{ calls int }

func (c *alwaysOverflowClient) Messages(_ context.Context, _ llm.Request) (*llm.Response, error) {
	c.calls++
	return nil, &llm.HTTPError{StatusCode: 400, Body: "context length exceeded"}
}

// EOF: "agent_overflow_test.go"
