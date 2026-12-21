// File: "stream_timeout_test.go"

package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func streamTestContentType(api string) string {
	if api == APIOllama {
		return "application/x-ndjson"
	}
	return "text/event-stream"
}

func streamTestDelta(api, text string) string {
	switch api {
	case APIAnthropicMessages:
		return fmt.Sprintf("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":%q}}\n\n", text)
	case APIOpenAICompletions:
		return fmt.Sprintf("data: {\"id\":\"c1\",\"model\":\"m1\",\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", text)
	case APIGoogleGenerative:
		return fmt.Sprintf("data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"text\":%q}]}}]}\n\n", text)
	case APIOllama:
		return fmt.Sprintf("{\"model\":\"m1\",\"message\":{\"role\":\"assistant\",\"content\":%q},\"done\":false}\n", text)
	default:
		return ""
	}
}

func streamTestFinal(api string) string {
	switch api {
	case APIAnthropicMessages:
		return "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
	case APIOpenAICompletions:
		return "data: [DONE]\n\n"
	case APIGoogleGenerative:
		return "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[]},\"finishReason\":\"STOP\"}]}\n\n"
	case APIOllama:
		return "{\"model\":\"m1\",\"message\":{\"role\":\"assistant\",\"content\":\"\"},\"done\":true,\"done_reason\":\"stop\"}\n"
	default:
		return ""
	}
}

func flushResponse(w http.ResponseWriter) {
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
}

func TestStreamLongerThanClientTimeout(t *testing.T) {
	const deltas = 12
	interval := 30 * time.Millisecond
	clientTimeout := 300 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(streamTestDelta(APIAnthropicMessages, "x")))
		flushResponse(w)
		for i := 1; i < deltas; i++ {
			time.Sleep(interval)
			_, _ = w.Write([]byte(streamTestDelta(APIAnthropicMessages, "x")))
			flushResponse(w)
		}
		_, _ = w.Write([]byte(streamTestFinal(APIAnthropicMessages)))
		flushResponse(w)
	}))
	defer srv.Close()
	c := &AnthropicClient{
		BaseURL: srv.URL, APIKey: "k", Model: "m1",
		HTTPClient: &http.Client{Timeout: clientTimeout},
	}
	start := time.Now()
	var got []Delta
	resp, err := c.MessagesStream(context.Background(), Request{
		Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
	}, func(d Delta) { got = append(got, d) })
	if err != nil {
		t.Fatalf("active stream longer than client timeout failed: %v", err)
	}
	if time.Since(start) <= clientTimeout {
		t.Fatalf("stream finished in %s, want longer than %s", time.Since(start), clientTimeout)
	}
	if len(got) != deltas || resp.Text() != strings.Repeat("x", deltas) {
		t.Fatalf("deltas=%d text=%q", len(got), resp.Text())
	}
}

func TestStreamActiveLongerThanClientTimeoutAllProviders(t *testing.T) {
	const deltas = 12
	interval := 30 * time.Millisecond
	clientTimeout := 300 * time.Millisecond
	for _, api := range SupportedAPIs() {
		t.Run(api, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", streamTestContentType(api))
				_, _ = w.Write([]byte(streamTestDelta(api, "x")))
				flushResponse(w)
				for i := 1; i < deltas; i++ {
					time.Sleep(interval)
					_, _ = w.Write([]byte(streamTestDelta(api, "x")))
					flushResponse(w)
				}
				_, _ = w.Write([]byte(streamTestFinal(api)))
				flushResponse(w)
			}))
			defer srv.Close()
			c, err := NewClient(ProviderSpec{
				API: api, BaseURL: srv.URL, APIKey: "k", Timeout: clientTimeout,
			}, "m1")
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			sc, ok := c.(StreamingClient)
			if !ok {
				t.Fatalf("client %T does not implement StreamingClient", c)
			}
			var got []Delta
			resp, err := sc.MessagesStream(context.Background(), Request{
				Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
			}, func(d Delta) { got = append(got, d) })
			if err != nil {
				t.Fatalf("active stream failed: %v", err)
			}
			if len(got) != deltas || resp.Text() != strings.Repeat("x", deltas) {
				t.Fatalf("deltas=%d text=%q", len(got), resp.Text())
			}
		})
	}
}

