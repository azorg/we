// File: "thinking_test.go"

package core

import (
	"context"
	"testing"

	"github.com/azorg/we/internal/llm"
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

// EOF: "thinking_test.go"
