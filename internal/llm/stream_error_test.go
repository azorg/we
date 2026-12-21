// File: "stream_error_test.go"

package llm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// streamErrFakeClient is a minimal streaming client for retry tests.
type streamErrFakeClient struct {
	calls int
	emit  bool
}

// Messages implements MessagesClient.
func (f *streamErrFakeClient) Messages(_ context.Context, _ Request) (*Response, error) {
	f.calls++
	return &Response{Content: []ContentBlock{{Type: "text", Text: "ok"}}}, nil
}

// MessagesStream implements StreamingClient.
func (f *streamErrFakeClient) MessagesStream(_ context.Context, _ Request, onDelta DeltaHandler) (*Response, error) {
	f.calls++
	if f.emit && onDelta != nil {
		onDelta(Delta{Type: "text", Text: "chunk"})
	}
	return nil, &streamError{Type: "api_error", Message: "Network connection lost."}
}

func TestStreamErrorClassification(t *testing.T) {
	cases := []struct {
		typ  string
		msg  string
		want bool
	}{
		{"overloaded_error", "try later", true},
		{"api_error", "Network connection lost.", true},
		{"rate_limit_error", "slow down", true},
		{"", "Network connection lost.", true},
		{"invalid_request_error", "bad schema", false},
		{"authentication_error", "bad key", false},
		{"", "authentication failed", false},
		{"", "bad request", false},
	}
	for _, tc := range cases {
		err := &streamError{Type: tc.typ, Message: tc.msg}
		if got := Retryable(err); got != tc.want {
			t.Errorf("Retryable(%+v) = %v, want %v", err, got, tc.want)
		}
		if !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("Error() = %q, want message %q", err.Error(), tc.msg)
		}
	}
}

func TestRetryClientStreamErrorRetriesBeforeDelta(t *testing.T) {
	var requests int
	first := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "text/event-stream")
		if first {
			first = false
			_, _ = w.Write([]byte("event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"api_error\",\"message\":\"Network connection lost.\"}}\n\n"))
			flushResponse(w)
			return
		}
		_, _ = w.Write([]byte(streamTestDelta(APIAnthropicMessages, "ok")))
		_, _ = w.Write([]byte(streamTestFinal(APIAnthropicMessages)))
		flushResponse(w)
	}))
	defer srv.Close()
	raw, err := newRawClient(ProviderSpec{API: APIAnthropicMessages, BaseURL: srv.URL, APIKey: "k"}, "m1")
	if err != nil {
		t.Fatalf("newRawClient: %v", err)
	}
	client := &RetryClient{Inner: raw, MaxRetries: 2, BaseDelay: time.Millisecond}
	var deltas []string
	resp, err := client.MessagesStream(context.Background(), Request{
		Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
	}, func(d Delta) {
		if d.Text != "" {
			deltas = append(deltas, d.Text)
		}
	})
	if err != nil {
		t.Fatalf("MessagesStream: %v", err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d, want 2", requests)
	}
	if resp.Text() != "ok" || strings.Join(deltas, "") != "ok" {
		t.Fatalf("resp=%q deltas=%v, want ok", resp.Text(), deltas)
	}
}

func TestRetryClientStreamErrorNotRetriedAfterDelta(t *testing.T) {
	inner := &streamErrFakeClient{emit: true}
	client := &RetryClient{Inner: inner, MaxRetries: 2, BaseDelay: time.Millisecond}
	var deltas []string
	_, err := client.MessagesStream(context.Background(), Request{}, func(d Delta) {
		deltas = append(deltas, d.Text)
	})
	var se *streamError
	if !errors.As(err, &se) || inner.calls != 1 || len(deltas) != 1 {
		t.Fatalf("err=%v calls=%d deltas=%v, want single stream error after delta", err, inner.calls, deltas)
	}
}

func TestRetryClientStreamErrorNonRetryableNotRetried(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"invalid_request_error\",\"message\":\"bad schema\"}}\n\n"))
		flushResponse(w)
	}))
	defer srv.Close()
	raw, err := newRawClient(ProviderSpec{API: APIAnthropicMessages, BaseURL: srv.URL, APIKey: "k"}, "m1")
	if err != nil {
		t.Fatalf("newRawClient: %v", err)
	}
	client := &RetryClient{Inner: raw, MaxRetries: 2, BaseDelay: time.Millisecond}
	_, err = client.MessagesStream(context.Background(), Request{
		Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "bad schema") {
		t.Fatalf("err = %v, want bad schema", err)
	}
	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}
}

func TestProviderStreamErrorEventsClassified(t *testing.T) {
	cases := []struct {
		api  string
		body string
	}{
		{APIAnthropicMessages, "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"busy\"}}\n\n"},
		{APIOpenAICompletions, "data: {\"error\":{\"type\":\"server_error\",\"message\":\"busy\"}}\n\n"},
		{APIGoogleGenerative, "data: {\"error\":{\"status\":\"UNAVAILABLE\",\"message\":\"busy\"}}\n\n"},
		{APIOllama, "{\"error\":\"busy\"}\n"},
	}
	for _, tc := range cases {
		t.Run(tc.api, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", streamTestContentType(tc.api))
				_, _ = w.Write([]byte(tc.body))
				flushResponse(w)
			}))
			defer srv.Close()
			raw, err := newRawClient(ProviderSpec{API: tc.api, BaseURL: srv.URL, APIKey: "k"}, "m1")
			if err != nil {
				t.Fatalf("newRawClient: %v", err)
			}
			sc, ok := raw.(StreamingClient)
			if !ok {
				t.Fatalf("client %T does not implement StreamingClient", raw)
			}
			_, err = sc.MessagesStream(context.Background(), Request{
				Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
			}, nil)
			var se *streamError
			if !errors.As(err, &se) || se.Message != "busy" {
				t.Fatalf("err = %v, want streamError busy", err)
			}
			if !Retryable(err) {
				t.Fatalf("stream error %v must be retryable", err)
			}
		})
	}
}

// EOF: "stream_error_test.go"