func TestStreamIdleTimeoutError(t *testing.T) {
	const idleTimeout = 80 * time.Millisecond
	for _, api := range SupportedAPIs() {
		t.Run(api, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", streamTestContentType(api))
				_, _ = w.Write([]byte(streamTestDelta(api, "x")))
				flushResponse(w)
				select {
				case <-r.Context().Done():
				case <-time.After(2 * time.Second):
				}
			}))
			defer srv.Close()
			c, err := NewClient(ProviderSpec{
				API: api, BaseURL: srv.URL, APIKey: "k",
				Timeout: 2 * time.Second, IdleTimeout: idleTimeout,
			}, "m1")
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			sc := c.(StreamingClient)
			_, err = sc.MessagesStream(context.Background(), Request{
				Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
			}, nil)
			if err == nil {
				t.Fatal("silent stream did not fail")
			}
			if !IsTimeout(err) {
				t.Fatalf("idle timeout not classified: %v", err)
			}
			var te *TimeoutError
			if !errors.As(err, &te) || te.Op != "stream idle" || te.Budget != idleTimeout {
				t.Fatalf("wrong timeout error: %v", err)
			}
			if !strings.Contains(err.Error(), "stream idle timeout") {
				t.Fatalf("error text = %q", err.Error())
			}
			if strings.Contains(err.Error(), "Client.Timeout") {
				t.Fatalf("error leaked total client timeout: %v", err)
			}
		})
	}
	// Without an explicit idle budget the client request budget is used as the
	// idle/header budget, never as a total streaming deadline.
	t.Run("default from client timeout", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(streamTestDelta(APIAnthropicMessages, "x")))
			flushResponse(w)
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}))
		defer srv.Close()
		c := &AnthropicClient{
			BaseURL: srv.URL, APIKey: "k", Model: "m1",
			HTTPClient: &http.Client{Timeout: 120 * time.Millisecond},
		}
		_, err := c.MessagesStream(context.Background(), Request{
			Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
		}, nil)
		if err == nil || !IsTimeout(err) {
			t.Fatalf("default idle timeout error = %v", err)
		}
		if !strings.Contains(err.Error(), "stream idle timeout") || strings.Contains(err.Error(), "Client.Timeout") {
			t.Fatalf("error text = %q", err.Error())
		}
	})
}

func TestStreamContextCancelNotTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(streamTestDelta(APIAnthropicMessages, "x")))
		flushResponse(w)
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	c, err := NewClient(ProviderSpec{API: APIAnthropicMessages, BaseURL: srv.URL, APIKey: "k", Timeout: 2 * time.Second, IdleTimeout: 2 * time.Second}, "m1")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sc := c.(StreamingClient)
	_, err = sc.MessagesStream(ctx, Request{
		Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
	}, func(d Delta) { cancel() })
	if err == nil {
		t.Fatal("canceled stream did not fail")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error = %v, want context.Canceled", err)
	}
	if IsTimeout(err) {
		t.Fatalf("user cancellation classified as timeout: %v", err)
	}
}

func TestMessagesUsesTotalTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		flushResponse(w)
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	c := &AnthropicClient{
		BaseURL: srv.URL, APIKey: "k", Model: "m1",
		HTTPClient: &http.Client{Timeout: 120 * time.Millisecond},
	}
	_, err := c.Messages(context.Background(), Request{
		Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
	})
	if err == nil {
		t.Fatal("non-streaming response longer than total timeout did not fail")
	}
	if !IsTimeout(err) {
		t.Fatalf("non-streaming timeout not classified: %v", err)
	}
	if errors.Is(err, context.Canceled) {
		t.Fatalf("non-streaming timeout reported as cancellation: %v", err)
	}
}

func TestTimeoutErrorNotRetryable(t *testing.T) {
	err := &TimeoutError{Op: "stream idle", Budget: time.Second, Err: context.DeadlineExceeded}
	if Retryable(err) {
		t.Fatalf("stream idle timeout must not be retried: %v", err)
	}
}

func TestHeaderTimeoutRetryable(t *testing.T) {
	err := &TimeoutError{Op: "stream response header", Budget: time.Second, Err: context.DeadlineExceeded}
	if !Retryable(err) {
		t.Fatalf("stream response header timeout must be retryable: %v", err)
	}
}

func TestNextHeaderTimeout(t *testing.T) {
	cases := []struct {
		current, max, want time.Duration
	}{
		{90 * time.Second, 300 * time.Second, 180 * time.Second},
		{180 * time.Second, 300 * time.Second, 300 * time.Second},
		{300 * time.Second, 300 * time.Second, 300 * time.Second},
		{60 * time.Millisecond, 200 * time.Millisecond, 120 * time.Millisecond},
		{50 * time.Millisecond, 80 * time.Millisecond, 80 * time.Millisecond},
		{2 * time.Second, time.Second, 2 * time.Second},
		{0, time.Second, 0},
	}
	for _, tc := range cases {
		if got := nextHeaderTimeout(tc.current, tc.max); got != tc.want {
			t.Errorf("nextHeaderTimeout(%v,%v) = %v, want %v", tc.current, tc.max, got, tc.want)
		}
	}
}

