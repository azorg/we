// File: "limits.go"

package llm

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// usageLimitMarkers identify provider quota/usage/rate limit failures in
// error bodies without relying on a single provider's wording.
var usageLimitMarkers = []string{
	"resource_exhausted", "throttling", "rate-limit",
	"usage limit", "usage_limit", "usagelimit",
	"quota", "insufficient_quota", "billing", "credit balance", "credit_balance",
	"spend limit", "budget exceeded", "limit exhausted", "plan does not include",
	"package has expired", "rate limit", "rate_limit", "too many requests",
}

var (
	bodyResetTimestamp = regexp.MustCompile(`(?i)(?:reset|try again|retry)[^0-9]{0,40}(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2}))`)
	bodyResetDuration  = regexp.MustCompile(`(?i)(?:try again|retry|reset)[^0-9]{0,20}in\s+(\d+)\s*(second|minute|hour|day)s?`)
	bodyResetShort     = regexp.MustCompile(`(?i)(?:try again|retry|reset)[^0-9]{0,20}in\s+(\d+)\s*(s|m|h)\b`)
)

func readHTTPError(resp *http.Response) (*Response, error) {
	received := time.Now()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorResponseBody+1))
	out := &Response{WireBytes: len(raw)}
	if err != nil || len(raw) > maxErrorResponseBody {
		// Incomplete diagnostics cannot authorize a long retry. They are not
		// assistant output and do not change the legacy HTTP-status retries.
		return out, httpErrorAt(resp, raw, received)
	}
	return out, beforeOutput(httpErrorAt(resp, raw, received))
}

func newStreamError(h http.Header, received time.Time, kind, message string) error {
	return newStreamErrorWithCode(h, received, kind, "", message)
}

func newStreamErrorWithCode(h http.Header, received time.Time, kind, code, message string) error {
	hints := &HTTPError{}
	parseLimitHeaders(hints, h, received)
	se := &streamError{Type: kind, Code: code, Message: message, hints: hints}
	if IsUsageLimit(se) {
		setBodyResetFallback(hints, message, time.Now())
	}
	return se
}

