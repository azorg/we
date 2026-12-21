// File: "stream_test.go"

package core

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/redact"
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

// EOF: "stream_test.go"
