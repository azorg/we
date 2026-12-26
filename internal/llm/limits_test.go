// File: "limits_test.go"

package llm

import (
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

func TestDecimalDelayBounds(t *testing.T) {
	for _, tc := range []struct {
		input   string
		unit    time.Duration
		want    time.Duration
		valid   bool
		blocked bool
	}{
		{"9223372036854775807", time.Nanosecond, 1<<63 - 1, true, false},
		{"9223372036854775808", time.Nanosecond, 0, true, true},
		{"18446744073709551616", time.Second, 0, true, true},
		{"0009223372036", time.Second, 9223372036 * time.Second, true, false},
		{"9223372037", time.Second, 0, true, true},
		{"000", time.Millisecond, 0, true, false},
		{"+1", time.Second, 0, false, false},
		{"-1", time.Second, 0, false, false},
		{"1", -time.Second, 0, true, true},
		{"1", 0, 0, true, true},
	} {
		got, valid, blocked := decimalDelay(tc.input, tc.unit)
		if got != tc.want || valid != tc.valid || blocked != tc.blocked {
			t.Errorf("decimalDelay(%q, %v) = (%v, %t, %t), want (%v, %t, %t)",
				tc.input, tc.unit, got, valid, blocked, tc.want, tc.valid, tc.blocked)
		}
	}
}

func TestNewHTTPErrorParsesRetryAndResetHeaders(t *testing.T) {
	now := time.Now()
	resp := &http.Response{
		StatusCode: 429,
		Header: http.Header{
			"Retry-After": {"120"},
		},
	}
	he := httpErrorAt(resp, []byte(`{"error":{"message":"rate limit"}}`), now)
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
	he = httpErrorAt(resp, []byte(`{"error":{"message":"usage limit reached"}}`), now)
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

func TestUsageLimitRetryAfterSatisfiedIsExplicit(t *testing.T) {
	past := time.Unix(0, 0).UTC().Format(http.TimeFormat)
	for _, tc := range []struct {
		name   string
		header http.Header
		body   string
		delay  time.Duration
		known  bool
	}{
		{"absent", nil, "busy", DefaultUsageLimitWait, false},
		{"invalid", http.Header{"Retry-After": {"invalid"}}, "busy", DefaultUsageLimitWait, false},
		{"invalid uses body", http.Header{"Retry-After": {"invalid"}}, "busy; retry in 5 minutes", 5 * time.Minute, true},
		{"zero seconds", http.Header{"Retry-After": {"0"}}, "busy; retry in 5 minutes", 0, true},
		{"zero milliseconds", http.Header{"Retry-After-Ms": {"0"}}, "busy; retry in 5 minutes", 0, true},
		{"past date", http.Header{"Retry-After": {past}}, "busy; retry in 5 minutes", 0, true},
		{"later reset wins", http.Header{"Retry-After": {"0"}, "X-Ratelimit-Reset-Requests": {"2s"}}, "busy", 2 * time.Second, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				clock := time.Now()
				he := httpErrorAt(&http.Response{StatusCode: http.StatusTooManyRequests, Header: tc.header}, []byte(tc.body), clock)
				se := newStreamErrorWithCode(tc.header, clock, "overloaded_error", "429", tc.body)
				for _, err := range []error{he, se} {
					if delay, known := UsageLimitRetryDelay(err, clock); delay != tc.delay || known != tc.known {
						t.Fatalf("%T delay=%v known=%v, want %v, %v", err, delay, known, tc.delay, tc.known)
					}
				}
			})
		})
	}
}

// EOF: "limits_test.go"
