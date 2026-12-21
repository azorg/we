// File: "tps.go"

package tui

import (
	"fmt"
	"time"

	"github.com/azorg/we/internal/config"
)

// tokenRateSample is one estimated output-token increment at a point in time.
type tokenRateSample struct {
	at     time.Time
	tokens int
}

// tokenRateTracker accumulates streamed output tokens in a sliding window.
type tokenRateTracker struct {
	samples      []tokenRateSample
	pendingBytes int
	totalTokens  int
}

// Reset clears accumulated streaming samples for a new request.
func (t *tokenRateTracker) Reset() {
	*t = tokenRateTracker{}
}

// AddBytes estimates output tokens from streamed text/thinking bytes using
// the same 4-bytes-per-token estimate as the iteration counters and records
// only the increment implied by cumulative rounding.
func (t *tokenRateTracker) AddBytes(now time.Time, n int, window time.Duration) {
	if n <= 0 {
		return
	}
	t.prune(now, window)
	t.pendingBytes += n
	total := (t.pendingBytes + 3) / 4
	delta := total - t.totalTokens
	if delta <= 0 {
		return
	}
	t.totalTokens = total
	t.samples = append(t.samples, tokenRateSample{at: now, tokens: delta})
}

// Rate returns the output token rate over the trailing window ending at now.
// The denominator is the observed span from the earliest retained sample to
// now, capped at window, so a fresh stream reports its current rate. When no
// tokens remain in the window or elapsed time is non-positive, ok is false.
func (t *tokenRateTracker) Rate(now time.Time, window time.Duration) (float64, bool) {
	if window <= 0 {
		return 0, false
	}
	t.prune(now, window)
	if len(t.samples) == 0 {
		return 0, false
	}
	elapsed := now.Sub(t.samples[0].at)
	if elapsed <= 0 {
		return 0, false
	}
	if elapsed > window {
		elapsed = window
	}
	total := 0
	for _, sample := range t.samples {
		total += sample.tokens
	}
	if total <= 0 {
		return 0, false
	}
	return float64(total) / elapsed.Seconds(), true
}

func (t *tokenRateTracker) prune(now time.Time, window time.Duration) {
	if window <= 0 || len(t.samples) == 0 {
		return
	}
	cutoff := now.Add(-window)
	drop := 0
	for drop < len(t.samples) && t.samples[drop].at.Before(cutoff) {
		drop++
	}
	if drop == 0 {
		return
	}
	if drop == len(t.samples) {
		t.samples = nil
		return
	}
	t.samples = t.samples[drop:]
}

func (s *session) tpsWindow() time.Duration {
	n := s.cfg.TpsWindowSeconds
	if n < config.MinTpsWindowSeconds || n > config.MaxTpsWindowSeconds {
		n = config.DefaultTpsWindowSeconds
	}
	return time.Duration(n) * time.Second
}

func (s *session) tokenRateText(now time.Time) string {
	rate, ok := s.tps.Rate(now, s.tpsWindow())
	if !ok || rate <= 0 {
		return ""
	}
	return formatTokenRate(rate)
}

func formatTokenRate(rate float64) string {
	return fmt.Sprintf("%.1ftok/s", rate)
}

// EOF: "tps.go"
