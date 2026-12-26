// File: "timeout.go"

package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

// TimeoutError classifies a timeout of a bounded request/stream phase.
type TimeoutError struct {
	// Op describes the timed-out phase (for example "stream idle").
	Op string

	// Budget is the configured timeout for the phase.
	Budget time.Duration

	// Err is the underlying timeout cause.
	Err error
}

// Error implements error.
func (e *TimeoutError) Error() string {
	if e.Budget > 0 {
		return fmt.Sprintf("%s timeout after %s", e.Op, e.Budget)
	}
	return e.Op + " timeout"
}

// Unwrap returns the underlying cause for errors.Is/errors.As.
func (e *TimeoutError) Unwrap() error {
	return e.Err
}

// Timeout reports that the error is a timeout.
func (e *TimeoutError) Timeout() bool {
	return true
}

// IsTimeout reports whether err is a classified timeout. User context
// cancellation (context.Canceled) is not a timeout.
func IsTimeout(err error) bool {
	if err == nil {
		return false
	}
	var te *TimeoutError
	if errors.As(err, &te) {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// streamBody wraps a streaming response body and bounds silence between
// reads by an idle timeout. When the idle timer fires it cancels the request
// context so the blocked body read unblocks and returns a classified error.
type streamBody struct {
	body   io.ReadCloser
	cancel context.CancelFunc
	idle   *idleTimer
}

// Read reads from the underlying body, resetting the idle timer on progress.
func (b *streamBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	if n > 0 {
		b.idle.reset()
	}
	if err != nil && b.idle.expired() {
		return n, &TimeoutError{Op: "stream idle", Budget: b.idle.timeout, Err: context.DeadlineExceeded}
	}
	return n, err
}

// Close stops the idle timer, releases the request context and closes the body.
func (b *streamBody) Close() error {
	b.idle.stop()
	err := b.body.Close()
	b.cancel()
	return err
}

// idleTimer fires once when reset is not called within timeout.
type idleTimer struct {
	mu      sync.Mutex
	timeout time.Duration
	parent  context.Context
	cancel  context.CancelFunc
	timer   *time.Timer
	gen     uint64
	fired   bool
	stopped bool
}

func newIdleTimer(parent context.Context, cancel context.CancelFunc, timeout time.Duration) *idleTimer {
	t := &idleTimer{timeout: timeout, parent: parent, cancel: cancel}
	t.reset()
	return t
}

func (t *idleTimer) reset() {
	t.mu.Lock()
	if t.stopped || t.fired {
		t.mu.Unlock()
		return
	}
	t.gen++
	gen := t.gen
	if t.timer != nil {
		t.timer.Stop()
	}
	t.timer = time.AfterFunc(t.timeout, func() { t.fire(gen) })
	t.mu.Unlock()
}

func (t *idleTimer) fire(gen uint64) {
	t.mu.Lock()
	if t.stopped || t.fired || gen != t.gen || t.parent.Err() != nil {
		t.mu.Unlock()
		return
	}
	t.fired = true
	t.mu.Unlock()
	t.cancel()
}

func (t *idleTimer) stop() {
	t.mu.Lock()
	t.stopped = true
	if t.timer != nil {
		t.timer.Stop()
	}
	t.mu.Unlock()
}

func (t *idleTimer) expired() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.fired
}

type headerTimeoutKey struct{}

// withHeaderTimeout overrides the streaming response-header budget for one
// request attempt (used by RetryClient escalation).
func withHeaderTimeout(ctx context.Context, timeout time.Duration) context.Context {
	if timeout <= 0 {
		return ctx
	}
	return context.WithValue(ctx, headerTimeoutKey{}, timeout)
}

// headerTimeoutOverride returns the per-attempt response-header budget, if any.
func headerTimeoutOverride(ctx context.Context) time.Duration {
	if timeout, ok := ctx.Value(headerTimeoutKey{}).(time.Duration); ok && timeout > 0 {
		return timeout
	}
	return 0
}

// doStreamRequest performs one streaming HTTP request without a total client
// timeout. Connect/TLS/response-header phases are bounded on the transport,
// active response body reads are bounded by the idle timeout between reads,
// and user cancellation remains plain context cancellation.
func doStreamRequest(ctx context.Context, base *http.Client, req *http.Request, connectTimeout, idleTimeout time.Duration) (*http.Response, error) {
	if base == nil {
		base = defaultHTTPClient(nil)
	}
	budget := base.Timeout
	if budget <= 0 {
		budget = DefaultHTTPTimeout
	}
	if connectTimeout <= 0 {
		connectTimeout = budget
	}
	if idleTimeout <= 0 {
		idleTimeout = budget
	}
	headerBudget := budget
	if override := headerTimeoutOverride(ctx); override > 0 {
		headerBudget = override
	}
	streamClient := *base
	streamClient.Timeout = 0
	streamClient.Transport = streamTransport(base.Transport, connectTimeout, headerBudget)
	if ctx.Value(singleProviderAttemptKey{}) == true {
		// An admitted long retry may send only the prepared POST to its
		// original endpoint. Do not follow redirects or replay the body.
		streamClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		req = req.Clone(ctx)
		req.GetBody = nil
	}
	var received, written atomic.Bool
	trace := &httptrace.ClientTrace{
		WroteRequest:         func(info httptrace.WroteRequestInfo) { written.Store(info.Err == nil) },
		GotFirstResponseByte: func() { received.Store(true) },
	}
	reqCtx, cancel := context.WithCancel(httptrace.WithClientTrace(ctx, trace))
	resp, err := streamClient.Do(req.WithContext(reqCtx))
	if err != nil {
		cancel()
		if received.Load() || resp != nil {
			return nil, afterOutput(err)
		}
		if ctx.Err() == nil && written.Load() && isResponseHeaderTimeout(err) {
			return nil, &TimeoutError{Op: "stream response header", Budget: headerBudget, Err: err}
		}
		return nil, err
	}
	idle := newIdleTimer(ctx, cancel, idleTimeout)
	resp.Body = &streamBody{body: resp.Body, cancel: cancel, idle: idle}
	return resp, nil
}

func isResponseHeaderTimeout(err error) bool {
	var ue *url.Error
	if !errors.As(err, &ue) {
		return false
	}
	var ne net.Error
	if !errors.As(ue.Err, &ne) || !ne.Timeout() {
		return false
	}
	// net/http does not export its HTTP/1 and HTTP/2 header timer errors.
	// Match those causes exactly; a generic timeout after a write is not proof.
	switch ue.Err.Error() {
	case "net/http: timeout awaiting response headers", "http2: timeout awaiting response headers":
		return true
	}
	return false
}

// streamTransport clones a standard transport and applies connect/TLS/header
// budgets; non-standard transports are returned unchanged.
func streamTransport(rt http.RoundTripper, connectTimeout, headerTimeout time.Duration) http.RoundTripper {
	offline := false
	if wrapper, ok := rt.(offlineTransport); ok {
		offline = true
		rt = wrapper.base
	}
	if rt == nil {
		rt = http.DefaultTransport
	}
	tr, ok := rt.(*http.Transport)
	if !ok || tr == nil {
		if offline {
			return offlineTransport{base: rt}
		}
		return rt
	}
	clone := tr.Clone()
	origDial := clone.DialContext
	if connectTimeout > 0 {
		clone.TLSHandshakeTimeout = connectTimeout
		clone.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			dctx, cancel := context.WithTimeout(ctx, connectTimeout)
			defer cancel()
			if origDial != nil {
				return origDial(dctx, network, addr)
			}
			return (&net.Dialer{Timeout: connectTimeout}).DialContext(dctx, network, addr)
		}
	}
	if headerTimeout > 0 {
		clone.ResponseHeaderTimeout = headerTimeout
	}
	if offline {
		return offlineTransport{base: clone}
	}
	return clone
}

// EOF: "timeout.go"
