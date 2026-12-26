// File: "agent_model.go"

package core

import (
	"context"
	"strings"
	"time"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/compaction"
	"github.com/azorg/we/pkg/redact"
)

// callProvider runs the short phase or one admitted retry. Legacy recovery
// guards known output; long recovery also guards empty callbacks and ambiguous
// or buffered output. Streamed text remains masked for history and decoded
// for display.
func (a *Agent) callProvider(ctx context.Context, outbound llm.Request, calls *llm.ProviderCall, single bool, emit func(Event)) (resp *llm.Response, callDur time.Duration, emitted, resumeBlocked bool, rawText, shownText string, err error) {
	var textDec, thinkDec *redact.StreamDecoder
	var raw, shown strings.Builder
	flushText := func() {
		if textDec == nil {
			return
		}
		rest := textDec.Flush()
		if rest == "" {
			return
		}
		shown.WriteString(rest)
		emit(Event{Type: EventTextDelta, Delta: rest})
		a.emitExtension("message_update", map[string]any{"type": "text", "delta": rest})
		a.emitExtension("provider_stream_event", map[string]any{"type": "text", "delta": rest})
	}
	onDelta := func(d llm.Delta) {
		resumeBlocked = true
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
		raw.WriteString(d.Text)
		if textDec == nil {
			textDec = a.re.StreamDecoder()
		}
		if out := textDec.Write(d.Text); out != "" {
			shown.WriteString(out)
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
	resp, err = calls.Call(retryCtx, outbound, onDelta, single)
	emitted = emitted || llm.HasResponseOutput(resp)
	resumeBlocked = resumeBlocked || llm.OutputStarted(resp, err)
	callDur = time.Since(start)
	if err != nil {
		flushText()
		return resp, callDur, emitted, resumeBlocked, raw.String(), shown.String(), err
	}
	flushText()
	if thinkDec != nil {
		if rest := thinkDec.Flush(); rest != "" {
			emit(Event{Type: EventThinkingDelta, Delta: rest})
			a.emitExtension("message_update", map[string]any{"type": "thinking", "delta": rest})
			a.emitExtension("provider_stream_event", map[string]any{"type": "thinking", "delta": rest})
		}
	}
	return resp, callDur, emitted, resumeBlocked, raw.String(), shown.String(), nil
}

// contextOverflowError delegates provider overflow classification to the
// LLM boundary (ADR-0033; no string-based provider policy in core).
func contextOverflowError(err error) bool {
	return llm.IsContextOverflow(err)
}

// compactForOverflow folds the oldest messages once so the next provider call
// can fit after a context-overflow error.
func (a *Agent) compactForOverflow(ctx context.Context, emit func(Event)) (bool, error) {
	a.emitExtension("session_before_compact", map[string]any{
		"messages": len(a.messages), "context_window": a.opts.ContextWindow,
		"reason": "overflow", "keep_recent_tokens": a.opts.CompactionKeepRecentTokens,
	})
	res, _, err := a.opts.RequestAppenders.Compact(ctx, a.messages, compaction.Options{KeepRecentTokens: a.opts.CompactionKeepRecentTokens}, "overflow", a.opts.ContextWindow)
	if err != nil {
		return false, err
	}
	if res.Removed <= 0 {
		a.emitExtension("session_compact_failed", map[string]any{"reason": "overflow", "messages": len(a.messages)})
		return false, nil
	}
	a.messages = res.Messages
	a.recordCompaction()
	if emit != nil {
		emit(Event{
			Type:          EventCompact,
			Delta:         "overflow",
			ContextTokens: estimateContextTokens(a.messages),
		})
	}
	a.emitExtension("session_compact", map[string]any{
		"removed": res.Removed, "kept": res.Kept, "messages": len(a.messages), "reason": "overflow",
	})
	return true, nil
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