func TestRetryClientHeaderTimeoutEscalatesAndSucceeds(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		if n == 1 {
			select {
			case <-r.Context().Done():
			case <-time.After(150 * time.Millisecond):
			}
			return
		}
		if n != 2 {
			t.Errorf("unexpected request %d", n)
			return
		}
		// The first attempt timed out at 60ms; the escalated budget is 120ms.
		// A 100ms header delay must succeed only when the budget was raised.
		select {
		case <-time.After(100 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", streamTestContentType(APIAnthropicMessages))
		_, _ = w.Write([]byte(streamTestDelta(APIAnthropicMessages, "ok")))
		_, _ = w.Write([]byte(streamTestFinal(APIAnthropicMessages)))
		flushResponse(w)
	}))
	defer srv.Close()
	c, err := NewClient(ProviderSpec{
		API: APIAnthropicMessages, BaseURL: srv.URL, APIKey: "k", Timeout: 60 * time.Millisecond,
	}, "m1")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	rc := c.(*RetryClient)
	rc.MaxRetries = 2
	rc.BaseDelay = time.Millisecond
	rc.HeaderMaxTimeout = 200 * time.Millisecond
	var got []Delta
	resp, err := rc.MessagesStream(context.Background(), Request{
		Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
	}, func(d Delta) { got = append(got, d) })
	if err != nil {
		t.Fatalf("header timeout retry failed: %v", err)
	}
	if requests.Load() != 2 {
		t.Fatalf("requests = %d, want 2", requests.Load())
	}
	if resp.Text() != "ok" || len(got) == 0 {
		t.Fatalf("text=%q deltas=%d", resp.Text(), len(got))
	}
}

func TestRetryClientHeaderTimeoutCapsAndStops(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		select {
		case <-r.Context().Done():
		case <-time.After(150 * time.Millisecond):
		}
	}))
	defer srv.Close()
	c, err := NewClient(ProviderSpec{
		API: APIAnthropicMessages, BaseURL: srv.URL, APIKey: "k", Timeout: 50 * time.Millisecond,
	}, "m1")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	rc := c.(*RetryClient)
	rc.MaxRetries = 3
	rc.BaseDelay = time.Millisecond
	rc.HeaderMaxTimeout = 80 * time.Millisecond
	_, err = rc.MessagesStream(context.Background(), Request{
		Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
	}, nil)
	if err == nil {
		t.Fatal("repeated header timeout did not fail")
	}
	var te *TimeoutError
	if !errors.As(err, &te) || te.Op != "stream response header" || te.Budget != 80*time.Millisecond {
		t.Fatalf("timeout error = %v (te=%+v)", err, te)
	}
	if requests.Load() != 4 {
		t.Fatalf("requests = %d, want 4 (1 + 3 retries)", requests.Load())
	}
	if !strings.Contains(err.Error(), "stream response header timeout after 80ms") {
		t.Fatalf("error text = %q", err.Error())
	}
}

func TestHeaderTimeoutRetryAllProviders(t *testing.T) {
	for _, api := range SupportedAPIs() {
		t.Run(api, func(t *testing.T) {
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := requests.Add(1)
				if n == 1 {
					select {
					case <-r.Context().Done():
					case <-time.After(100 * time.Millisecond):
					}
					return
				}
				w.Header().Set("Content-Type", streamTestContentType(api))
				_, _ = w.Write([]byte(streamTestDelta(api, "x")))
				_, _ = w.Write([]byte(streamTestFinal(api)))
				flushResponse(w)
			}))
			defer srv.Close()
			c, err := NewClient(ProviderSpec{
				API: api, BaseURL: srv.URL, APIKey: "k", Timeout: 30 * time.Millisecond,
			}, "m1")
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			rc := c.(*RetryClient)
			rc.MaxRetries = 1
			rc.BaseDelay = time.Millisecond
			resp, err := rc.MessagesStream(context.Background(), Request{
				Model: "m1", MaxTokens: 100, Messages: []Message{{Role: "user", Content: "hi"}},
			}, nil)
			if err != nil {
				t.Fatalf("header timeout retry failed: %v", err)
			}
			if requests.Load() != 2 || resp.Text() != "x" {
				t.Fatalf("requests=%d text=%q", requests.Load(), resp.Text())
			}
		})
	}
}

// EOF: "stream_timeout_test.go"
