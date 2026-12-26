// File: "provider_resume.go"

package llm

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"
)

// attemptError records evidence at the adapter, not an inference from an
// absent Response. Unknown or partially read responses fail closed.
type attemptError struct {
	error
	beforeOutput bool
}

func (e *attemptError) Unwrap() error { return e.error }

func beforeOutput(err error) error {
	var evidence *attemptError
	if errors.As(err, &evidence) {
		return err
	}
	return &attemptError{error: err, beforeOutput: true}
}

func afterOutput(err error) error { return &attemptError{error: err} }

// HasResponseOutput reports known response content, not usage or ambiguity.
func HasResponseOutput(resp *Response) bool {
	return resp != nil && len(resp.Content) > 0
}

// OutputStarted reports a visible, buffered or indeterminate response barrier.
// The caller must also track every delta callback.
func OutputStarted(resp *Response, err error) bool {
	var evidence *attemptError
	return HasResponseOutput(resp) || resp != nil && len(resp.Usage) > 0 ||
		errors.As(err, &evidence) && !evidence.beforeOutput
}

// streamFailure retains available usage but does not construct a partial
// tool call. Only a parsed, unambiguous failure before output is replayable.
func streamFailure(resp *Response, err error, barrier bool) (*Response, error) {
	var stream *streamError
	if errors.As(err, &stream) && !barrier && !OutputStarted(resp, err) {
		return resp, beforeOutput(err)
	}
	return resp, afterOutput(err)
}

// partialTextGate collects only text cleared by the textual tool-call gate.
// Its callbacks let core display and persist the same text without replaying it.
func partialTextGate(onDelta DeltaHandler, text *strings.Builder) *textualToolCallStreamGate {
	return newTextualToolCallStreamGate(func(d Delta) {
		text.WriteString(d.Text)
		if onDelta != nil {
			onDelta(d)
		}
	})
}

func keepPartialText(resp *Response, text string) {
	resp.Content = nil
	resp.StopReason = ""
	if text != "" {
		resp.Content = []ContentBlock{{Type: "text", Text: text}}
	}
}

func mixedJSONFailure(resp *Response, err error, barrier bool, onDelta DeltaHandler) (*Response, error) {
	var text strings.Builder
	gate := partialTextGate(onDelta, &text)
	for _, block := range resp.Content {
		if block.Type == "text" {
			if gate.Write(block.Text) != nil {
				break
			}
		}
	}
	// The provider error takes precedence; the gate never emits an envelope.
	_ = gate.Flush()
	keepPartialText(resp, text.String())
	return streamFailure(resp, err, barrier)
}

// ProviderResumeCandidate reports explicit pre-output evidence and the latest
// provider not-before time for a strictly classified transient error.
func ProviderResumeCandidate(err error, now time.Time) (time.Time, bool) {
	var evidence *attemptError
	if !errors.As(err, &evidence) || !evidence.beforeOutput || !resumeTransient(err) {
		return time.Time{}, false
	}
	at, blocked := serverRetryAt(err, now)
	return at, !blocked
}

// ProviderResumeReason returns the closed classification of a transient
// pre-output error. It returns an empty string unless the same evidence and
// classification accepted by ProviderResumeCandidate apply.
func ProviderResumeReason(err error) string {
	var evidence *attemptError
	if !errors.As(err, &evidence) || !evidence.beforeOutput {
		return ""
	}
	reason, ok := resumeTransientReason(err)
	if !ok {
		return ""
	}
	if _, blocked := serverRetryAt(err, time.Now()); blocked {
		return ""
	}
	return reason
}

func resumeTransient(err error) bool {
	_, ok := resumeTransientReason(err)
	return ok
}

func resumeTransientReason(err error) (string, bool) {
	if errors.Is(err, context.Canceled) || IsUsageLimit(err) || hasOverflowMarker(strings.ToLower(err.Error())) {
		return "", false
	}
	var te *TimeoutError
	if errors.As(err, &te) {
		if te.Op == "stream response header" && (te.Err == nil || !permanentProviderMessage(te.Err.Error())) {
			return "header_timeout", true
		}
		return "", false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "", false
	}
	var se *streamError
	if errors.As(err, &se) {
		classification := strings.ToLower(se.Type + " " + se.Code + " " + se.Message)
		if se.terminal() || hasOverflowMarker(classification) || permanentProviderMessage(classification) {
			return "", false
		}
		kind := strings.ToLower(strings.TrimSpace(se.Type))
		if kind == "" {
			kind = strings.ToLower(strings.TrimSpace(se.Code))
		}
		switch kind {
		case "overloaded_error", "service_unavailable", "unavailable":
			return "provider_unavailable", true
		}
		return "", false
	}
	var he *HTTPError
	if errors.As(err, &he) {
		switch he.StatusCode {
		case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			if !he.resumeConflict && !permanentProviderMessage(he.Body) {
				return "provider_unavailable", true
			}
		}
		return "", false
	}
	if permanentProviderMessage(err.Error()) {
		return "", false
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		if dns.IsTimeout || dns.IsTemporary {
			return "network", true
		}
		return "", false
	}
	var netErr *net.OpError
	if errors.As(err, &netErr) && netErr.Op == "dial" && netErr.Timeout() {
		return "network", true
	}
	// Restrict transport recovery to recognized connection failures after the
	// adapter has confirmed that the HTTP call returned no response.
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.EPIPE) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "network", true
	}
	return "", false
}

func permanentProviderMessage(message string) bool {
	lower := strings.ToLower(message)
	for _, marker := range []string{"invalid request", "invalid_request", "invalid_argument", "authentication", "unauthorized", "unauthenticated", "permission", "forbidden", "certificate", "tls", "bad request", "not found", "not_found", "invalid api key", "invalid_api_key"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// ProviderCall keeps the response-header budget of one prepared request. Its
// owner may invoke the short phase once and then make single attempts.
type ProviderCall struct {
	// OnRetryUsage accounts for a discarded response before the short retry.
	// Returning an error stops the retry without returning the response again.
	OnRetryUsage func(*Response, time.Duration) error

	client        MessagesClient
	headerTimeout time.Duration
}

// NewProviderCall prepares per-request attempt state without sending anything.
func NewProviderCall(client MessagesClient) *ProviderCall { return &ProviderCall{client: client} }

type singleProviderAttemptKey struct{}

// Call sends a prepared request, optionally bypassing the short retry phase.
func (p *ProviderCall) Call(ctx context.Context, req Request, onDelta DeltaHandler, single bool) (*Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return nil, context.DeadlineExceeded
	}
	if single {
		ctx = context.WithValue(ctx, singleProviderAttemptKey{}, true)
	}
	if rc, ok := p.client.(*RetryClient); ok {
		retries := rc.retries()
		if single {
			retries = 0
		}
		return rc.call(ctx, req, onDelta, true, retries, &p.headerTimeout, p.OnRetryUsage)
	}
	if sc, ok := p.client.(StreamingClient); ok {
		return sc.MessagesStream(ctx, req, onDelta)
	}
	return p.client.Messages(ctx, req)
}

// EOF: "provider_resume.go"
