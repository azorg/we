// File: "retry_status_test.go"

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/redact"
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

func TestProviderResumeStatusIsAddressedAndCleared(t *testing.T) {
	s := &session{busy: true, redaction: redact.NewDefault()}
	wait := core.Event{Type: core.EventRetry, RetryPhase: core.ProviderResumePhase, RetryAttempt: 1, DelayMs: 60000}
	s.handleStreamEvent(wait)
	if !strings.Contains(strings.Join(s.fullFooterLines(80), " "), "Provider unavailable") || !strings.Contains(s.compactFooterLines(45, 15)[0], "Provider unavailable") {
		t.Fatal("main wait not rendered")
	}
	s.handleStreamEvent(core.Event{Type: core.EventRetryReady, RetryPhase: core.ProviderResumePhase})
	if !s.providerRetryAt.IsZero() {
		t.Fatal("main wait not cleared")
	}
	wait.AgentID = "s1"
	s.handleStreamEvent(wait)
	s.observing = "s1"
	if !s.providerRetryAt.IsZero() || !strings.Contains(strings.Join(s.observationFooterLines(80, 24), " "), "Provider unavailable") {
		t.Fatal("child wait not isolated")
	}
	s.handleStreamEvent(core.Event{Type: core.EventRetryReady, RetryPhase: core.ProviderResumePhase, AgentID: "s1"})
	if !s.subagentByID("s1").providerRetryAt.IsZero() {
		t.Fatal("child wait not cleared")
	}
}

// EOF: "retry_status_test.go"
