// File: "retry.go"

package llm

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// streamError is an error event sent by a provider inside a streaming
// response (SSE "error" event or an error chunk in NDJSON/SSE).
type streamError struct {
	// Type is the provider error type/status when available.
	Type string

	// Code is the provider's secondary error classification, when present.
	Code string

	// Message is the provider error message.
	Message string

	hints *HTTPError
}

// Error implements error, preserving the provider message without secrets.
func (e *streamError) Error() string {
	msg := strings.TrimSpace(e.Message)
	if msg == "" {
		msg = "stream error"
	}
	return "llm: stream error: " + msg
}

// structuredStatus reads an HTTP status encoded as a provider error code.
func structuredStatus(code string) int {
	if code = strings.TrimSpace(code); len(code) == 3 {
		status, err := strconv.Atoi(code)
		if err == nil && status >= 400 && status < 600 {
			return status
		}
	}
	return 0
}

func usageStatus(status int) bool {
	return status == http.StatusTooManyRequests || status == http.StatusPaymentRequired
}

func terminalStatus(status int) bool {
	return status >= 400 && status < 500 && status != http.StatusRequestTimeout && !usageStatus(status)
}

func terminalStreamKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "invalid_request_error", "authentication_error", "permission_error",
		"not_found_error", "request_too_large", "invalid_argument", "unauthenticated", "permission_denied":
		return true
	}
	return false
}

func (e *streamError) terminal() bool {
	return terminalStatus(structuredStatus(e.Code)) || terminalStreamKind(e.Type) || terminalStreamKind(e.Code)
}

// transient reports whether the provider stream error is a transient
// network/overload failure that may be retried before any delta was emitted.
func (e *streamError) transient() bool {
	if e.terminal() || structuredStatus(e.Code) == http.StatusPaymentRequired {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(e.Type)) {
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

	// MaxServerDelay can lower the 30-second ceiling on server-directed
	// waits in the short phase; zero uses the ceiling.
	MaxServerDelay time.Duration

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
	for attempt > 0 && base <= maxRetryDelay/2 {
		base *= 2
		attempt--
	}
	if attempt > 0 {
		return maxRetryDelay
	}
	return min(base, maxRetryDelay)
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
		if he.structuredTerminal || he.embeddedStatus == http.StatusPaymentRequired {
			return false
		}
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
	return errors.As(err, &ne)
}

// Messages sends req with retries for transient errors.
func (c *RetryClient) Messages(ctx context.Context, req Request) (*Response, error) {
	return c.call(ctx, req, nil, false, c.retries(), new(time.Duration), nil)
}

// MessagesStream streams req with retries only before a delta or partial content.
func (c *RetryClient) MessagesStream(ctx context.Context, req Request, onDelta DeltaHandler) (*Response, error) {
	return c.call(ctx, req, onDelta, true, c.retries(), new(time.Duration), nil)
}

func (c *RetryClient) call(ctx context.Context, req Request, onDelta DeltaHandler, streaming bool, retries int, headerTimeout *time.Duration, onUsage func(*Response, time.Duration) error) (_ *Response, callErr error) {
	sc, ok := c.Inner.(StreamingClient)
	resumeBlocked := false
	defer func() {
		if callErr != nil && resumeBlocked {
			callErr = afterOutput(callErr)
		}
	}()
	for attempt := 0; ; attempt++ {
		if attempt > 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
				return nil, context.DeadlineExceeded
			}
		}
		var resp *Response
		var err error
		start := time.Now()
		emitted := false
		if streaming && ok {
			resp, err = sc.MessagesStream(withHeaderTimeout(ctx, *headerTimeout), req, func(d Delta) {
				emitted = true
				if onDelta != nil {
					onDelta(d)
				}
			})
		} else {
			resp, err = c.Inner.Messages(ctx, req)
		}
		if err == nil {
			return resp, nil
		}
		attemptDur := time.Since(start)
		// The legacy retry stops at delivered output, not at the adapter's
		// fail-closed evidence for long retries. Keep that evidence separately.
		delivered := emitted || HasResponseOutput(resp)
		resumeBlocked = resumeBlocked || delivered || OutputStarted(resp, err)
		if delivered || !Retryable(err) {
			return resp, err
		}
		var te *TimeoutError
		if errors.As(err, &te) && te.Op == "stream response header" {
			*headerTimeout = nextHeaderTimeout(te.Budget, c.headerMaxTimeout())
		}
		if attempt >= retries {
			return resp, err
		}
		now := time.Now()
		at, blocked := serverRetryAt(err, now)
		serverDelay := at.Sub(now)
		cap := maxRetryDelay
		if c.MaxServerDelay > 0 {
			cap = min(cap, c.MaxServerDelay)
		}
		if blocked || serverDelay > cap {
			return resp, err
		}
		delay := max(c.delay(attempt), serverDelay)
		wake := now.Add(delay)
		if deadline, ok := ctx.Deadline(); ok && !wake.Before(deadline) {
			return resp, err
		}
		if err := ctx.Err(); err != nil {
			return resp, err
		}
		// Account for the discarded response before announcing or waiting for a
		// retry, even if a callback or the wait subsequently cancels the call.
		if onUsage != nil && resp != nil && (len(resp.Usage) > 0 || resp.WireBytes > 0) {
			if err := onUsage(resp, attemptDur); err != nil {
				return nil, err
			}
			resp = nil
		}
		if err := ctx.Err(); err != nil {
			return resp, err
		}
		if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
			return resp, context.DeadlineExceeded
		}
		notifyRetry(ctx, RetryInfo{Attempt: attempt + 1, Total: retries + 1, Delay: delay})
		if err := ctx.Err(); err != nil {
			return resp, err
		}
		if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
			return resp, context.DeadlineExceeded
		}
		if serr := sleepContext(ctx, time.Until(wake)); serr != nil {
			return nil, serr
		}
	}
}

var _ MessagesClient = (*RetryClient)(nil)
var _ StreamingClient = (*RetryClient)(nil)

// EOF: "retry.go"
