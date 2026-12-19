// File: "retry.go"

package llm

import (
	"context"
	"errors"
	"net"
	"net/url"
	"time"
)

const (
	// DefaultMaxRetries is the number of retries (total attempts = 1+this).
	DefaultMaxRetries = 2
	// DefaultRetryBaseDelay is the first retry delay (exponential backoff).
	DefaultRetryBaseDelay = 500 * time.Millisecond
)

// RetryClient wraps a MessagesClient/StreamingClient with bounded retries for
// transient failures before any response bytes are emitted.
type RetryClient struct {
	// Inner is the wrapped provider client.
	Inner MessagesClient
	// MaxRetries is the number of additional attempts (default 2).
	MaxRetries int
	// BaseDelay is the first backoff delay; subsequent delays double (or 3x).
	BaseDelay time.Duration
}

// NewRetryClient wraps inner with the default retry policy.
func NewRetryClient(inner MessagesClient) *RetryClient {
	return &RetryClient{Inner: inner, MaxRetries: DefaultMaxRetries, BaseDelay: DefaultRetryBaseDelay}
}

func (c *RetryClient) retries() int {
	if c.MaxRetries < 0 {
		return 0
	}
	return c.MaxRetries
}

func (c *RetryClient) delay(attempt int) time.Duration {
	base := c.BaseDelay
	if base <= 0 {
		base = DefaultRetryBaseDelay
	}
	// attempt 0 -> base, 1 -> 2*base, 2 -> 4*base (bounded).
	d := base << attempt
	if d > 30*time.Second {
		d = 30 * time.Second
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
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var he *HTTPError
	if errors.As(err, &he) {
		switch he.StatusCode {
		case 429, 502, 503, 504:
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
			return nil, err
		}
		if serr := sleepContext(ctx, c.delay(attempt)); serr != nil {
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
	for attempt := 0; attempt <= c.retries(); attempt++ {
		emitted := false
		wrapped := func(d Delta) {
			emitted = true
			if onDelta != nil {
				onDelta(d)
			}
		}
		resp, err := sc.MessagesStream(ctx, req, wrapped)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if emitted || !Retryable(err) || attempt == c.retries() {
			return nil, err
		}
		if serr := sleepContext(ctx, c.delay(attempt)); serr != nil {
			return nil, serr
		}
	}
	return nil, lastErr
}

var _ MessagesClient = (*RetryClient)(nil)
var _ StreamingClient = (*RetryClient)(nil)

// EOF: "retry.go"
