// File: "retry_status_test.go"

package tui

import (
	"testing"
	"time"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/redact"
)

func TestStreamRetryEventUpdatesAndClearsStatus(t *testing.T) {
	s := &session{redaction: redact.NewDefault(), mode: core.PermissionChat}
	s.handleStreamEvent(core.Event{Type: core.EventRetry, RetryAttempt: 1, RetryTotal: 3, DelayMs: 2000})
	if s.retryAttempt != 1 || s.retryTotal != 3 || s.retryDelay != 2*time.Second {
		t.Fatalf("retry status = %d/%d/%v", s.retryAttempt, s.retryTotal, s.retryDelay)
	}
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, Delta: "ok"})
	if s.retryTotal != 0 || s.retryAttempt != 0 || s.retryDelay != 0 {
		t.Fatalf("retry status not cleared after delta: %d/%d/%v", s.retryAttempt, s.retryTotal, s.retryDelay)
	}
	s.handleStreamEvent(core.Event{Type: core.EventRetry, RetryAttempt: 2, RetryTotal: 3, DelayMs: 1000})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "done"})
	if s.retryTotal != 0 {
		t.Fatalf("retry status not cleared after turn end: %+v", s.retryTotal)
	}
}

// EOF: "retry_status_test.go"
