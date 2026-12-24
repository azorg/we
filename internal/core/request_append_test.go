// File: "request_append_test.go"

package core

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

func TestRequestAppendPreviewAndHistory(t *testing.T) {
	client := &overflowClient{}
	hook := func(_ context.Context, stage string, data map[string]any) (string, error) {
		if stage == "input" && strings.Contains(data["prompt"].(string), "alice@example.com") {
			t.Fatal("unmasked input")
		}
		return stage + "-extra", nil
	}
	opts := Options{Model: "m", WorkDir: t.TempDir(), Client: client, Redaction: redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask}), Attachments: []llm.ContentBlock{llm.ImageBlock("image/png", []byte("png"))}, RequestAppenders: RequestAppenders{{Name: "one", Append: hook}, {Name: "two", Append: hook}}}
	preview, err := PreviewRequest(opts, "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), opts, "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(preview.Messages, client.reqs[0].Messages) {
		t.Fatal("preview mismatch")
	}
	blocks := res.Messages[0].Content.([]llm.ContentBlock)
	if len(blocks) != 2 || blocks[1].Data != opts.Attachments[0].Data || strings.Count(blocks[0].Text, "input-extra") != 2 || strings.Index(blocks[0].Text, "one") >= strings.Index(blocks[0].Text, "two") {
		t.Fatalf("input: %+v", blocks)
	}
	if len(res.Messages) != 2 || strings.Contains(blocks[0].Text, "context-extra") || strings.Count(strings.Join(messagesText(preview.Messages), " "), "context-extra") != 2 {
		t.Fatal("context persisted or missing")
	}
}

func TestRequestAppendCompaction(t *testing.T) {
	for _, reason := range []string{"auto", "overflow"} {
		client := &overflowClient{}
		window := 2000
		if reason == "overflow" {
			window = 100000
			client.err = &llm.HTTPError{StatusCode: 400, Body: "maximum context length exceeded"}
		}
		calls := map[string]int{}
		hook := func(_ context.Context, stage string, data map[string]any) (string, error) {
			calls[stage]++
			if stage == "session_before_compact" && data["reason"] != reason {
				t.Fatal(data)
			}
			return stage + "-extra", nil
		}
		opts := Options{WorkDir: t.TempDir(), Model: "m", Client: client, CompactionEnabled: true, ContextWindow: window, CompactionKeepRecentTokens: 10, RequestAppenders: RequestAppenders{{Name: "demo", Append: hook}}}
		for i := 0; i < 8; i++ {
			opts.History = append(opts.History, llm.Message{Role: "user", Content: strings.Repeat("old ", 400)})
		}
		_, err := Run(context.Background(), opts, "go")
		if err != nil {
			t.Fatal(err)
		}
		for _, stage := range []string{"input", "session_before_compact", "context"} {
			if calls[stage] != 1 {
				t.Fatalf("%s: %v", reason, calls)
			}
		}
		text := strings.Join(messagesText(client.reqs[len(client.reqs)-1].Messages), " ")
		if strings.Count(text, "context-extra") != 1 || !strings.Contains(text, "session_before_compact-extra") {
			t.Fatalf("missing additions on %s", reason)
		}
	}
}

func TestRequestAppendAtomicFailure(t *testing.T) {
	for _, failure := range []string{"error", "limit", "budget", "cancel"} {
		ctx, cancel := context.WithCancel(context.Background())
		client := &overflowClient{}
		hook := func(_ context.Context, stage string, _ map[string]any) (string, error) {
			if stage == "context" {
				switch failure {
				case "error":
					return "", errors.New("private detail")
				case "limit":
					return strings.Repeat("x", maxContextBytes+1), nil
				case "budget":
					return strings.Repeat("y", 1000), nil
				case "cancel":
					cancel()
				}
			}
			return "first", nil
		}
		a, err := NewAgent(Options{Model: "m", WorkDir: t.TempDir(), Client: client, ContextWindow: 100, RequestAppenders: RequestAppenders{{Name: "demo", Append: hook}}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = a.Run(ctx, "hi", nil)
		cancel()
		if err == nil || strings.Contains(err.Error(), "private detail") || client.calls != 0 || len(a.Messages()) != 0 {
			t.Errorf("%s: err=%v calls=%d messages=%d", failure, err, client.calls, len(a.Messages()))
		}
	}
}

func TestRequestAppendResumeAndQueue(t *testing.T) {
	client := &overflowClient{}
	inputs := 0
	hook := func(_ context.Context, stage string, _ map[string]any) (string, error) {
		if stage == "input" {
			inputs++
			return "saved addition", nil
		}
		return "ephemeral addition", nil
	}
	opts := Options{WorkDir: t.TempDir(), Model: "m", Client: client, RequestAppenders: RequestAppenders{{Name: "demo", Append: hook}}}
	a, err := NewAgent(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.FollowUp("queued", nil); err != nil {
		t.Fatal(err)
	}
	res, err := a.Run(context.Background(), "start", nil)
	if err != nil {
		t.Fatal(err)
	}
	opts.History = res.Messages
	res, err = Run(context.Background(), opts, "resume")
	if err != nil {
		t.Fatal(err)
	}
	history := strings.Join(messagesText(res.Messages), " ")
	if inputs != 3 || strings.Count(history, "saved addition") != 3 || strings.Contains(history, "ephemeral addition") {
		t.Fatalf("unexpected history: %s", history)
	}
	for _, req := range client.reqs {
		if strings.Count(strings.Join(messagesText(req.Messages), " "), "ephemeral addition") != 1 {
			t.Error("expected exactly one ephemeral addition")
		}
	}
}

func TestRequestAppendCombinedLimitAndRedaction(t *testing.T) {
	client := &overflowClient{}
	hook := func(_ context.Context, stage string, _ map[string]any) (string, error) {
		return strings.Repeat("x", maxContextBytes/2), nil
	}
	opts := Options{WorkDir: t.TempDir(), Model: "m", Client: client, RequestAppenders: RequestAppenders{{Name: "one", Append: hook}, {Name: "two", Append: hook}}}
	if _, err := Run(context.Background(), opts, "go"); err == nil || client.calls != 0 {
		t.Fatal("aggregate limit ignored")
	}
	opts.RequestAppenders = opts.RequestAppenders[:1]
	opts.RequestAppenders[0].Append = func(context.Context, string, map[string]any) (string, error) { return "alice@example.com", nil }
	opts.Redaction = redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask})
	if _, err := Run(context.Background(), opts, "go"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(messagesText(client.reqs[0].Messages), " "), "alice@example.com") {
		t.Fatal("unmasked extension output")
	}
}

// EOF: "request_append_test.go"
