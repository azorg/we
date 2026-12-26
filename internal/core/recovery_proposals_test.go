// File: "recovery_proposals_test.go"

package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type proposalCallback = func(context.Context, recoveryProposalInput) (recoveryProposalReply, error)

func proposalSource(current func(context.Context) bool, calls ...proposalCallback) func(context.Context) (recoveryProposalSnapshot, error) {
	return func(context.Context) (recoveryProposalSnapshot, error) {
		return recoveryProposalSnapshot{current: current, callbacks: calls}, nil
	}
}

func proposalCandidate(now time.Time) recoveryProposalCandidate {
	return recoveryProposalCandidate{
		input:     recoveryProposalInput{reason: recoveryProposalProviderUnavailable, attempt: 2},
		notBefore: now.Add(time.Second),
		deadline:  now.Add(time.Minute),
	}
}

func proposalCurrent(context.Context) bool { return true }

func TestRecoveryProposalsMaximumAndInvalidation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		start := time.Now()
		c := proposalCandidate(start)
		var order []int
		generation := 1
		current := func(context.Context) bool { return generation == 1 }
		call := func(id int, reply recoveryProposalReply) proposalCallback {
			return func(_ context.Context, got recoveryProposalInput) (recoveryProposalReply, error) {
				if got != c.input {
					t.Fatalf("input = %+v, want %+v", got, c.input)
				}
				order = append(order, id)
				time.Sleep(20 * time.Millisecond)
				return reply, nil
			}
		}
		p, err := evaluateRecoveryProposals(ctx, c, proposalSource(current,
			call(1, recoveryProposalReply{kind: recoveryProposalDelay, delayMS: 2_000}),
			call(2, recoveryProposalReply{}),
			call(3, recoveryProposalReply{kind: recoveryProposalDelay, delayMS: 3_000}),
		))
		if err != nil || p.due.Sub(start) != 3*time.Second || !slices.Equal(order, []int{1, 2, 3}) || p.ready(ctx) {
			t.Fatalf("due after %v, calls %v, error %v", p.due.Sub(start), order, err)
		}
		time.Sleep(time.Until(p.due))
		if !p.ready(ctx) {
			t.Fatal("current plan was not ready at due time")
		}
		generation++
		if p.ready(ctx) || len(order) != 3 {
			t.Fatal("stale plan readmitted or re-evaluated")
		}
	})
}

func TestRecoveryProposalsGoPathAndAbstention(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		c := proposalCandidate(time.Now())
		var calls int
		var invalidated bool
		current := func(context.Context) bool { return !invalidated }
		abstain := func(context.Context, recoveryProposalInput) (recoveryProposalReply, error) {
			calls++
			return recoveryProposalReply{}, nil
		}
		shortDelay := func(context.Context, recoveryProposalInput) (recoveryProposalReply, error) {
			return recoveryProposalReply{kind: recoveryProposalDelay, delayMS: 1}, nil
		}
		var plans []recoveryProposalPlan
		for _, source := range []func(context.Context) (recoveryProposalSnapshot, error){nil, proposalSource(current), proposalSource(current, abstain), proposalSource(current, shortDelay)} {
			p, err := evaluateRecoveryProposals(ctx, c, source)
			if err != nil || !p.due.Equal(c.notBefore) {
				t.Fatalf("Go due changed: got %v, want %v, error %v", p.due, c.notBefore, err)
			}
			plans = append(plans, p)
		}
		time.Sleep(time.Until(c.notBefore))
		invalidated = true
		for i, p := range plans {
			if p.ready(ctx) != (i < 2) {
				t.Fatalf("plan %d had wrong dependency on participant generation", i)
			}
		}
		if calls != 1 {
			t.Fatalf("abstentions = %d, want 1", calls)
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if plans[0].ready(canceled) || (recoveryProposalPlan{}).ready(ctx) {
			t.Fatal("canceled or missing plan admitted")
		}
		time.Sleep(time.Until(c.deadline))
		if plans[0].ready(ctx) {
			t.Fatal("plan admitted on hard deadline")
		}
	})
}

