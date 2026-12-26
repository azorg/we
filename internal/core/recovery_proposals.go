// File: "recovery_proposals.go"

package core

import (
	"context"
	"errors"
	"slices"
	"time"
)

// RecoveryProposalInput is the closed, minimal input passed to every
// recovery proposal callback.
type RecoveryProposalInput struct {

	// Reason is the closed transient-error classification (network,
	// header_timeout or provider_unavailable).
	Reason string

	// Attempt is the one-based number of the next long retry attempt.
	Attempt int
}

// RecoveryProposalDecision is one callback's strict decision. The zero value
// abstains; a denial or delay never grants permission to retry.
type RecoveryProposalDecision struct {

	// Kind is "", "abstain", "deny" or "delay"; other values fail closed.
	Kind string

	// DelayMS is the required bounded positive delay for kind "delay".
	DelayMS int64
}

// RecoveryProposalSnapshot is one ordered, immutable snapshot of active
// authorized participants. Current reports whether every captured scope,
// grant and runtime generation remains valid.
type RecoveryProposalSnapshot struct {

	// Current rechecks the captured scope and exact participant identities.
	Current func(context.Context) bool

	// Calls are evaluated once in order; nil entries fail closed.
	Calls []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error)
}

// RecoveryProposalSource supplies the snapshot for one admitted candidate.
// A nil source leaves the Go-only path unchanged; an error fails closed.
type RecoveryProposalSource func(context.Context) (RecoveryProposalSnapshot, error)

var (
	errRecoveryProposalDenied      = errors.New("core: provider recovery proposal denied")
	errRecoveryProposalUnavailable = errors.New("core: provider recovery proposal unavailable")
	recoveryProposalSlots          = make(chan struct{}, maxRecoveryProposalEvaluations)
)

func recoveryProposalReasonFromString(reason string) (recoveryProposalReason, bool) {
	switch recoveryProposalReason(reason) {
	case recoveryProposalNetwork, recoveryProposalHeaderTimeout, recoveryProposalProviderUnavailable:
		return recoveryProposalReason(reason), true
	}
	return "", false
}

func recoveryProposalKindFromString(kind string) (recoveryProposalKind, bool) {
	switch kind {
	case "", "abstain":
		return recoveryProposalAbstain, true
	case "deny":
		return recoveryProposalDeny, true
	case "delay":
		return recoveryProposalDelay, true
	}
	return 0, false
}

// adaptRecoveryProposalSource wraps one exported source without changing the
// private evaluator's strict bounds, deadline or callback semantics.
func adaptRecoveryProposalSource(source RecoveryProposalSource) func(context.Context) (recoveryProposalSnapshot, error) {
	if source == nil {
		return nil
	}
	return func(ctx context.Context) (recoveryProposalSnapshot, error) {
		snapshot, err := source(ctx)
		if err != nil || snapshot.Current == nil || len(snapshot.Calls) > maxRecoveryProposalParticipants {
			return recoveryProposalSnapshot{}, errRecoveryProposalUnavailable
		}
		adapted := recoveryProposalSnapshot{
			current:   snapshot.Current,
			callbacks: make([]func(context.Context, recoveryProposalInput) (recoveryProposalReply, error), len(snapshot.Calls)),
		}
		for i, call := range snapshot.Calls {
			if call == nil {
				continue
			}
			call := call
			adapted.callbacks[i] = func(ctx context.Context, input recoveryProposalInput) (recoveryProposalReply, error) {
				decision, err := call(ctx, RecoveryProposalInput{Reason: string(input.reason), Attempt: input.attempt})
				if err != nil {
					return recoveryProposalReply{}, err
				}
				kind, ok := recoveryProposalKindFromString(decision.Kind)
				if !ok {
					return recoveryProposalReply{}, errRecoveryProposalUnavailable
				}
				return recoveryProposalReply{kind: kind, delayMS: decision.DelayMS}, nil
			}
		}
		return adapted, nil
	}
}

type recoveryProposalReason string

type recoveryProposalInput struct {
	reason  recoveryProposalReason
	attempt int
}

type recoveryProposalCandidate struct {
	input     recoveryProposalInput
	notBefore time.Time
	deadline  time.Time
}

type recoveryProposalKind uint8

type recoveryProposalReply struct {
	kind    recoveryProposalKind
	delayMS int64
}

// The host supplies a single ordered snapshot of granted participants. Current
// checks the captured scope and exact participant identities (grants and runtime
// generations), not just the continued existence of some grant. The snapshot
// must be immutable; source, current and callbacks must honor their contexts.
// None of those functions are allowed to send the provider request.
type recoveryProposalSnapshot struct {
	current   func(context.Context) bool
	callbacks []func(context.Context, recoveryProposalInput) (recoveryProposalReply, error)
}

type recoveryProposalPlan struct {
	due      time.Time
	deadline time.Time
	current  func(context.Context) bool
}

func recoveryProposalExpired(ctx context.Context, deadline time.Time) bool {
	if ctx.Err() != nil || !deadline.IsZero() && !time.Now().Before(deadline) {
		return true
	}
	limit, ok := ctx.Deadline()
	// Context timers need not have delivered cancellation at the exact deadline.
	return ok && !time.Now().Before(limit)
}

