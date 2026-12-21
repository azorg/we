// File: "limits_test.go"

package llm

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestNewHTTPErrorParsesRetryAndResetHeaders(t *testing.T) {
	now := time.Now()
	resp := &http.Response{
		StatusCode: 429,
		Header: http.Header{
			"Retry-After": {"120"},
		},
	}
	he := newHTTPError(resp, []byte(`{"error":{"message":"rate limit"}}`))
	if he.RetryAfter != 120*time.Second {
		t.Errorf("RetryAfter = %v, want 2m", he.RetryAfter)
	}
	if !IsUsageLimit(he) {
		t.Errorf("429 rate limit not classified as usage limit")
	}

	resp = &http.Response{
		StatusCode: 429,
		Header: http.Header{
			"Anthropic-Ratelimit-Unified-Reset": {now.Add(3 * time.Minute).UTC().Format(time.RFC3339)},
		},
	}
	he = newHTTPError(resp, []byte(`{"error":{"message":"usage limit reached"}}`))
	if he.ResetAt.IsZero() || he.ResetAt.Sub(now) < 2*time.Minute {
		t.Errorf("ResetAt = %v (now %v)", he.ResetAt, now)
	}
	delay, known := UsageLimitRetryDelay(he, now)
	if !known || delay < 2*time.Minute || delay > 4*time.Minute {
		t.Errorf("UsageLimitRetryDelay = %v known=%v", delay, known)
	}
}

func TestUsageLimitClassificationAndBodyReset(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	he := &HTTPError{StatusCode: 429, Body: "You have reached your usage limit. Try again in 5 minutes."}
	if !IsUsageLimit(he) {
		t.Fatal("usage-limit body not detected")
	}
	delay, known := UsageLimitRetryDelay(he, now)
	if !known || delay != 5*time.Minute {
		t.Errorf("body reset delay = %v known=%v, want 5m", delay, known)
	}

	he = &HTTPError{StatusCode: 400, Body: "insufficient_quota: credit balance is too low"}
	if !IsUsageLimit(he) {
		t.Error("quota body not classified as usage limit")
	}
	if _, known := UsageLimitRetryDelay(he, now); known {
		t.Error("quota error without reset hint should not report known delay")
	}

	he = &HTTPError{StatusCode: 400, Body: "invalid request: max_tokens too large"}
	if IsUsageLimit(he) {
		t.Error("invalid request wrongly classified as usage limit")
	}
	if _, known := UsageLimitRetryDelay(he, now); known {
		t.Error("non-usage error reported a reset delay")
	}
	if IsUsageLimit(errors.New("connection refused")) {
		t.Error("network error wrongly classified as usage limit")
	}
}

func TestUsageLimitRetryDelayResetInPastUsesSkew(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	he := &HTTPError{StatusCode: 429, Body: "rate limit", ResetAt: now.Add(-time.Minute)}
	delay, known := UsageLimitRetryDelay(he, now)
	if !known || delay != usageLimitResetSkew {
		t.Errorf("past reset delay = %v known=%v, want %v", delay, known, usageLimitResetSkew)
	}
}

// EOF: "limits_test.go"
