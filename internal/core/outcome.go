// File: "outcome.go"

package core

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/azorg/we/internal/llm"
)

// runStats accumulates diagnostics and checkpoint state for one Agent.Run.
type runStats struct {
	started            time.Time
	steps              int
	windows            int
	toolCalls          int
	retries            int
	compactions        int
	tokenContinuations int
	windowProductive   bool
	reason             FinishReason
}

// newRunStats creates the initial per-run diagnostics state.
func newRunStats() *runStats {
	return &runStats{started: time.Now(), windows: 1}
}

// recordCompaction increments the automatic compaction counter after an
// actual compaction changed the message history.
func (a *Agent) recordCompaction() {
	if a.stats != nil {
		a.stats.compactions++
	}
}

// finalizeOutcome builds the typed Result.Outcome for a finished run.
func (a *Agent) finalizeOutcome(stats *runStats, err error) Outcome {
	if stats == nil {
		stats = newRunStats()
	}
	reason := a.classifyOutcome(stats, err)
	out := Outcome{
		Reason:             reason,
		Steps:              stats.steps,
		Windows:            stats.windows,
		ToolCalls:          stats.toolCalls,
		Retries:            stats.retries,
		Compactions:        stats.compactions,
		TokenContinuations: stats.tokenContinuations,
		DurationMs:         time.Since(stats.started).Milliseconds(),
	}
	if err != nil {
		out.Error = a.maskErrorText(err.Error())
	}
	return out
}

// classifyOutcome maps explicit run reasons and typed errors to FinishReason.
func (a *Agent) classifyOutcome(stats *runStats, err error) FinishReason {
	if stats != nil && stats.reason != "" {
		return stats.reason
	}
	if err == nil {
		return FinishCompleted
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, ErrRedactionCancelled) {
		return FinishUserAborted
	}
	if errors.Is(err, context.DeadlineExceeded) {
		if a.opts.SessionMaxDuration > 0 {
			return FinishSessionLimit
		}
		return FinishError
	}
	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "session token limit exceeded"),
		strings.Contains(lower, "session cost limit exceeded"),
		strings.Contains(lower, "session duration limit exceeded"):
		return FinishSessionLimit
	case strings.Contains(lower, "textual tool-call"),
		strings.Contains(lower, "model returned no text content"),
		strings.Contains(lower, "max-tokens continuation limit"),
		strings.Contains(lower, "truncated by max-tokens limit"):
		return FinishProtocolError
	}
	var he *llm.HTTPError
	if errors.As(err, &he) {
		return FinishProviderError
	}
	var te *llm.TimeoutError
	if errors.As(err, &te) {
		return FinishProviderError
	}
	if strings.HasPrefix(lower, "llm:") || strings.Contains(lower, "provider") {
		return FinishProviderError
	}
	return FinishError
}

// maskErrorText applies the configured redaction engine to an outcome error.
func (a *Agent) maskErrorText(text string) string {
	if text == "" {
		return ""
	}
	if a.re != nil {
		return a.re.Mask(text)
	}
	return text
}

// EOF: "outcome.go"