// evaluateRecoveryProposals is called only after Go has admitted a candidate.
// A nil source means the Go-only path. A supplied source must distinguish
// authoritative emptiness from failure; zero-valued snapshots fail closed.
func evaluateRecoveryProposals(ctx context.Context, c recoveryProposalCandidate, source func(context.Context) (recoveryProposalSnapshot, error)) (recoveryProposalPlan, error) {
	var plan recoveryProposalPlan
	switch c.input.reason {
	case recoveryProposalNetwork, recoveryProposalHeaderTimeout, recoveryProposalProviderUnavailable:
	default:
		return plan, errRecoveryProposalUnavailable
	}
	if c.input.attempt <= 0 || int64(c.input.attempt) > maxRecoveryProposalAttempt || c.notBefore.IsZero() {
		return plan, errRecoveryProposalUnavailable
	}
	deadline := c.deadline
	if limit, ok := ctx.Deadline(); ok && (deadline.IsZero() || limit.Before(deadline)) {
		deadline = limit
	}
	if recoveryProposalExpired(ctx, deadline) || !deadline.IsZero() && !c.notBefore.Before(deadline) {
		return plan, errRecoveryProposalUnavailable
	}
	plan = recoveryProposalPlan{due: c.notBefore, deadline: deadline}
	if source == nil {
		return plan, nil
	}
	select {
	case recoveryProposalSlots <- struct{}{}:
		defer func() { <-recoveryProposalSlots }()
	default:
		return recoveryProposalPlan{}, errRecoveryProposalUnavailable
	}
	started := time.Now()
	budget := started.Add(maxRecoveryProposalTraversal)
	if !deadline.IsZero() && deadline.Before(budget) {
		budget = deadline
	}
	walk, cancel := context.WithDeadline(ctx, budget)
	defer cancel()
	if recoveryProposalExpired(walk, budget) {
		return recoveryProposalPlan{}, errRecoveryProposalUnavailable
	}
	snapshot, err := source(walk)
	if err != nil || snapshot.current == nil || len(snapshot.callbacks) > maxRecoveryProposalParticipants ||
		recoveryProposalExpired(walk, budget) || !snapshot.current(walk) || recoveryProposalExpired(walk, budget) {
		return recoveryProposalPlan{}, errRecoveryProposalUnavailable
	}
	if len(snapshot.callbacks) == 0 {
		return plan, nil
	}
	var delay time.Duration
	for _, call := range slices.Clone(snapshot.callbacks) {
		reply, err := callRecoveryProposal(walk, c.input, snapshot.current, call)
		if err != nil {
			return recoveryProposalPlan{}, err
		}
		delay = max(delay, reply)
	}
	if !snapshot.current(walk) || recoveryProposalExpired(walk, budget) {
		return recoveryProposalPlan{}, errRecoveryProposalUnavailable
	}
	if at := started.Add(delay); delay > 0 && at.After(plan.due) {
		plan.due = at
	}
	if !deadline.IsZero() && !plan.due.Before(deadline) {
		return recoveryProposalPlan{}, errRecoveryProposalUnavailable
	}
	// An abstention is still a decision by this generation of participants.
	plan.current = snapshot.current
	return plan, nil
}

func callRecoveryProposal(ctx context.Context, input recoveryProposalInput, current func(context.Context) bool, call func(context.Context, recoveryProposalInput) (recoveryProposalReply, error)) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, maxRecoveryProposalCallback)
	defer cancel()
	if call == nil || recoveryProposalExpired(ctx, time.Time{}) || !current(ctx) || recoveryProposalExpired(ctx, time.Time{}) {
		return 0, errRecoveryProposalUnavailable
	}
	reply, err := call(ctx, input)
	if err != nil || recoveryProposalExpired(ctx, time.Time{}) {
		return 0, errRecoveryProposalUnavailable
	}
	switch reply.kind {
	case recoveryProposalAbstain:
		if reply.delayMS == 0 {
			return 0, nil
		}
	case recoveryProposalDeny:
		if reply.delayMS == 0 {
			return 0, errRecoveryProposalDenied
		}
	case recoveryProposalDelay:
		if reply.delayMS >= minRecoveryProposalDelayMS && reply.delayMS <= maxRecoveryProposalDelayMS {
			return time.Duration(reply.delayMS) * time.Millisecond, nil
		}
	}
	return 0, errRecoveryProposalUnavailable
}

// ready is an additional check at Go's final admission point, not a provider
// admission decision. The caller must still check all Go recovery guards and
// serialize admission with lifecycle/policy invalidation.
func (p recoveryProposalPlan) ready(ctx context.Context) bool {
	if p.due.IsZero() || time.Now().Before(p.due) || recoveryProposalExpired(ctx, p.deadline) {
		return false
	}
	if p.current == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, maxRecoveryProposalCallback)
	defer cancel()
	return !recoveryProposalExpired(ctx, p.deadline) && p.current(ctx) && !recoveryProposalExpired(ctx, p.deadline)
}

// EOF: "recovery_proposals.go"
