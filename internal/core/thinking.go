// File: "thinking.go"

package core

import (
	"context"
	"sync/atomic"
)

// ThinkingSwitch is a thread-safe thinking level shared between the TUI command
// loop and a run in flight: the agent reads it before every model request, so
// /thinking during Working applies to the remaining steps of the current Run.
type ThinkingSwitch struct {
	level atomic.Value
}

// NewThinkingSwitch returns a switch with the given initial level.
func NewThinkingSwitch(level string) *ThinkingSwitch {
	sw := &ThinkingSwitch{}
	sw.level.Store(level)
	return sw
}

// Level returns the current requested thinking level; safe for concurrent use.
func (s *ThinkingSwitch) Level() string {
	if s == nil {
		return ""
	}
	v, _ := s.level.Load().(string)
	return v
}

// Set updates the requested thinking level; safe for concurrent use.
func (s *ThinkingSwitch) Set(level string) {
	if s == nil {
		return
	}
	s.level.Store(level)
}

type thinkingLevelKey struct{}

// WithThinkingLevel attaches a dynamic thinking level source to ctx. The agent
// loop calls it before every model request; the returned value takes precedence
// over Options.Thinking for that step.
func WithThinkingLevel(ctx context.Context, fn func() string) context.Context {
	if ctx == nil || fn == nil {
		return ctx
	}
	return context.WithValue(ctx, thinkingLevelKey{}, fn)
}

// ThinkingLevelFrom returns the dynamic thinking level source carried by ctx,
// or nil when only the static Options.Thinking value applies.
func ThinkingLevelFrom(ctx context.Context) func() string {
	if ctx == nil {
		return nil
	}
	fn, _ := ctx.Value(thinkingLevelKey{}).(func() string)
	return fn
}

// thinkingLevelForStep resolves the thinking level sent to the provider for
// one model request: the dynamic source from ctx wins over the frozen option.
func thinkingLevelForStep(ctx context.Context, fallback string) string {
	if src := ThinkingLevelFrom(ctx); src != nil {
		return src()
	}
	return fallback
}

// EOF: "thinking.go"
