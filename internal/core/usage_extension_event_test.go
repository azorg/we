// File: "usage_extension_event_test.go"

package core

import (
	"context"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestUsageExtensionEvent(t *testing.T) {
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "text", Text: "one"}}, Usage: map[string]any{"input_tokens": 2, "output_tokens": 1, "total_tokens": 3}},
	}}
	agent, err := NewAgent(Options{
		WorkDir: t.TempDir(), Model: "m1", Client: fc, Mode: PermissionChat,
		SessionID: "sess-usage",
		ExtensionEvent: func(name string, payload map[string]any) {
			if name != "usage" {
				return
			}
			if payload["session_id"] != "sess-usage" || payload["model"] != "m1" {
				t.Errorf("usage payload = %#v", payload)
			}
			u, ok := payload["usage"].(map[string]any)
			if !ok {
				t.Fatalf("usage missing: %#v", payload)
			}
			if u["input_tokens"] != 2 || u["output_tokens"] != 1 || u["total_tokens"] != 3 {
				t.Errorf("first usage = %#v", u)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agent.Run(context.Background(), "one", nil); err != nil {
		t.Fatal(err)
	}
}

// EOF: "usage_extension_event_test.go"
