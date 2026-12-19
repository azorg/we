// File: "retry_test.go"

package llm_test

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
)

type fakeRetryClient struct {
	calls        int
	failures     []error
	stream       bool
	emitOnError  bool
	streamErrors []error
}

func (f *fakeRetryClient) Messages(_ context.Context, _ llm.Request) (*llm.Response, error) {
	i := f.calls
	f.calls++
	if i < len(f.failures) && f.failures[i] != nil {
		return nil, f.failures[i]
	}
	return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}, nil
}

func (f *fakeRetryClient) MessagesStream(_ context.Context, _ llm.Request, onDelta llm.DeltaHandler) (*llm.Response, error) {
	i := f.calls
	f.calls++
	if i < len(f.streamErrors) && f.streamErrors[i] != nil {
		if f.emitOnError && onDelta != nil {
			onDelta(llm.Delta{Type: "text", Text: "chunk"})
		}
		return nil, f.streamErrors[i]
	}
	if f.stream && onDelta != nil {
		onDelta(llm.Delta{Type: "text", Text: "chunk"})
	}
	return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}, nil
}

func TestRetryMessagesTransient(t *testing.T) {
	inner := &fakeRetryClient{failures: []error{
		&llm.HTTPError{StatusCode: 429, Body: "rate"},
		&llm.HTTPError{StatusCode: 503, Body: "busy"},
	}}
	c := &llm.RetryClient{Inner: inner, MaxRetries: 2, BaseDelay: time.Millisecond}
	resp, err := c.Messages(context.Background(), llm.Request{})
	if err != nil || resp.Text() != "ok" || inner.calls != 3 {
		t.Fatalf("resp=%v err=%v calls=%d", resp, err, inner.calls)
	}
}

func TestRetryMessagesNonRetryableAndExhausted(t *testing.T) {
	inner := &fakeRetryClient{failures: []error{&llm.HTTPError{StatusCode: 400, Body: "bad"}}}
	c := &llm.RetryClient{Inner: inner, MaxRetries: 2, BaseDelay: time.Millisecond}
	if _, err := c.Messages(context.Background(), llm.Request{}); err == nil || inner.calls != 1 {
		t.Fatalf("400 retry err=%v calls=%d", err, inner.calls)
	}
	inner = &fakeRetryClient{failures: []error{
		&llm.HTTPError{StatusCode: 502}, &llm.HTTPError{StatusCode: 504}, &llm.HTTPError{StatusCode: 429},
	}}
	c = &llm.RetryClient{Inner: inner, MaxRetries: 2, BaseDelay: time.Millisecond}
	if _, err := c.Messages(context.Background(), llm.Request{}); err == nil || inner.calls != 3 {
		t.Fatalf("exhausted err=%v calls=%d", err, inner.calls)
	}
	// Network errors are retryable; canceled contexts are not.
	netErr := &url.Error{Op: "Post", URL: "http://x", Err: errors.New("connection refused")}
	inner = &fakeRetryClient{failures: []error{netErr}}
	c = &llm.RetryClient{Inner: inner, MaxRetries: 2, BaseDelay: time.Millisecond}
	if _, err := c.Messages(context.Background(), llm.Request{}); err != nil || inner.calls != 2 {
		t.Fatalf("network retry err=%v calls=%d", err, inner.calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	inner = &fakeRetryClient{failures: []error{&llm.HTTPError{StatusCode: 503}}}
	c = &llm.RetryClient{Inner: inner, MaxRetries: 2, BaseDelay: time.Second}
	if _, err := c.Messages(ctx, llm.Request{}); err == nil || inner.calls != 1 {
		t.Fatalf("canceled retry err=%v calls=%d", err, inner.calls)
	}
	// Context cancellation during backoff stops retries.
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	inner = &fakeRetryClient{failures: []error{&llm.HTTPError{StatusCode: 503}, &llm.HTTPError{StatusCode: 503}}}
	c = &llm.RetryClient{Inner: inner, MaxRetries: 2, BaseDelay: time.Second}
	if _, err := c.Messages(ctx, llm.Request{}); err == nil || inner.calls != 1 {
		t.Fatalf("backoff cancel err=%v calls=%d", err, inner.calls)
	}
}

func TestRetryStreamingOnlyBeforeDelta(t *testing.T) {
	// Retry succeeds before any delta.
	inner := &fakeRetryClient{stream: true, streamErrors: []error{&llm.HTTPError{StatusCode: 503}, nil}}
	c := &llm.RetryClient{Inner: inner, MaxRetries: 2, BaseDelay: time.Millisecond}
	var deltas []string
	resp, err := c.MessagesStream(context.Background(), llm.Request{}, func(d llm.Delta) { deltas = append(deltas, d.Text) })
	if err != nil || len(deltas) != 1 || deltas[0] != "chunk" || inner.calls != 2 || resp == nil {
		t.Fatalf("pre-delta retry err=%v deltas=%v calls=%d", err, deltas, inner.calls)
	}
	// After a delta is emitted, an error must not be retried (no duplicates).
	inner = &fakeRetryClient{stream: true, emitOnError: true, streamErrors: []error{errors.New("stream broke"), nil}}
	inner.calls = 0
	c = &llm.RetryClient{Inner: inner, MaxRetries: 2, BaseDelay: time.Millisecond}
	deltas = nil
	_, err = c.MessagesStream(context.Background(), llm.Request{}, func(d llm.Delta) { deltas = append(deltas, d.Text) })
	if err == nil || inner.calls != 1 || len(deltas) != 1 {
		t.Fatalf("post-delta err=%v calls=%d deltas=%v", err, inner.calls, deltas)
	}
}

// EOF: "retry_test.go"
