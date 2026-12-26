// File: "redaction_asis_test.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

func TestRunRedactionAsIsMarker(t *testing.T) {
	dir := t.TempDir()
	next := func(int, llm.Request) *llm.Response {
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
	}

	t.Run("ask does not question as-is content", func(t *testing.T) {
		engine := askTestEngine()
		var capture captureClient
		capture.next = next
		if _, err := Run(context.Background(), Options{
			WorkDir: dir, Model: "m1", Mode: PermissionFullAccess,
			Client: &capture, Redaction: engine,
		}, "mail #as-is[alice@example.com] only"); err != nil {
			t.Fatalf("Run: %v", err)
		}
		raw, _ := json.Marshal(capture.reqs[0].Messages)
		if !strings.Contains(string(raw), "alice@example.com") || strings.Contains(string(raw), "#as-is[") {
			t.Errorf("as-is prompt was altered: %s", raw)
		}
	})

	t.Run("mask keeps as-is literal and hides outside values", func(t *testing.T) {
		engine := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask})
		var capture captureClient
		capture.next = next
		hide := redact.DefaultMarkerPrefix + "my-login" + redact.DefaultMarkerClose
		prompt := "keep #as-is[alice@example.com] and mask bob@example.com " + hide
		if _, err := Run(context.Background(), Options{
			WorkDir: dir, Model: "m1", Mode: PermissionFullAccess,
			Client: &capture, Redaction: engine,
		}, prompt); err != nil {
			t.Fatalf("Run: %v", err)
		}
		raw, _ := json.Marshal(capture.reqs[0].Messages)
		text := string(raw)
		if !strings.Contains(text, "alice@example.com") {
			t.Errorf("as-is email missing in provider request: %s", text)
		}
		if strings.Contains(text, "bob@example.com") || strings.Contains(text, "my-login") || strings.Contains(text, "#as-is[") {
			t.Errorf("masked request leaked outside values or marker: %s", text)
		}
	})

	t.Run("send keeps as-is literal and still hides explicit marker", func(t *testing.T) {
		engine := redact.New(redact.Options{Enabled: true, Policy: redact.PolicySend})
		var capture captureClient
		capture.next = next
		hide := redact.DefaultMarkerPrefix + "my-login" + redact.DefaultMarkerClose
		if _, err := Run(context.Background(), Options{
			WorkDir: dir, Model: "m1", Mode: PermissionFullAccess,
			Client: &capture, Redaction: engine,
		}, "keep #as-is[alice@example.com] "+hide); err != nil {
			t.Fatalf("Run: %v", err)
		}
		raw, _ := json.Marshal(capture.reqs[0].Messages)
		text := string(raw)
		if !strings.Contains(text, "alice@example.com") || strings.Contains(text, "#as-is[") {
			t.Errorf("as-is prompt under send was altered: %s", text)
		}
		if strings.Contains(text, "my-login") {
			t.Errorf("explicit hide marker was not masked under send: %s", text)
		}
	})
}

// EOF: "redaction_asis_test.go"
