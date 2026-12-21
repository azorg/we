// File: "thinking_test.go"

package cmd

import (
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

func TestClampThinkingModelCapability(t *testing.T) {
	cfg := config.Config{Providers: map[string]config.Provider{
		"local": {API: llm.APIOllama, Models: map[string]config.Model{
			"no-think":  {Thinking: false},
			"can-think": {Thinking: true},
		}},
	}}
	cases := []struct {
		name  string
		model string
		level string
		want  string
	}{
		{"flag on unsupported configured model", "no-think", "high", ""},
		{"suffix on unsupported configured model", "no-think", "medium", ""},
		{"supported configured model", "can-think", "high", "high"},
		{"off stays off", "can-think", "off", ""},
		{"invalid level", "can-think", "bogus", ""},
		{"dynamic model preserved", "dynamic", "low", "low"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolved := config.Resolved{Provider: "local", Model: tc.model}
			if got := clampThinking(cfg, resolved, tc.level); got != tc.want {
				t.Fatalf("clampThinking(%q) = %q, want %q", tc.level, got, tc.want)
			}
		})
	}
}

// EOF: "thinking_test.go"
