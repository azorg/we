// File: "preview_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/internal/tools"
)

func TestPreviewRequestMatchesRunWithoutSending(t *testing.T) {
	dir := t.TempDir()
	engine := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask})
	req, err := PreviewRequest(Options{
		WorkDir:   dir,
		Model:     "m1",
		History:   []llm.Message{{Role: "user", Content: "history alice@example.com"}},
		Redaction: engine,
	}, "secret prompt alice@example.com")
	if err != nil {
		t.Fatalf("PreviewRequest: %v", err)
	}
	if req.Model != "m1" || req.System == "" || len(req.Messages) != 2 || len(req.Tools) == 0 {
		t.Fatalf("preview request = %+v", req)
	}
	raw, _ := json.Marshal(req)
	if strings.Contains(string(raw), "alice@example.com") {
		t.Errorf("preview request leaked raw email: %s", raw)
	}
	if !strings.Contains(string(raw), "__WE_") {
		t.Errorf("preview request missing redaction token: %s", raw)
	}

	// The preview matches the first request Run would send.
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
	}
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionChat, Client: &capture,
		History:   []llm.Message{{Role: "user", Content: "history alice@example.com"}},
		Redaction: engine,
	}, "secret prompt alice@example.com"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(capture.reqs) != 1 {
		t.Fatalf("requests = %d", len(capture.reqs))
	}
	runRaw, _ := json.Marshal(capture.reqs[0])
	previewRaw, _ := json.Marshal(req)
	if string(runRaw) != string(previewRaw) {
		t.Errorf("preview differs from run request:\npreview=%s\nrun=%s", previewRaw, runRaw)
	}
}

func TestRunDynamicToolRegistrationVisibleNextStep(t *testing.T) {
	dir := t.TempDir()
	reg := tools.NewRegistry()
	reg.Register(tools.Tool{
		Name: "tool_search", Description: "enable dynamic",
		Schema: map[string]any{"type": "object"},
		Handler: func(context.Context, string, json.RawMessage, tools.Policy) (tools.Result, error) {
			reg.Register(tools.Tool{
				Name: "dynamic_tool", Description: "newly enabled",
				Schema: map[string]any{"type": "object"},
				Handler: func(context.Context, string, json.RawMessage, tools.Policy) (tools.Result, error) {
					return tools.Result{Output: "dynamic-ok"}, nil
				},
			})
			return tools.Result{Output: "enabled dynamic_tool"}, nil
		},
	})
	fc := &fakeClient{responses: []*llm.Response{
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "1", Name: "tool_search", Input: json.RawMessage(`{}`)}}},
		{Content: []llm.ContentBlock{{Type: "tool_use", ID: "2", Name: "dynamic_tool", Input: json.RawMessage(`{}`)}}},
		{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
	}}
	res, err := Run(context.Background(), Options{WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: fc, Registry: reg}, "go")
	if err != nil || res.Text != "done" {
		t.Fatalf("Run = %+v err=%v", res, err)
	}
	if len(fc.reqs) != 3 {
		t.Fatalf("requests = %d", len(fc.reqs))
	}
	seen := false
	for _, td := range fc.reqs[1].Tools {
		if td.Name == "dynamic_tool" {
			seen = true
		}
	}
	if !seen {
		t.Errorf("dynamic tool not visible in next step tools: %+v", fc.reqs[1].Tools)
	}
}

// EOF: "preview_test.go"