func TestRecoveryProposalsRejectInvalidOrDenied(t *testing.T) {
	c := proposalCandidate(time.Now())
	secret := errors.New("private Lua payload")
	for _, tc := range []struct {
		name  string
		reply recoveryProposalReply
		err   error
		want  error
	}{
		{"deny", recoveryProposalReply{kind: recoveryProposalDeny}, nil, errRecoveryProposalDenied},
		{"deny with delay", recoveryProposalReply{kind: recoveryProposalDeny, delayMS: 1}, nil, errRecoveryProposalUnavailable},
		{"abstain with delay", recoveryProposalReply{delayMS: 1}, nil, errRecoveryProposalUnavailable},
		{"unknown", recoveryProposalReply{kind: 255}, nil, errRecoveryProposalUnavailable},
		{"zero", recoveryProposalReply{kind: recoveryProposalDelay}, nil, errRecoveryProposalUnavailable},
		{"too large", recoveryProposalReply{kind: recoveryProposalDelay, delayMS: maxRecoveryProposalDelayMS + 1}, nil, errRecoveryProposalUnavailable},
		{"past deadline", recoveryProposalReply{kind: recoveryProposalDelay, delayMS: maxRecoveryProposalDelayMS}, nil, errRecoveryProposalUnavailable},
		{"callback failed", recoveryProposalReply{}, secret, errRecoveryProposalUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := evaluateRecoveryProposals(context.Background(), c, proposalSource(proposalCurrent,
				func(context.Context, recoveryProposalInput) (recoveryProposalReply, error) { return tc.reply, tc.err }))
			if err != tc.want || !p.due.IsZero() || strings.Contains(err.Error(), secret.Error()) {
				t.Fatalf("plan due %v, error %v", p.due, err)
			}
		})
	}
	var called bool
	unused := func(context.Context, recoveryProposalInput) (recoveryProposalReply, error) {
		called = true
		return recoveryProposalReply{}, nil
	}
	deny := func(context.Context, recoveryProposalInput) (recoveryProposalReply, error) {
		return recoveryProposalReply{kind: recoveryProposalDeny}, nil
	}
	_, err := evaluateRecoveryProposals(context.Background(), c, proposalSource(proposalCurrent, deny, unused))
	if err != errRecoveryProposalDenied || called {
		t.Fatalf("deny did not stop traversal: called=%t, error=%v", called, err)
	}
}

func TestRecoveryProposalsDeadlines(t *testing.T) {
	for _, tc := range []struct {
		name      string
		duration  time.Duration
		count     int
		limit     time.Duration
		wantCalls int
	}{
		{"per callback", 100 * time.Millisecond, 1, time.Minute, 1},
		{"whole walk", 90 * time.Millisecond, 8, time.Minute, 6},
		{"host deadline", 40 * time.Millisecond, 1, 30 * time.Millisecond, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				c := proposalCandidate(start)
				c.notBefore, c.deadline = start, start.Add(tc.limit)
				var entered int
				cb := func(ctx context.Context, _ recoveryProposalInput) (recoveryProposalReply, error) {
					entered++
					select {
					case <-time.After(tc.duration):
					case <-ctx.Done():
					}
					// Even if the callback returns a valid reply at expiration, discard it.
					return recoveryProposalReply{}, nil
				}
				_, err := evaluateRecoveryProposals(context.Background(), c, proposalSource(proposalCurrent, slices.Repeat([]proposalCallback{cb}, tc.count)...))
				wantElapsed := min(tc.limit, maxRecoveryProposalTraversal, time.Duration(tc.count)*tc.duration)
				if err != errRecoveryProposalUnavailable || entered != tc.wantCalls || time.Since(start) != wantElapsed {
					t.Fatalf("elapsed=%v, entered=%d, error=%v", time.Since(start), entered, err)
				}
			})
		})
	}
}

func TestRecoveryProposalsCancellationDuringCallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		entered := make(chan struct{})
		go func() {
			<-entered
			cancel()
		}()
		c := proposalCandidate(time.Now())
		p, err := evaluateRecoveryProposals(ctx, c, proposalSource(proposalCurrent,
			func(ctx context.Context, _ recoveryProposalInput) (recoveryProposalReply, error) {
				close(entered)
				<-ctx.Done()
				return recoveryProposalReply{}, nil
			}))
		if err != errRecoveryProposalUnavailable || p.ready(context.Background()) {
			t.Fatalf("canceled callback produced a usable plan: %+v, %v", p, err)
		}
	})
}

