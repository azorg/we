// File: "thinking_live_test.go"

package cmd

import (
	"context"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

// TestWithLiveThinkingClampsPerModelCapability verifies the TUI executor wraps
// the dynamic thinking source with the resolved model capability clamp on
// every step, and passes through contexts without a source unchanged.
func TestWithLiveThinkingClampsPerModelCapability(t *testing.T) {
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p": {API: "openai-completions", Models: map[string]config.Model{
			"with":    {Thinking: true},
			"without": {Thinking: false},
		}},
	}
	sw := core.NewThinkingSwitch("xhigh")
	base := core.WithThinkingLevel(context.Background(), sw.Level)

	live := core.ThinkingLevelFrom(withLiveThinking(base, cfg, config.Resolved{Provider: "p", Model: "with"}))
	if live == nil || live() != "xhigh" {
		t.Fatalf("thinking model live level missing or not xhigh")
	}
	clamped := core.ThinkingLevelFrom(withLiveThinking(base, cfg, config.Resolved{Provider: "p", Model: "without"}))
	if clamped == nil || clamped() != "" {
		t.Fatalf("non-thinking model live level = %q, want empty clamp", func() string {
			if clamped == nil {
				return "<nil>"
			}
			return clamped()
		}())
	}
	sw.Set("low")
	if got := live(); got != "low" {
		t.Fatalf("live source after switch change = %q, want low", got)
	}
	if core.ThinkingLevelFrom(withLiveThinking(context.Background(), cfg, config.Resolved{Provider: "p", Model: "with"})) != nil {
		t.Fatal("withLiveThinking invented a source without input")
	}
}

// EOF: "thinking_live_test.go"
