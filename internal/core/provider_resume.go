// File: "provider_resume.go"

package core

import (
	"context"
	"errors"
	"time"

	"github.com/azorg/we/pkg/redact"
)

// ProviderResumePhase identifies the long phase in retry events.
const ProviderResumePhase = "provider_auto_resume"

// EventRetryReady clears waiting status without counting another retry.
const EventRetryReady EventType = "retry_ready"

// ProviderResumePolicy configures long retries for prepared model requests.
// A zero policy leaves them off for callers that do not opt in.
type ProviderResumePolicy struct {

	// Delay is the initial interval before a long retry.
	Delay time.Duration

	// MaxDelay caps local backoff, not the provider not-before time.
	MaxDelay time.Duration
}

type providerResumeHeadlessKey struct{}

// WithHeadlessProviderResume selects the finite admission window and passes
// that mode through to child turns without changing their parent deadline.
func WithHeadlessProviderResume(ctx context.Context) context.Context {
	return context.WithValue(ctx, providerResumeHeadlessKey{}, true)
}

const providerResumeHeadlessBudget = 15 * time.Minute

type providerResumeWindow struct{ deadline time.Time }

func (p ProviderResumePolicy) enabled() bool {
	return p.Delay > 0 && p.Delay <= p.MaxDelay && p.MaxDelay <= 24*time.Hour
}

func (p ProviderResumePolicy) nextDelay(last time.Duration) time.Duration {
	if last == 0 {
		return p.Delay
	}
	if last > p.MaxDelay/2 {
		return p.MaxDelay
	}
	return min(last*2, p.MaxDelay)
}

type providerResumeRedaction struct {
	enabled bool
	policy  redact.Policy
}

func (a *Agent) recoveryRedaction() providerResumeRedaction {
	return providerResumeRedaction{a.re.Enabled(), a.re.EffectivePolicy()}
}

func (a *Agent) checkProviderResume(usage Usage, redaction providerResumeRedaction) error {
	// If live settings changed, do not resend data authorized/prepared under
	// the previous posture. Never rerun approval or recompute the payload here.
	if a.recoveryRedaction() != redaction {
		return errors.New("core: provider request recovery stopped after redaction policy changed")
	}
	return a.checkSessionLimits(usage)
}

func providerResumeContextErr(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}
	return nil
}

func (w *providerResumeWindow) deadlineFor(ctx context.Context, candidateAt time.Time) time.Time {
	if deadline, ok := ctx.Deadline(); ok {
		return deadline
	}
	if headless, _ := ctx.Value(providerResumeHeadlessKey{}).(bool); headless {
		if w.deadline.IsZero() {
			w.deadline = candidateAt.Add(providerResumeHeadlessBudget)
		}
		return w.deadline
	}
	return time.Time{}
}

func (w *providerResumeWindow) wait(ctx context.Context, candidateAt, at time.Time, delay time.Duration, attempt int, emit func(Event), check func() error) (bool, error) {
	if err := providerResumeContextErr(ctx); err != nil {
		return false, err
	}
	deadline := w.deadlineFor(ctx, candidateAt)
	if local := candidateAt.Add(delay); local.After(at) {
		at = local
	}
	return w.waitUntil(ctx, deadline, at, attempt, emit, check, nil)
}

func (w *providerResumeWindow) waitPlan(ctx context.Context, deadline time.Time, plan recoveryProposalPlan, attempt int, emit func(Event), check func() error) (bool, error) {
	if err := providerResumeContextErr(ctx); err != nil {
		return false, err
	}
	if !plan.deadline.IsZero() && (deadline.IsZero() || plan.deadline.Before(deadline)) {
		deadline = plan.deadline
	}
	return w.waitUntil(ctx, deadline, plan.due, attempt, emit, check, plan.ready)
}

func (w *providerResumeWindow) waitUntil(ctx context.Context, deadline, at time.Time, attempt int, emit func(Event), check func() error, final func(context.Context) bool) (bool, error) {
	if !deadline.IsZero() && !at.Before(deadline) {
		return false, nil
	}
	if check != nil {
		if err := check(); err != nil {
			return false, err
		}
	}
	if err := providerResumeContextErr(ctx); err != nil {
		return false, err
	}
	if !deadline.IsZero() && !time.Now().Before(deadline) {
		return false, nil
	}
	wait := time.Until(at)
	ms := wait.Milliseconds()
	if wait%time.Millisecond > 0 {
		ms++
	}
	emit(Event{Type: EventRetry, RetryPhase: ProviderResumePhase, RetryAttempt: attempt, DelayMs: max(0, ms)})
	err := sleepContext(ctx, time.Until(at))
	emit(Event{Type: EventRetryReady, RetryPhase: ProviderResumePhase})
	if err != nil {
		return false, err
	}
	if err := providerResumeContextErr(ctx); err != nil {
		return false, err
	}
	if !deadline.IsZero() && !time.Now().Before(deadline) {
		return false, nil
	}
	if check != nil {
		if err := check(); err != nil {
			return false, err
		}
	}
	if final != nil && !final(ctx) {
		if err := providerResumeContextErr(ctx); err != nil {
			return false, err
		}
		return false, nil
	}
	// Recheck after callbacks. Do not attach the admission-only deadline to
	// an already admitted call, even while it is waiting for its first byte.
	if err := providerResumeContextErr(ctx); err != nil {
		return false, err
	}
	return deadline.IsZero() || time.Now().Before(deadline), nil
}

// EOF: "provider_resume.go"
