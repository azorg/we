// File: "preview_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/redact"
)

func TestPreviewRequestMatchesRunWithoutSending(t *testing.T) {
	dir := t.TempDir()
	engine := redact.NewDefault()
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

// EOF: "preview_test.go"
