// File: "thinking.go"

package cmd

import (
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

// clampThinking returns the thinking level that may be sent to the provider
// for the resolved model. An explicitly configured model without the
// thinking capability clamps any requested level to off (empty), matching
// the model metadata contract. Dynamic/legacy models without metadata keep
// the requested level for backward-compatible flag/env-only usage.
func clampThinking(cfg config.Config, resolved config.Resolved, level string) string {
	normalized := llm.NormalizeThinking(level)
	if normalized == "" || normalized == "off" {
		return ""
	}
	if p, ok := cfg.Providers[resolved.Provider]; ok {
		if m, ok := p.Models[resolved.Model]; ok && !m.Thinking {
			return ""
		}
	}
	return normalized
}

// EOF: "thinking.go"
