// File: "agent_usage_limit_test.go"

package core

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
)

type usageLimitClient struct {
	calls int
	err   error
	text  string
}

func (c *usageLimitClient) Messages(_ context.Context, _ llm.Request) (*llm.Response, error) {
	c.calls++
	if c.calls == 1 && c.err != nil {
		return nil, c.err
	}
	text := c.text
	if text == "" {
		text = "resumed"
	}
	return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: text}}}, nil
}

func TestAgentAutoContinueUsageLimitWaitsAndRetries(t *testing.T) {
	client := &usageLimitClient{err: &llm.HTTPError{StatusCode: 429, Body: "usage limit reached", RetryAfter: 5 * time.Millisecond}}
	var events []Event
	agent, err := NewAgent(Options{
		WorkDir: t.TempDir(), Model: "m1", Client: client, Mode: PermissionChat,
		AutoContinueAtUsageLimit: true,
		OnEvent:                  func(ev Event) { events = append(events, ev) },
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	res, err := agent.Run(context.Background(), "do it", nil)
	if err != nil || res.Text != "resumed" {
		t.Fatalf("Run = %q err=%v, want resumed", res.Text, err)
	}
	if client.calls != 2 {
		t.Fatalf("provider calls = %d, want 2", client.calls)
	}
	found := false
	for _, ev := range events {
		if ev.Type == EventRetry && ev.RetryAttempt == 1 && ev.RetryTotal == maxUsageLimitWaits && ev.DelayMs >= 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("expected EventRetry with attempt/total/delay, events=%+v", events)
	}
}

func TestAgentAutoContinueUsageLimitDisabledReturnsError(t *testing.T) {
	client := &usageLimitClient{err: &llm.HTTPError{StatusCode: 429, Body: "usage limit reached"}}
	agent, err := NewAgent(Options{WorkDir: t.TempDir(), Model: "m1", Client: client, Mode: PermissionChat})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	if _, err := agent.Run(context.Background(), "do it", nil); err == nil {
		t.Fatal("Run error = nil, want usage-limit error when auto-continue is disabled")
	}
	if client.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", client.calls)
	}
}

func TestAgentAutoContinueUsageLimitCancelDuringWait(t *testing.T) {
	client := &usageLimitClient{err: &llm.HTTPError{StatusCode: 429, Body: "usage limit reached", RetryAfter: time.Hour}}
	ctx, cancel := context.WithCancel(context.Background())
	agent, err := NewAgent(Options{
		WorkDir: t.TempDir(), Model: "m1", Client: client, Mode: PermissionChat,
		AutoContinueAtUsageLimit: true,
		OnEvent: func(ev Event) {
			if ev.Type == EventRetry {
				cancel()
			}
		},
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	start := time.Now()
	_, err = agent.Run(ctx, "do it", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run error = %v, want context.Canceled", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("cancel during usage-limit wait took %v", time.Since(start))
	}
	if client.calls != 1 {
		t.Errorf("provider calls = %d, want 1", client.calls)
	}
}

func TestAgentAutoContinueUsageLimitBoundedWaits(t *testing.T) {
	client := &alwaysLimitClient{}
	agent, err := NewAgent(Options{
		WorkDir: t.TempDir(), Model: "m1", Client: client, Mode: PermissionChat,
		AutoContinueAtUsageLimit: true,
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	if _, err := agent.Run(context.Background(), "do it", nil); err == nil {
		t.Fatal("Run error = nil, want usage-limit error after bounded waits")
	}
	if client.calls != maxUsageLimitWaits+1 {
		t.Errorf("provider calls = %d, want %d", client.calls, maxUsageLimitWaits+1)
	}
}

type alwaysLimitClient struct{ calls int }

func (c *alwaysLimitClient) Messages(_ context.Context, _ llm.Request) (*llm.Response, error) {
	c.calls++
	return nil, &llm.HTTPError{StatusCode: 429, Body: "usage limit reached", RetryAfter: time.Millisecond}
}

func TestAgentRetryCallbackEmitsEventRetry(t *testing.T) {
	inner := &usageLimitClient{err: &llm.HTTPError{StatusCode: 503, Body: "busy"}}
	client := &llm.RetryClient{Inner: inner, MaxRetries: 1, BaseDelay: time.Millisecond}
	var events []Event
	agent, err := NewAgent(Options{
		WorkDir: t.TempDir(), Model: "m1", Client: client, Mode: PermissionChat,
		OnEvent: func(ev Event) { events = append(events, ev) },
	})
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	res, err := agent.Run(context.Background(), "do it", nil)
	if err != nil || res.Text != "resumed" {
		t.Fatalf("Run = %q err=%v", res.Text, err)
	}
	if inner.calls != 2 {
		t.Fatalf("inner calls = %d, want 2", inner.calls)
	}
	found := false
	for _, ev := range events {
		if ev.Type == EventRetry && ev.RetryAttempt == 1 && ev.RetryTotal == 2 && ev.DelayMs >= 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("expected retry callback EventRetry, events=%+v", events)
	}
}

// EOF: "agent_usage_limit_test.go"
