// File: "agent_model.go"

package core

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/pkg/compaction"
)

// callProvider performs one streaming or non-streaming provider call and
// returns whether any delta was emitted (used to decide overflow recovery).
func (a *Agent) callProvider(ctx context.Context, outbound llm.Request, emit func(Event)) (resp *llm.Response, callDur time.Duration, emitted bool, err error) {
	var textDec, thinkDec *redact.StreamDecoder
	onDelta := func(d llm.Delta) {
		if d.Text == "" {
			return
		}
		emitted = true
		if d.Type == "thinking" {
			if thinkDec == nil {
				thinkDec = a.re.StreamDecoder()
			}
			if out := thinkDec.Write(d.Text); out != "" {
				emit(Event{Type: EventThinkingDelta, Delta: out})
				a.emitExtension("message_update", map[string]any{"type": "thinking", "delta": out})
				a.emitExtension("provider_stream_event", map[string]any{"type": "thinking", "delta": out})
			}
			return
		}
		if textDec == nil {
			textDec = a.re.StreamDecoder()
		}
		if out := textDec.Write(d.Text); out != "" {
			emit(Event{Type: EventTextDelta, Delta: out})
			a.emitExtension("message_update", map[string]any{"type": "text", "delta": out})
			a.emitExtension("provider_stream_event", map[string]any{"type": "text", "delta": out})
		}
	}
	retryCtx := llm.WithRetryCallback(ctx, func(info llm.RetryInfo) {
		emit(Event{
			Type:         EventRetry,
			RetryAttempt: info.Attempt,
			RetryTotal:   info.Total,
			DelayMs:      info.Delay.Milliseconds(),
		})
	})
	start := time.Now()
	if sc, ok := a.opts.Client.(llm.StreamingClient); ok {
		resp, err = sc.MessagesStream(retryCtx, outbound, onDelta)
	} else {
		resp, err = a.opts.Client.Messages(retryCtx, outbound)
	}
	callDur = time.Since(start)
	if err != nil {
		return resp, callDur, emitted, err
	}
	if textDec != nil {
		if rest := textDec.Flush(); rest != "" {
			emit(Event{Type: EventTextDelta, Delta: rest})
			a.emitExtension("message_update", map[string]any{"type": "text", "delta": rest})
			a.emitExtension("provider_stream_event", map[string]any{"type": "text", "delta": rest})
		}
	}
	if thinkDec != nil {
		if rest := thinkDec.Flush(); rest != "" {
			emit(Event{Type: EventThinkingDelta, Delta: rest})
			a.emitExtension("message_update", map[string]any{"type": "thinking", "delta": rest})
			a.emitExtension("provider_stream_event", map[string]any{"type": "thinking", "delta": rest})
		}
	}
	return resp, callDur, emitted, nil
}

// contextOverflowError reports whether a provider error looks like a context
// window overflow that can be recovered by compacting history and retrying.
func contextOverflowError(err error) bool {
	if err == nil {
		return false
	}
	var he *llm.HTTPError
	if errors.As(err, &he) {
		if he.StatusCode != 400 && he.StatusCode != 413 && he.StatusCode != 422 {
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

// compactForOverflow folds the oldest messages once so the next provider call
// can fit after a context-overflow error.
func (a *Agent) compactForOverflow() bool {
	a.emitExtension("session_before_compact", map[string]any{
		"messages": len(a.messages), "context_window": a.opts.ContextWindow,
		"reason": "overflow", "keep_recent_tokens": a.opts.CompactionKeepRecentTokens,
	})
	res := compaction.Compact(a.messages, compaction.Options{KeepRecentTokens: a.opts.CompactionKeepRecentTokens})
	if res.Removed <= 0 {
		a.emitExtension("session_compact_failed", map[string]any{"reason": "overflow", "messages": len(a.messages)})
		return false
	}
	a.messages = res.Messages
	a.emitExtension("session_compact", map[string]any{
		"removed": res.Removed, "kept": res.Kept, "messages": len(a.messages), "reason": "overflow",
	})
	return true
}

// sleepContext waits for d or returns early when ctx is canceled.
func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// EOF: "agent_model.go"
