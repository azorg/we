// File: "attachments_test.go"

package core

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/redact"
)

func TestRun_ImageAttachmentsAndModelInputCheck(t *testing.T) {
	dir := t.TempDir()
	img := llm.ImageBlock("image/png", []byte("PNGDATA"))
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
	}
	_, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "p/m1", Mode: PermissionChat, Client: &capture,
		Redaction:   redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask}),
		Attachments: []llm.ContentBlock{img},
		ModelInput:  []string{"text", "image"},
	}, "describe image for alice@example.com")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(capture.reqs) != 1 {
		t.Fatalf("requests = %d", len(capture.reqs))
	}
	msg := capture.reqs[0].Messages[len(capture.reqs[0].Messages)-1]
	blocks, ok := msg.Content.([]llm.ContentBlock)
	if !ok || len(blocks) != 2 {
		t.Fatalf("user content = %#v", msg.Content)
	}
	if blocks[0].Type != "text" || strings.Contains(blocks[0].Text, "alice@example.com") {
		t.Errorf("text block not masked = %+v", blocks[0])
	}
	if blocks[1].Type != "image" || blocks[1].Data != img.Data || blocks[1].MediaType != "image/png" {
		t.Errorf("image block = %+v", blocks[1])
	}

	// Model metadata without image capability rejects attachments clearly.
	_, err = Run(context.Background(), Options{
		WorkDir: dir, Model: "p/m1", Mode: PermissionChat, Client: &capture,
		Attachments: []llm.ContentBlock{img},
		ModelInput:  []string{"text"},
	}, "describe")
	if err == nil || !strings.Contains(err.Error(), "does not support image input") {
		t.Errorf("unsupported model error = %v", err)
	}

	// Oversized image attachments are rejected before reaching the provider.
	big := llm.ContentBlock{
		Type:      "image",
		MediaType: "image/png",
		Data:      base64.StdEncoding.EncodeToString(make([]byte, llm.MaxImageBytes+1)),
	}
	_, err = Run(context.Background(), Options{
		WorkDir: dir, Model: "p/m1", Mode: PermissionChat, Client: &capture,
		Attachments: []llm.ContentBlock{big},
	}, "describe")
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Errorf("oversized image error = %v", err)
	}
}

// EOF: "attachments_test.go"
