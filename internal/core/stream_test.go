// File: "stream_test.go"

package core

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

type streamFakeClient struct {
	gotRequest llm.Request
}

func (f *streamFakeClient) Messages(ctx context.Context, req llm.Request) (*llm.Response, error) {
	f.gotRequest = req
	return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "fallback"}}}, nil
}

func (f *streamFakeClient) MessagesStream(ctx context.Context, req llm.Request, onDelta llm.DeltaHandler) (*llm.Response, error) {
	f.gotRequest = req
	// Return the masked token split across deltas to verify streaming unmask.
	masked, _ := req.Messages[0].Content.(string)
	mid := len(masked) / 2
	chunks := []string{masked[:mid], masked[mid:]}
	var full strings.Builder
	for _, ch := range chunks {
		if ch == "" {
			continue
		}
		full.WriteString(ch)
		onDelta(llm.Delta{Type: "text", Text: ch})
	}
	return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: full.String()}}}, nil
}

func TestRunStreamsDecodedDeltas(t *testing.T) {
	client := &streamFakeClient{}
	engine := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask})
	var events []Event
	res, err := Run(context.Background(), Options{
		WorkDir:   t.TempDir(),
		Model:     "m1",
		Client:    client,
		Redaction: engine,
		History:   nil,
		OnEvent:   func(ev Event) { events = append(events, ev) },
	}, "mail alice@example.com now")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if want := "mail alice@example.com now"; res.Text != want {
		t.Errorf("result text = %q, want %q", res.Text, want)
	}
	var streamed strings.Builder
	for _, ev := range events {
		if ev.Type == EventTextDelta {
			streamed.WriteString(ev.Delta)
		}
	}
	if streamed.String() != "mail alice@example.com now" {
		t.Errorf("streamed deltas = %q", streamed.String())
	}
	if strings.Contains(streamed.String(), "__WE_") {
		t.Errorf("placeholder leaked into stream: %q", streamed.String())
	}
	// The outbound request must still carry the masked form.
	if content, _ := client.gotRequest.Messages[0].Content.(string); strings.Contains(content, "alice@example.com") {
		t.Errorf("outbound prompt was not masked: %q", content)
	}
}

// partialErrClient streams a masked prefix and then fails, simulating a
// provider stream interrupt after deltas were already shown (TD-009).
type partialErrClient struct {
	cut string
}

func (f *partialErrClient) Messages(ctx context.Context, req llm.Request) (*llm.Response, error) {
	return nil, errors.New("provider stream interrupted")
}

func (f *partialErrClient) MessagesStream(ctx context.Context, req llm.Request, onDelta llm.DeltaHandler) (*llm.Response, error) {
	masked, _ := req.Messages[0].Content.(string)
	cut := len(masked) / 2
	if f.cut != "" {
		cut = len(masked)
	}
	if cut > len(masked) {
		cut = len(masked)
	}
	onDelta(llm.Delta{Type: "text", Text: masked[:cut]})
	return nil, errors.New("provider stream interrupted")
}

// TestRun_ProviderErrorKeepsPartialText is the TD-009 regression: streamed
// assistant text is kept in the result and in the session history (masked)
// when the provider call fails after deltas.
func TestRun_ProviderErrorKeepsPartialText(t *testing.T) {
	client := &partialErrClient{cut: "all"}
	engine := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask})
	var events []Event
	res, err := Run(context.Background(), Options{
		WorkDir:   t.TempDir(),
		Model:     "m1",
		Client:    client,
		Redaction: engine,
		OnEvent:   func(ev Event) { events = append(events, ev) },
	}, "mail alice@example.com now")
	if err == nil || !strings.Contains(err.Error(), "provider stream interrupted") {
		t.Fatalf("err = %v, want provider stream interrupted", err)
	}
	if want := "mail alice@example.com now"; res.Text != want {
		t.Errorf("result text = %q, want partial decoded text %q", res.Text, want)
	}
	if len(res.Messages) != 2 || res.Messages[1].Role != "assistant" {
		t.Fatalf("messages = %+v, want user + partial assistant", res.Messages)
	}
	stored := res.Messages[1].Content
	blocks, ok := stored.([]llm.ContentBlock)
	if !ok || len(blocks) != 1 || blocks[0].Type != "text" {
		t.Fatalf("partial assistant content = %#v", stored)
	}
	if strings.Contains(blocks[0].Text, "alice@example.com") {
		t.Errorf("partial assistant text persisted unmasked: %q", blocks[0].Text)
	}
	if blocks[0].Text == "mail alice@example.com now" || !strings.Contains(blocks[0].Text, "invalid") {
		t.Errorf("partial assistant text = %q, want format-preserving masked form", blocks[0].Text)
	}
	sawTurnEnd := false
	for _, ev := range events {
		if ev.Type == EventTurnEnd && ev.Final && ev.Delta == res.Text {
			sawTurnEnd = true
		}
	}
	if !sawTurnEnd {
		t.Errorf("events = %+v, want final turn_end with partial text", events)
	}
}

// EOF: "stream_test.go"
