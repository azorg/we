// File: "retry.go"

package llm

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
)

// streamError is an error event sent by a provider inside a streaming
// response (SSE "error" event or an error chunk in NDJSON/SSE).
type streamError struct {
	// Type is the provider error type/code when available.
	Type string

	// Message is the provider error message.
	Message string
}

// Error implements error, preserving the provider message without secrets.
func (e *streamError) Error() string {
	msg := strings.TrimSpace(e.Message)
	if msg == "" {
		msg = "stream error"
	}
	return "llm: stream error: " + msg
}

// transient reports whether the provider stream error is a transient
// network/overload failure that may be retried before any delta was emitted.
func (e *streamError) transient() bool {
	switch strings.ToLower(strings.TrimSpace(e.Type)) {
	case "invalid_request_error", "authentication_error", "permission_error",
		"not_found_error", "request_too_large", "invalid_argument":
		return false
	case "overloaded_error", "api_error", "rate_limit_error", "server_error",
		"service_unavailable", "unavailable", "timeout", "network_error",
		"connection_error":
		return true
	}
	msg := strings.ToLower(e.Message)
	for _, marker := range []string{
		"invalid request", "invalid_request", "authentication", "unauthorized",
		"permission", "not found", "too large", "bad request",
	} {
		if strings.Contains(msg, marker) {
			return false
		}
	}
	return true
}

// RetryInfo describes one scheduled retry (for UI status indicators).
type RetryInfo struct {
	Attempt int
	Total   int
	Delay   time.Duration
}

type retryCallbackKey struct{}

// WithRetryCallback attaches a callback invoked before each retry sleep.
func WithRetryCallback(ctx context.Context, fn func(RetryInfo)) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, retryCallbackKey{}, fn)
}

func notifyRetry(ctx context.Context, info RetryInfo) {
	if fn, ok := ctx.Value(retryCallbackKey{}).(func(RetryInfo)); ok && fn != nil {
		fn(info)
	}
}

// RetryClient wraps a MessagesClient/StreamingClient with bounded retries for
// transient failures before any response bytes are emitted.
type RetryClient struct {
	// Inner is the wrapped provider client.
	Inner MessagesClient

	// MaxRetries is the number of additional attempts (default 2).
	MaxRetries int

	// BaseDelay is the first backoff delay; subsequent delays double (or 3x).
	BaseDelay time.Duration

	// HeaderMaxTimeout caps escalated response-header timeouts for streaming
	// retries (zero uses DefaultHeaderMaxTimeout).
	HeaderMaxTimeout time.Duration
}

// NewRetryClient wraps inner with the default retry policy.
func NewRetryClient(inner MessagesClient) *RetryClient {
	return &RetryClient{
		Inner: inner, MaxRetries: DefaultMaxRetries, BaseDelay: DefaultRetryBaseDelay,
		HeaderMaxTimeout: DefaultHeaderMaxTimeout,
	}
}

func (c *RetryClient) retries() int {
	if c.MaxRetries < 0 {
		return 0
	}
	return c.MaxRetries
}

func (c *RetryClient) headerMaxTimeout() time.Duration {
	if c.HeaderMaxTimeout > 0 {
		return c.HeaderMaxTimeout
	}
	return DefaultHeaderMaxTimeout
}

// nextHeaderTimeout doubles the previous response-header budget up to the cap.
func nextHeaderTimeout(current, max time.Duration) time.Duration {
	if current <= 0 {
		return 0
	}
	if max <= 0 {
		max = DefaultHeaderMaxTimeout
	}
	if max < current {
		max = current
	}
	if current > max/2 {
		return max
	}
	next := current * 2
	if next > max {
		return max
	}
	return next
}

func (c *RetryClient) delay(attempt int) time.Duration {
	base := c.BaseDelay
	if base <= 0 {
		base = DefaultRetryBaseDelay
	}
	// attempt 0 -> base, 1 -> 2*base, 2 -> 4*base (bounded).
	d := base << attempt
	if d > maxRetryDelay {
		d = maxRetryDelay
	}
	return d
}

func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Retryable reports whether err is a transient provider/network failure that
// may be retried before response bytes are received.
func Retryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	var te *TimeoutError
	if errors.As(err, &te) {
		return te.Op == "stream response header"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var se *streamError
	if errors.As(err, &se) {
		return se.transient()
	}
	var he *HTTPError
	if errors.As(err, &he) {
		switch he.StatusCode {
		case retryStatusTooManyRequests, retryStatusBadGateway, retryStatusUnavailable, retryStatusGatewayTimeout:
			return true
		default:
			return false
		}
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		if errors.Is(ue.Err, context.Canceled) || errors.Is(ue.Err, context.DeadlineExceeded) {
			return false
		}
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	return false
}

// Messages sends req with retries for transient errors.
func (c *RetryClient) Messages(ctx context.Context, req Request) (*Response, error) {
	var lastErr error
	for attempt := 0; attempt <= c.retries(); attempt++ {
		resp, err := c.Inner.Messages(ctx, req)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if !Retryable(err) || attempt == c.retries() {
			return resp, err
		}
		delay := c.delay(attempt)
		notifyRetry(ctx, RetryInfo{Attempt: attempt + 1, Total: c.retries() + 1, Delay: delay})
		if serr := sleepContext(ctx, delay); serr != nil {
			return nil, serr
		}
	}
	return nil, lastErr
}

// MessagesStream streams req with retries only while no delta has been
// emitted. Once any text/thinking delta was delivered, errors are returned
// immediately (no duplicate content).
func (c *RetryClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error) {
	sc, ok := c.Inner.(StreamingClient)
	if !ok {
		return c.Messages(ctx, req)
	}
	var lastErr error
	var headerTimeout time.Duration
	for attempt := 0; attempt <= c.retries(); attempt++ {
		emitted := false
		wrapped := func(d Delta) {
			emitted = true
			if onDelta != nil {
				onDelta(d)
			}
		}
		attemptCtx := ctx
		if headerTimeout > 0 {
			attemptCtx = withHeaderTimeout(ctx, headerTimeout)
		}
		resp, err := sc.MessagesStream(attemptCtx, req, wrapped)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if emitted || !Retryable(err) || attempt == c.retries() {
			return resp, err
		}
		var te *TimeoutError
		if errors.As(err, &te) && te.Op == "stream response header" {
			headerTimeout = nextHeaderTimeout(te.Budget, c.headerMaxTimeout())
		}
		delay := c.delay(attempt)
		notifyRetry(ctx, RetryInfo{Attempt: attempt + 1, Total: c.retries() + 1, Delay: delay})
		if serr := sleepContext(ctx, delay); serr != nil {
			return nil, serr
		}
	}
	return nil, lastErr
}

var _ MessagesClient = (*RetryClient)(nil)
var _ StreamingClient = (*RetryClient)(nil)

// EOF: "retry.go"
