// File: "thinking_test.go"

package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/tools"
)

type thinkingCaptureClient struct{ req llm.Request }

func (c *thinkingCaptureClient) Messages(_ context.Context, req llm.Request) (*llm.Response, error) {
	c.req = req
	return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}, nil
}

func TestCorePassesThinkingLevel(t *testing.T) {
	c := &thinkingCaptureClient{}
	if _, err := Run(context.Background(), Options{WorkDir: t.TempDir(), Model: "m", Client: c, Thinking: "high"}, "hi"); err != nil {
		t.Fatal(err)
	}
	if c.req.Thinking != "high" {
		t.Fatalf("request Thinking = %q", c.req.Thinking)
	}
}

// registerToggleThinking registers a tool that changes the shared thinking
// switch from inside a model step, mimicking /thinking typed while Working.
func registerToggleThinking(reg *tools.Registry, sw *ThinkingSwitch) {
	reg.Register(tools.Tool{
		Name:        "toggle_thinking",
		Description: "Change the thinking level for the regression.",
		Schema:      map[string]any{"type": "object", "properties": map[string]any{"level": map[string]any{"type": "string"}}},
		Handler: func(_ context.Context, _ string, input json.RawMessage, _ tools.Policy) (tools.Result, error) {
			var in struct {
				Level string `json:"level"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return tools.Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
			}
			sw.Set(in.Level)
			return tools.Result{Output: "thinking updated"}, nil
		},
	})
}

// TestRun_ThinkingSwitchAppliesToNextStep is the live /thinking regression:
// the level of every model step is read from the mutable source in ctx, so a
// change during Working reaches the next request of the same Run.
func TestRun_ThinkingSwitchAppliesToNextStep(t *testing.T) {
	sw := NewThinkingSwitch("low")
	reg := tools.NewBuiltins()
	registerToggleThinking(reg, sw)
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "call_1", Name: "toggle_thinking", Input: json.RawMessage(`{"level":"xhigh"}`)}}},
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "call_2", Name: "toggle_thinking", Input: json.RawMessage(`{"level":"off"}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	ctx := WithThinkingLevel(context.Background(), sw.Level)
	res, err := Run(ctx, Options{
		WorkDir:  t.TempDir(),
		Model:    "m1",
		Mode:     PermissionChat,
		Registry: reg,
		Client:   fc,
		Approver: &recordingApprover{},
		Thinking: "minimal",
	}, "think")
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if res.Text != "done" {
		t.Fatalf("final text = %q, want done", res.Text)
	}
	if len(fc.reqs) != 3 {
		t.Fatalf("requests = %d, want 3", len(fc.reqs))
	}
	if got := fc.reqs[0].Thinking; got != "low" {
		t.Errorf("step 1 thinking = %q, want live low over Options.Thinking minimal", got)
	}
	if got := fc.reqs[1].Thinking; got != "xhigh" {
		t.Errorf("step 2 thinking = %q, want xhigh after switch change", got)
	}
	if got := fc.reqs[2].Thinking; got != "off" {
		t.Errorf("step 3 thinking = %q, want off after switch change", got)
	}
}

// TestRun_ThinkingWithoutSourceKeepsOption verifies legacy callers without a
// dynamic source keep sending Options.Thinking.
func TestRun_ThinkingWithoutSourceKeepsOption(t *testing.T) {
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	if _, err := Run(context.Background(), Options{
		WorkDir:  t.TempDir(),
		Model:    "m1",
		Mode:     PermissionChat,
		Registry: tools.NewBuiltins(),
		Client:   fc,
		Thinking: "high",
	}, "hi"); err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(fc.reqs) != 1 || fc.reqs[0].Thinking != "high" {
		t.Fatalf("static thinking = %+v, want high", fc.reqs)
	}
}

// EOF: "thinking_test.go"
