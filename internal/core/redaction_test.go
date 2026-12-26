// File: "redaction_test.go"

package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

type captureClient struct {
	reqs []llm.Request

	// next builds responses based on captured request count.
	next func(n int, req llm.Request) *llm.Response
}

func (c *captureClient) Messages(_ context.Context, req llm.Request) (*llm.Response, error) {
	c.reqs = append(c.reqs, req)
	return c.next(len(c.reqs), req), nil
}

func TestRedactionPreservesJSONNumbers(t *testing.T) {
	e := redact.NewDefault()
	const input = `{"count":9007199254740993,"items":[1e999,"text"]}`
	const masked = `{"count":9007199254740993,"items":[1e999,"replacement"]}`
	if got := mapJSONStringValues(json.RawMessage(input), func(s string) string {
		if s == "text" {
			return "replacement"
		}
		return s
	}); string(got) != masked {
		t.Errorf("mask JSON = %s; want %s", got, masked)
	}
	const numeric = `{"count":9007199254740993}`
	if got := unmaskJSON(e, json.RawMessage(numeric)); string(got) != numeric {
		t.Errorf("unmask JSON = %s; want %s", got, numeric)
	}
}

func TestRun_RedactionAtModelBoundaryAndDecodeOnReceive(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("my email is alice@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask})
	// Pre-mask an absolute path so the test can feed its placeholder as a tool
	// argument, proving tool arguments are restored before execution.
	absNote := filepath.Join(dir, "note.txt")
	pathToken := e.Mask(absNote)
	if pathToken == absNote || !strings.HasPrefix(pathToken, "/") {
		t.Fatalf("path was not masked: %q", pathToken)
	}
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		if n == 1 {
			return &llm.Response{Content: []llm.ContentBlock{{
				Type: "tool_use", ID: "c1", Name: "read",
				Input: json.RawMessage(`{"path":"` + pathToken + `"}`),
			}}}
		}
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "mail is alice@example.com"}}}
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess,
		Client: &capture, Redaction: e,
	}, "please read note for alice@example.com at "+absNote)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(capture.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(capture.reqs))
	}
	// Outbound prompt contains no raw email/absolute path.
	first := capture.reqs[0]
	rawMsg, _ := json.Marshal(first.Messages)
	if strings.Contains(string(rawMsg), "alice@example.com") {
		t.Errorf("outbound first request leaked raw email: %s", rawMsg)
	}
	// The workspace path is operational context and stays readable under the
	// safe redaction policy (the raw path is required by tools).
	if !strings.Contains(string(rawMsg), absNote) {
		t.Errorf("workspace path should remain operational context: %s", rawMsg)
	}
	if !strings.Contains(first.System, dir) {
		t.Errorf("outbound system prompt lost workspace path")
	}
	// Second outbound request contains masked tool result, not raw email.
	rawSecond, _ := json.Marshal(capture.reqs[1].Messages)
	if strings.Contains(string(rawSecond), "alice@example.com") {
		t.Errorf("outbound second request leaked tool result email: %s", rawSecond)
	}
	// Tool executed via decoded placeholder (otherwise read would fail and
	// result would be an error).
	msgs := capture.reqs[1].Messages
	results := msgs[len(msgs)-1].Content.([]llm.ContentBlock)
	if results[0].IsError {
		t.Errorf("decoded tool call failed: %+v", results[0])
	}
	// Final user-facing text is decoded.
	if !strings.Contains(res.Text, "alice@example.com") {
		t.Errorf("final text was not unmasked: %q", res.Text)
	}
	// Stored history (session) keeps decoded content: the user's raw email,
	// tool results and assistant text (D-176); masking stays at the provider
	// boundary asserted above.
	stored, _ := json.Marshal(res.Messages)
	if !strings.Contains(string(stored), "alice@example.com") {
		t.Errorf("stored session messages are not decoded: %s", stored)
	}
	if strings.Contains(string(stored), "__WE_") {
		t.Errorf("stored session messages kept a placeholder token: %s", stored)
	}
}

func TestRun_ExplicitMarkerAndEscapedMarker(t *testing.T) {
	dir := t.TempDir()
	e := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask})
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		if n == 1 {
			return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "use my-login and #hide[literal]"}}}
		}
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
	}
	res, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess,
		Client: &capture, Redaction: e,
	}, `use #hide[my-login] and \#hide[literal]`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	raw, _ := json.Marshal(capture.reqs[0].Messages)
	if strings.Contains(string(raw), "my-login") {
		t.Fatalf("explicit marked login leaked to provider: %s", raw)
	}
	if !strings.Contains(string(raw), "#hide[literal]") {
		t.Fatalf("escaped literal marker not sent literally: %s", raw)
	}
	if !strings.Contains(res.Text, "my-login") || !strings.Contains(res.Text, "#hide[literal]") {
		t.Fatalf("final text not restored: %q", res.Text)
	}
}

func TestToolCallWithUnresolvedPlaceholderRejected(t *testing.T) {
	dir := t.TempDir()
	e := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask})
	unknown := "__WE_deadbeef_PATH_99__"
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		if n == 1 {
			return &llm.Response{Content: []llm.ContentBlock{{
				Type: "tool_use", ID: "c1", Name: "bash",
				Input: json.RawMessage(`{"command":"echo ran > marker.txt; echo ` + unknown + `"}`),
			}}}
		}
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}}
	}
	var events []Event
	_, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess,
		Client: &capture, Redaction: e,
		OnEvent: func(ev Event) { events = append(events, ev) },
	}, "run the command")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "marker.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("tool with unresolved placeholder was executed (stat err = %v)", statErr)
	}
	if len(capture.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(capture.reqs))
	}
	msgs := capture.reqs[1].Messages
	results := msgs[len(msgs)-1].Content.([]llm.ContentBlock)
	if len(results) != 1 || !results[0].IsError {
		t.Fatalf("tool result = %+v, want IsError", results)
	}
	if !strings.Contains(results[0].Content, "unresolved redaction placeholder") || !strings.Contains(results[0].Content, unknown) || !strings.Contains(results[0].Content, "tool not executed") || !strings.Contains(results[0].Content, "do not retry with modified values") {
		t.Errorf("error result = %q", results[0].Content)
	}
	var sawStart, sawEnd, sawError bool
	for _, ev := range events {
		switch ev.Type {
		case EventToolStart:
			if ev.Tool == "bash" {
				sawStart = true
			}
		case EventToolEnd:
			if ev.Tool == "bash" && ev.IsError {
				sawEnd = true
			}
		case EventError:
			if ev.Tool == "bash" && strings.Contains(ev.Output, "unresolved redaction placeholder") {
				sawError = true
			}
		}
	}
	if !sawStart || !sawEnd || !sawError {
		t.Errorf("events = %+v, want tool start/error/end for rejected call", events)
	}
}

// EOF: "redaction_test.go"