func TestRecoveryProposalsRejectMissingExpiredOrStaleParticipants(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		c := proposalCandidate(time.Now())
		for _, source := range []func(context.Context) (recoveryProposalSnapshot, error){
			proposalSource(nil),
			proposalSource(proposalCurrent, nil),
			proposalSource(proposalCurrent, make([]proposalCallback, maxRecoveryProposalParticipants+1)...),
			func(context.Context) (recoveryProposalSnapshot, error) {
				return recoveryProposalSnapshot{}, errors.New("load failed")
			},
			func(context.Context) (recoveryProposalSnapshot, error) {
				time.Sleep(maxRecoveryProposalTraversal)
				return recoveryProposalSnapshot{current: proposalCurrent}, nil
			},
		} {
			if _, err := evaluateRecoveryProposals(ctx, c, source); err != errRecoveryProposalUnavailable {
				t.Fatalf("got %v, want unavailable", err)
			}
		}
		var called, stale bool
		current := func(context.Context) bool { return !stale }
		_, err := evaluateRecoveryProposals(ctx, c, proposalSource(current,
			func(context.Context, recoveryProposalInput) (recoveryProposalReply, error) {
				stale = true
				return recoveryProposalReply{}, nil
			},
			func(context.Context, recoveryProposalInput) (recoveryProposalReply, error) {
				called = true
				return recoveryProposalReply{}, nil
			},
		))
		if err != errRecoveryProposalUnavailable || called {
			t.Fatalf("stale callback entered=%t, error=%v", called, err)
		}
	})
}

func TestRecoveryProposalsPreflightAndProcessCap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		c := proposalCandidate(time.Now())
		unused := func(context.Context) (recoveryProposalSnapshot, error) {
			t.Error("source entered for a rejected evaluation")
			return recoveryProposalSnapshot{}, nil
		}
		for _, tc := range []recoveryProposalCandidate{
			{input: recoveryProposalInput{reason: "arbitrary", attempt: 1}, notBefore: c.notBefore},
			{input: recoveryProposalInput{reason: c.input.reason}, notBefore: c.notBefore},
			{input: c.input, notBefore: c.deadline, deadline: c.deadline},
		} {
			if _, err := evaluateRecoveryProposals(ctx, tc, unused); err != errRecoveryProposalUnavailable {
				t.Fatalf("invalid candidate returned %v", err)
			}
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := evaluateRecoveryProposals(canceled, c, unused); err != errRecoveryProposalUnavailable {
			t.Fatalf("canceled evaluation returned %v", err)
		}
		gate := make(chan struct{})
		defer close(gate)
		for range maxRecoveryProposalEvaluations {
			go func() {
				_, err := evaluateRecoveryProposals(ctx, c, func(ctx context.Context) (recoveryProposalSnapshot, error) {
					select {
					case <-gate:
					case <-ctx.Done():
					}
					return recoveryProposalSnapshot{current: proposalCurrent}, nil
				})
				if err != nil {
					t.Errorf("held evaluation returned %v", err)
				}
			}()
		}
		synctest.Wait()
		if _, err := evaluateRecoveryProposals(ctx, c, unused); err != errRecoveryProposalUnavailable {
			t.Fatalf("over quota evaluation returned %v", err)
		}
		if _, err := evaluateRecoveryProposals(ctx, c, nil); err != nil {
			t.Fatalf("quota affected independent Go path: %v", err)
		}
	})
}

