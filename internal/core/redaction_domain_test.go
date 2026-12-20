// File: "redaction_domain_test.go"

package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/redact"
)

// TestRun_RedactionKeepsCodeIdentifiersInToolHistory verifies that a tool
// result containing dotted code identifiers reaches the next model request
// unchanged, so the model can read and edit its own code.
func TestRun_RedactionKeepsCodeIdentifiersInToolHistory(t *testing.T) {
	dir := t.TempDir()
	const code = "def separate(x):\n    result = []\n    result.append(x)\n    return result\n"
	if err := os.WriteFile(filepath.Join(dir, "sample.py"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		if n == 1 {
			return &llm.Response{Content: []llm.ContentBlock{{
				Type: "tool_use", ID: "c1", Name: "read",
				Input: json.RawMessage(`{"path":"sample.py"}`),
			}}}
		}
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}}
	}
	_, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess,
		Client: &capture, Redaction: redact.NewDefault(),
	}, "read sample.py")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(capture.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(capture.reqs))
	}
	msgs := capture.reqs[1].Messages
	blocks, ok := msgs[len(msgs)-1].Content.([]llm.ContentBlock)
	if !ok || len(blocks) == 0 {
		t.Fatalf("second request missing tool result: %#v", msgs[len(msgs)-1])
	}
	got := blocks[0].Content
	if !strings.Contains(got, "result.append(x)") {
		t.Errorf("code identifier was masked in tool history: %q", got)
	}
	if strings.Contains(got, "__WE_") {
		t.Errorf("tool history contains placeholder instead of code: %q", got)
	}
}

// EOF: "redaction_domain_test.go"
