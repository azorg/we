// File: "thinking_level_test.go"

package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

// TestThinkingCommandDuringWorkingAppliesToCurrentRun covers the live /thinking
// regression: a level change while a run is Working publishes to the switch of
// the run in flight, so the context the executor already holds reports the new
// level on its next model step.
func TestThinkingCommandDuringWorkingAppliesToCurrentRun(t *testing.T) {
	s := registryTestSession(t)
	s.setThinkingLevel("off")
	runCtx := s.requestContext(context.Background())
	if got := core.ThinkingLevelFrom(runCtx)(); got != "off" {
		t.Fatalf("run context level = %q, want off", got)
	}
	s.busy = true
	out := s.handleCommand("/thinking xhigh")
	if !strings.Contains(out, "thinking: xhigh") || !strings.Contains(out, "next model step") {
		t.Fatalf("/thinking during Working = %q", out)
	}
	if !strings.Contains(out, "saved to config") {
		t.Fatalf("/thinking output missing config save: %q", out)
	}
	if core.ThinkingLevelFrom(runCtx)() != "xhigh" {
		t.Fatal("run context did not pick up /thinking during Working")
	}
	if s.thinking != "xhigh" {
		t.Fatalf("session thinking = %q, want xhigh", s.thinking)
	}
	cfg, err := config.NewService(s.agentDir()).Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if got := cfg.ModelThinkingLevels["p1/m1"]; got != "xhigh" {
		t.Fatalf("saved model-thinking-levels = %v, want p1/m1=xhigh", cfg.ModelThinkingLevels)
	}
}

// TestCycleThinkingUpdatesLiveSwitchAndPersists verifies Shift+Tab (cycle)
// uses the same live switch and per-model persistence as /thinking.
func TestCycleThinkingUpdatesLiveSwitchAndPersists(t *testing.T) {
	s := registryTestSession(t)
	s.setThinkingLevel("off")
	if got, err := s.cycleThinking(1); err != nil || got != "minimal" {
		t.Fatalf("cycle thinking = %q, %v, want minimal", got, err)
	}
	if got := s.thinkingSwitch.Level(); got != "minimal" {
		t.Fatalf("switch level = %q, want minimal", got)
	}
	cfg, err := config.NewService(s.agentDir()).Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.ModelThinkingLevels["p1/m1"] != "minimal" {
		t.Fatalf("cycle did not persist model-thinking-levels: %v", cfg.ModelThinkingLevels)
	}
}

// TestEffectiveModelRefOverridesSuffixAndColonModel verifies /thinking wins
// over an explicit model suffix and works for model ids containing a colon.
func TestEffectiveModelRefOverridesSuffixAndColonModel(t *testing.T) {
	cases := []struct {
		name, modelRef, thinking, want string
	}{
		{"plain", "p1/m1", "low", "p1/m1:low"},
		{"off", "p1/m1", "off", "p1/m1"},
		{"override suffix", "p1/m1:high", "xhigh", "p1/m1:xhigh"},
		{"colon model id", "ollama/gpt-oss:20b", "high", "ollama/gpt-oss:20b:high"},
		{"colon model off", "ollama/gpt-oss:20b", "off", "ollama/gpt-oss:20b"},
	}
	for _, tc := range cases {
		s := &session{modelRef: tc.modelRef, thinking: tc.thinking}
		if got := s.effectiveModelRef(); got != tc.want {
			t.Errorf("%s: effectiveModelRef = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestModelSelectSuffixUpdatesThinking verifies an explicit :level in /model
// becomes the active session level (and live switch) instead of stale state.
func TestModelSelectSuffixUpdatesThinking(t *testing.T) {
	s := registryTestSession(t)
	s.setThinkingLevel("off")
	out := s.handleCommand("/model p1/m1:low")
	if !strings.Contains(out, "model: p1/m1:low") {
		t.Fatalf("/model p1/m1:low = %q", out)
	}
	if s.thinking != "low" {
		t.Fatalf("session thinking = %q, want low", s.thinking)
	}
	if got := s.thinkingSwitch.Level(); got != "low" {
		t.Fatalf("switch level = %q, want low", got)
	}
	// A level saved for one model is restored when switching back to it.
	_ = s.handleCommand("/thinking low")
	_ = s.handleCommand("/model p1/m2")
	_ = s.handleCommand("/thinking high")
	if s.thinking != "high" {
		t.Fatalf("session thinking = %q, want high", s.thinking)
	}
	_ = s.handleCommand("/model p1/m1")
	if s.thinking != "low" {
		t.Fatalf("session thinking after switching back = %q, want saved low", s.thinking)
	}
}

// EOF: "thinking_level_test.go"