func TestRecoveryProposalsExportedSource(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		start := time.Now()
		c := proposalCandidate(start)
		var got []RecoveryProposalInput
		sources := 0
		source := RecoveryProposalSource(func(context.Context) (RecoveryProposalSnapshot, error) {
			sources++
			return RecoveryProposalSnapshot{
				Current: proposalCurrent,
				Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(_ context.Context, in RecoveryProposalInput) (RecoveryProposalDecision, error) {
						got = append(got, in)
						return RecoveryProposalDecision{Kind: "delay", DelayMS: 2_000}, nil
					},
					func(_ context.Context, in RecoveryProposalInput) (RecoveryProposalDecision, error) {
						got = append(got, in)
						return RecoveryProposalDecision{Kind: "abstain"}, nil
					},
				},
			}, nil
		})
		p, err := evaluateRecoveryProposals(ctx, c, adaptRecoveryProposalSource(source))
		wantInput := RecoveryProposalInput{Reason: string(recoveryProposalProviderUnavailable), Attempt: 2}
		if err != nil || sources != 1 || !slices.Equal(got, []RecoveryProposalInput{wantInput, wantInput}) || p.due.Sub(start) != 2*time.Second {
			t.Fatalf("due=%v calls=%d inputs=%+v error=%v", p.due.Sub(start), sources, got, err)
		}
		time.Sleep(time.Until(p.due))
		if !p.ready(ctx) {
			t.Fatal("exported plan was not ready at due time")
		}
		p, err = evaluateRecoveryProposals(ctx, c, adaptRecoveryProposalSource(func(context.Context) (RecoveryProposalSnapshot, error) {
			return RecoveryProposalSnapshot{Current: proposalCurrent}, nil
		}))
		if err != nil || !p.due.Equal(c.notBefore) {
			t.Fatalf("empty exported snapshot changed Go due: %v, %v", p.due, err)
		}
		if source := adaptRecoveryProposalSource(nil); source != nil {
			t.Fatal("nil exported source did not preserve Go-only path")
		}
		if p, err := evaluateRecoveryProposals(ctx, c, adaptRecoveryProposalSource(nil)); err != nil || !p.due.Equal(c.notBefore) {
			t.Fatalf("nil exported source changed Go path: %v, %v", p.due, err)
		}
	})
}

func TestRecoveryProposalsExportedStrict(t *testing.T) {
	ctx := context.Background()
	c := proposalCandidate(time.Now())
	for _, tc := range []struct {
		name   string
		source RecoveryProposalSource
		want   error
	}{
		{
			name: "deny",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{Current: proposalCurrent, Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{Kind: "deny"}, nil
					},
				}}, nil
			},
			want: errRecoveryProposalDenied,
		},
		{
			name: "unknown kind",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{Current: proposalCurrent, Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{Kind: "retry"}, nil
					},
				}}, nil
			},
			want: errRecoveryProposalUnavailable,
		},
		{
			name: "delay zero",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{Current: proposalCurrent, Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{Kind: "delay"}, nil
					},
				}}, nil
			},
			want: errRecoveryProposalUnavailable,
		},
		{
			name: "deny with delay",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{Current: proposalCurrent, Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{Kind: "deny", DelayMS: 1}, nil
					},
				}}, nil
			},
			want: errRecoveryProposalUnavailable,
		},
		{
			name: "callback error",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{Current: proposalCurrent, Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){
					func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
						return RecoveryProposalDecision{}, errors.New("private hook failure")
					},
				}}, nil
			},
			want: errRecoveryProposalUnavailable,
		},
		{
			name: "nil callback",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{Current: proposalCurrent, Calls: []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error){nil}}, nil
			},
			want: errRecoveryProposalUnavailable,
		},
		{
			name: "nil current",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{}, nil
			},
			want: errRecoveryProposalUnavailable,
		},
		{
			name: "source error",
			source: func(context.Context) (RecoveryProposalSnapshot, error) {
				return RecoveryProposalSnapshot{}, errors.New("load failed")
			},
			want: errRecoveryProposalUnavailable,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := evaluateRecoveryProposals(ctx, c, adaptRecoveryProposalSource(tc.source))
			if err != tc.want || !p.due.IsZero() {
				t.Fatalf("due=%v error=%v, want %v", p.due, err, tc.want)
			}
		})
	}
	called := false
	tooMany := make([]func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error), maxRecoveryProposalParticipants+1)
	for i := range tooMany {
		tooMany[i] = func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error) {
			called = true
			return RecoveryProposalDecision{}, nil
		}
	}
	_, err := evaluateRecoveryProposals(ctx, c, adaptRecoveryProposalSource(func(context.Context) (RecoveryProposalSnapshot, error) {
		return RecoveryProposalSnapshot{Current: proposalCurrent, Calls: tooMany}, nil
	}))
	if err != errRecoveryProposalUnavailable || called {
		t.Fatalf("too many callbacks: called=%t error=%v", called, err)
	}
}

// EOF: "recovery_proposals_test.go"
