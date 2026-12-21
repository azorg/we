// File: "limits.go"

package llm

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// usageLimitMarkers identify provider quota/usage/rate limit failures in
// error bodies without relying on a single provider's wording.
var usageLimitMarkers = []string{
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

// newHTTPError builds a safe HTTPError and extracts retry/reset hints from
// response headers and body without exposing secrets.
func newHTTPError(resp *http.Response, raw []byte) *HTTPError {
	he := &HTTPError{StatusCode: 0, Body: truncateBody(raw)}
	if resp == nil {
		return he
	}
	now := time.Now()
	he.StatusCode = resp.StatusCode
	parseLimitHeaders(he, resp.Header, now)
	if he.ResetAt.IsZero() && he.RetryAfter <= 0 {
		if d, ok := parseBodyResetDelay(string(raw), now); ok {
			he.RetryAfter = d
		}
	}
	return he
}

// IsUsageLimit reports whether err represents a provider rate, usage or quota
// limit that may clear after waiting for the provider reset window.
func IsUsageLimit(err error) bool {
	if err == nil {
		return false
	}
	var he *HTTPError
	if errors.As(err, &he) {
		if he.StatusCode == httpStatusPaymentRequired {
			return true
		}
		if he.StatusCode == retryStatusTooManyRequests {
			return true
		}
		lower := strings.ToLower(he.Body)
		for _, marker := range usageLimitMarkers {
			if strings.Contains(lower, marker) {
				return true
			}
		}
		return false
	}
	lower := strings.ToLower(err.Error())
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
	lower := strings.ToLower(err.Error())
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
	var he *HTTPError
	if errors.As(err, &he) {
		if !he.ResetAt.IsZero() {
			d := he.ResetAt.Sub(now)
			if d <= 0 {
				d = usageLimitResetSkew
			}
			return d, true
		}
		if he.RetryAfter > 0 {
			return he.RetryAfter, true
		}
	}
	if d, ok := parseBodyResetDelay(err.Error(), now); ok {
		return d, true
	}
	return DefaultUsageLimitWait, false
}

func parseLimitHeaders(he *HTTPError, h http.Header, now time.Time) {
	if h == nil {
		return
	}
	if v := strings.TrimSpace(h.Get("Retry-After")); v != "" {
		if secs, err := strconv.ParseInt(v, 10, 64); err == nil && secs > 0 {
			he.RetryAfter = time.Duration(secs) * time.Second
		} else if t, err := http.ParseTime(v); err == nil && t.After(now) {
			he.ResetAt = t
		}
	}
	if v := strings.TrimSpace(h.Get("retry-after-ms")); v != "" {
		if ms, err := strconv.ParseInt(v, 10, 64); err == nil && ms > 0 {
			he.RetryAfter = time.Duration(ms) * time.Millisecond
		}
	}
	for _, name := range []string{
		"x-ratelimit-reset", "anthropic-ratelimit-unified-reset",
		"anthropic-ratelimit-requests-reset", "anthropic-ratelimit-tokens-reset",
	} {
		if v := strings.TrimSpace(h.Get(name)); v != "" {
			if t, ok := parseResetValue(v, now); ok && t.After(now) && (he.ResetAt.IsZero() || t.After(he.ResetAt)) {
				he.ResetAt = t
			}
		}
	}
	for _, name := range []string{"x-ratelimit-reset-requests", "x-ratelimit-reset-tokens"} {
		if v := strings.TrimSpace(h.Get(name)); v != "" {
			if d, ok := parseDurationHint(v); ok && d > he.RetryAfter {
				he.RetryAfter = d
			}
		}
	}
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
	unit := time.Second
	if m := bodyResetDuration.FindStringSubmatch(body); len(m) == 3 {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > 0 {
			switch strings.ToLower(m[2]) {
			case "minute":
				unit = time.Minute
			case "hour":
				unit = time.Hour
			case "day":
				unit = 24 * time.Hour
			}
			return time.Duration(n) * unit, true
		}
	}
	if m := bodyResetShort.FindStringSubmatch(body); len(m) == 3 {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > 0 {
			switch strings.ToLower(m[2]) {
			case "m":
				unit = time.Minute
			case "h":
				unit = time.Hour
			}
			return time.Duration(n) * unit, true
		}
	}
	return 0, false
}

// EOF: "limits.go"