func httpErrorAt(resp *http.Response, raw []byte, now time.Time) *HTTPError {
	he := &HTTPError{Body: truncateBody(raw)}
	if resp == nil {
		return he
	}
	he.StatusCode = resp.StatusCode
	parseLimitHeaders(he, resp.Header, now)
	body := strings.ToLower(string(raw))
	var envelope struct {
		Error struct {
			Code   json.RawMessage `json:"code"`
			Type   string          `json:"type"`
			Status string          `json:"status"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &envelope) == nil {
		e := envelope.Error
		code := providerErrorCode(e.Code)
		he.embeddedStatus = structuredStatus(code)
		he.structuredTerminal = terminalStatus(he.embeddedStatus) || terminalStreamKind(e.Type) || terminalStreamKind(e.Status) || terminalStreamKind(code)
	}
	he.usageLimit = usageStatus(he.embeddedStatus) || hasUsageLimitMarker(body)
	he.resumeConflict = he.structuredTerminal || hasOverflowMarker(body) || permanentProviderMessage(body)
	setBodyResetFallback(he, string(raw), now)
	return he
}

func setBodyResetFallback(he *HTTPError, body string, now time.Time) {
	if at, blocked := serverRetryAt(he, now); blocked || !at.IsZero() {
		return
	}
	if d, ok := parseBodyResetDelay(body, now); ok {
		he.retryBlocked = d == time.Duration(math.MaxInt64)
		he.ResetAt = now.Add(d)
	}
}

// IsUsageLimit reports whether err represents a provider rate, usage or quota
// limit that may clear after waiting for the provider reset window.
func IsUsageLimit(err error) bool {
	if err == nil {
		return false
	}
	var he *HTTPError
	if errors.As(err, &he) {
		if he.structuredTerminal {
			return false
		}
		return usageStatus(he.StatusCode) || he.usageLimit || hasUsageLimitMarker(strings.ToLower(he.Body))
	}
	var se *streamError
	if errors.As(err, &se) {
		return !se.terminal() && (usageStatus(structuredStatus(se.Code)) || hasUsageLimitMarker(strings.ToLower(se.Type+" "+se.Code+" "+se.Message)))
	}
	return hasUsageLimitMarker(strings.ToLower(err.Error()))
}

func hasUsageLimitMarker(lower string) bool {
	for _, marker := range usageLimitMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// IsContextOverflow reports whether err represents a provider context
// window overflow that can be recovered by compacting history and retrying
// (ADR-0033: boundary classification stays in internal/llm, not core).
func IsContextOverflow(err error) bool {
	if err == nil {
		return false
	}
	var he *HTTPError
	if errors.As(err, &he) {
		if he.StatusCode != httpStatusBadRequest && he.StatusCode != httpStatusPayloadTooLarge && he.StatusCode != httpStatusUnprocessableEntity {
			return false
		}
	}
	return hasOverflowMarker(strings.ToLower(err.Error()))
}

func hasOverflowMarker(lower string) bool {
	for _, marker := range []string{
		"context length", "context_length", "context window", "context_window",
		"too many tokens", "maximum context", "max context", "prompt is too long",
		"input is too long", "token limit", "context overflow",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// UsageLimitRetryDelay returns how long to wait before retrying a usage-limit
// error. The bool result reports whether the provider supplied an explicit
// reset hint; callers may use DefaultUsageLimitWait when it is false.
func UsageLimitRetryDelay(err error, now time.Time) (time.Duration, bool) {
	if !IsUsageLimit(err) {
		return 0, false
	}
	at, blocked := serverRetryAt(err, now)
	if blocked {
		return time.Duration(math.MaxInt64), true
	}
	if !at.IsZero() {
		if !at.After(now) {
			if hasRetryAfter(err) {
				return 0, true
			}
			return usageLimitResetSkew, true
		}
		return at.Sub(now), true
	}
	// Wire errors have already resolved the applicability and time of any
	// body fallback using the original input, not a truncated display string.
	var he *HTTPError
	var se *streamError
	if errors.As(err, &he) && !he.receivedAt.IsZero() || errors.As(err, &se) && se.hints != nil {
		return DefaultUsageLimitWait, false
	}
	if d, ok := parseBodyResetDelay(err.Error(), now); ok {
		return d, true
	}
	return DefaultUsageLimitWait, false
}

// ServerAllowsRetryNow reports whether the provider's not-before time, if
// any, has been reached. An unrepresentable time does not permit a retry.
func ServerAllowsRetryNow(err error, now time.Time) bool {
	at, blocked := serverRetryAt(err, now)
	return !blocked && !at.After(now)
}

func retryHints(err error) *HTTPError {
	var he *HTTPError
	if errors.As(err, &he) {
		return he
	}
	var stream *streamError
	if errors.As(err, &stream) {
		return stream.hints
	}
	return nil
}

func hasRetryAfter(err error) bool {
	h := retryHints(err)
	return h != nil && h.retryAfterPresent
}

// serverRetryAt retains the absolute hint across retry phases. Synthetic
// errors without a receipt timestamp fall back to now.
func serverRetryAt(err error, now time.Time) (time.Time, bool) {
	he := retryHints(err)
	if he == nil {
		return time.Time{}, false
	}
	if he.retryBlocked {
		return time.Time{}, true
	}
	received := he.receivedAt
	if received.IsZero() {
		received = now
	}
	at := he.ResetAt
	if he.RetryAfter > 0 {
		if t := received.Add(he.RetryAfter); t.After(at) {
			at = t
		}
	}
	// time.Sub saturates. Treat a later deadline outside the timer's
	// range as blocked rather than scheduling a truncated wait.
	if at.After(now.Add(time.Duration(math.MaxInt64))) {
		return time.Time{}, true
	}
	return at, false
}

func decimalDelay(v string, unit time.Duration) (delay time.Duration, valid, blocked bool) {
	if v == "" || strings.IndexFunc(v, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return 0, false, false
	}
	v = strings.TrimLeft(v, "0")
	if v == "" {
		return 0, true, false
	}
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil || n > uint64(math.MaxInt64/int64(unit)) {
		return 0, true, true
	}
	return time.Duration(n) * unit, true, false
}

func parseLimitHeaders(he *HTTPError, h http.Header, now time.Time) {
	he.receivedAt = now
	setReset := func(t time.Time) {
		if !t.Before(now) && t.After(he.ResetAt) {
			he.ResetAt = t
		}
	}
	for _, name := range []string{"Retry-After", "Retry-After-Ms"} {
		for _, raw := range h.Values(name) {
			v := strings.TrimSpace(raw)
			unit := time.Millisecond
			if name == "Retry-After" {
				unit = time.Second
				if t, err := http.ParseTime(v); err == nil {
					he.retryAfterPresent = true
					if t.Before(now) {
						// A past Retry-After is satisfied on receipt, not absent.
						t = now
					}
					setReset(t)
					continue
				}
			}
			d, valid, blocked := decimalDelay(v, unit)
			he.retryAfterPresent = he.retryAfterPresent || valid
			if valid && d == 0 && !blocked {
				setReset(now)
			}
			he.retryBlocked = he.retryBlocked || blocked
			he.RetryAfter = max(he.RetryAfter, d)
		}
	}
	for _, name := range []string{
		"X-Ratelimit-Reset", "Anthropic-Ratelimit-Unified-Reset",
		"Anthropic-Ratelimit-Requests-Reset", "Anthropic-Ratelimit-Tokens-Reset",
	} {
		for _, raw := range h.Values(name) {
			v := strings.TrimSpace(raw)
			if _, _, blocked := decimalDelay(v, time.Nanosecond); blocked {
				he.retryBlocked = true
				continue
			}
			if t, ok := parseResetValue(v, now); ok && t.After(now) {
				setReset(t)
			} else if _, blocked := checkedDurationHint(v); blocked {
				he.retryBlocked = true
			}
		}
	}
	for _, name := range []string{"X-Ratelimit-Reset-Requests", "X-Ratelimit-Reset-Tokens"} {
		for _, raw := range h.Values(name) {
			d, blocked := checkedDurationHint(strings.TrimSpace(raw))
			he.retryBlocked = he.retryBlocked || blocked
			he.RetryAfter = max(he.RetryAfter, d)
		}
	}
}

// Check syntactically valid positive Go durations that overflow int64.
var durationHintSyntax = regexp.MustCompile(`^\+?(?:[0-9]+(?:[.][0-9]*)?|[.][0-9]+)(?:ns|us|µs|μs|ms|s|m|h)(?:(?:[0-9]+(?:[.][0-9]*)?|[.][0-9]+)(?:ns|us|µs|μs|ms|s|m|h))*$`)

func checkedDurationHint(v string) (time.Duration, bool) {
	if d, err := time.ParseDuration(v); err == nil {
		return max(0, d), false
	}
	return 0, durationHintSyntax.MatchString(v)
}

func parseResetValue(v string, now time.Time) (time.Time, bool) {
	if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
		if n >= unixMilliThreshold {
			return time.UnixMilli(n), true
		}
		return time.Unix(n, 0), true
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, v); err == nil {
			return t, true
		}
	}
	if d, ok := parseDurationHint(v); ok {
		return now.Add(d), true
	}
	return time.Time{}, false
}

func parseDurationHint(v string) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d, true
	}
	return 0, false
}

func parseBodyResetDelay(body string, now time.Time) (time.Duration, bool) {
	if len(body) > maxUsageLimitBodyHint {
		body = body[:maxUsageLimitBodyHint]
	}
	if m := bodyResetTimestamp.FindStringSubmatch(body); len(m) == 2 {
		if t, err := time.Parse(time.RFC3339Nano, m[1]); err == nil {
			d := t.Sub(now)
			if d <= 0 {
				d = usageLimitResetSkew
			}
			return d, true
		}
	}
	for _, re := range []*regexp.Regexp{bodyResetDuration, bodyResetShort} {
		if m := re.FindStringSubmatch(body); len(m) == 3 {
			unit := time.Second
			switch strings.ToLower(m[2]) {
			case "m", "minute":
				unit = time.Minute
			case "h", "hour":
				unit = time.Hour
			case "day":
				unit = 24 * time.Hour
			}
			d, _, blocked := decimalDelay(m[1], unit)
			if blocked {
				return time.Duration(math.MaxInt64), true
			}
			if d > 0 {
				return d, true
			}
		}
	}
	return 0, false
}

// EOF: "limits.go"
