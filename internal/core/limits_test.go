// File: "limits_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/tools"
)

func TestRun_SessionTokenAndCostLimits(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeClient{responses: []*llm.Response{{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}, Usage: map[string]any{"input_tokens": 80, "output_tokens": 30}}}}
	_, err := Run(context.Background(), Options{WorkDir: dir, Model: "m", Mode: PermissionChat, Client: fc, SessionMaxTokens: 100}, "go")
	if err == nil || !strings.Contains(err.Error(), "session token limit exceeded") {
		t.Fatalf("token limit err = %v", err)
	}
	fc2 := &fakeClient{responses: []*llm.Response{{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}, Usage: map[string]any{"input_tokens": 1000, "output_tokens": 1000}}}}
	pricing := Pricing{InputCost: 1, OutputCost: 1}
	_, err = Run(context.Background(), Options{WorkDir: dir, Model: "m", Mode: PermissionChat, Client: fc2, Pricing: pricing, SessionMaxCost: 0.0005}, "go")
	if err == nil || !strings.Contains(err.Error(), "session cost limit exceeded") {
		t.Fatalf("cost limit err = %v", err)
	}
}

type slowClient struct{ d time.Duration }

func (s slowClient) Messages(ctx context.Context, _ llm.Request) (*llm.Response, error) {
	select {
	case <-time.After(s.d):
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "late"}}}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestRun_SessionDurationAndToolLimits(t *testing.T) {
	dir := t.TempDir()
	_, err := Run(context.Background(), Options{WorkDir: dir, Model: "m", Mode: PermissionChat, Client: slowClient{d: 500 * time.Millisecond}, SessionMaxDuration: 20 * time.Millisecond}, "go")
	if err == nil || !strings.Contains(err.Error(), "session duration limit exceeded") {
		t.Fatalf("duration limit err = %v", err)
	}
	// Tool limits propagate from core.Options to built-in tools.
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "t1", Name: "bash", Input: json.RawMessage(`{"command":"echo 1234567890123456789012345678901234567890"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	_, err = Run(context.Background(), Options{WorkDir: dir, Model: "m", Mode: PermissionFullAccess, Client: fc, ToolLimits: tools.Limits{MaxOutputBytes: 16}}, "go")
	if err != nil {
		t.Fatalf("Run tool limits: %v", err)
	}
	results := fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)
	if !strings.Contains(results[0].Content, "[truncated]") {
		t.Errorf("tool output not truncated: %q", results[0].Content)
	}
}

// EOF: "limits_test.go"
