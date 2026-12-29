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
	if got := cfg.DefaultThinkingLevel; got != "xhigh" {
		t.Fatalf("saved default-thinking-level = %q, want xhigh", got)
	}
	if len(cfg.ModelThinkingLevels) != 0 {
		t.Fatalf("model-thinking-levels must stay empty, got %v", cfg.ModelThinkingLevels)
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
	if cfg.DefaultThinkingLevel != "minimal" {
		t.Fatalf("cycle did not persist default-thinking-level: %q", cfg.DefaultThinkingLevel)
	}
	if len(cfg.ModelThinkingLevels) != 0 {
		t.Fatalf("model-thinking-levels must stay empty, got %v", cfg.ModelThinkingLevels)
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
	// The level is global: switching models keeps the active level, while
	// an explicit :level suffix still overrides it.
	_ = s.handleCommand("/thinking low")
	_ = s.handleCommand("/model p1/m2")
	if s.thinking != "low" {
		t.Fatalf("session thinking after model switch = %q, want global low", s.thinking)
	}
	_ = s.handleCommand("/thinking high")
	_ = s.handleCommand("/model p1/m1")
	if s.thinking != "high" {
		t.Fatalf("session thinking after switching back = %q, want global high", s.thinking)
	}
	_ = s.handleCommand("/model p1/m2:minimal")
	if s.thinking != "minimal" {
		t.Fatalf("session thinking after explicit suffix = %q, want minimal", s.thinking)
	}
}

// TestPersistThinkingLevelGlobalWithDottedModel verifies /thinking stores the
// level globally without writing model names into config.yaml, so model ids
// containing dots cannot corrupt the config on the next rewrite.
func TestPersistThinkingLevelGlobalWithDottedModel(t *testing.T) {
	s := registryTestSession(t)
	s.modelRef = "p1/deepseek-v4.1-flash"
	if out := s.handleCommand("/thinking high"); !strings.Contains(out, "saved to config") {
		t.Fatalf("/thinking output = %q", out)
	}
	svc := config.NewService(s.agentDir())
	if _, err := svc.Update(func(c *config.Config) error { c.Theme = "dark"; return nil }); err != nil {
		t.Fatalf("second config update: %v", err)
	}
	cfg, err := svc.Load()
	if err != nil {
		t.Fatalf("reload config after second write: %v", err)
	}
	if cfg.DefaultThinkingLevel != "high" {
		t.Fatalf("default-thinking-level = %q, want high", cfg.DefaultThinkingLevel)
	}
	if len(cfg.ModelThinkingLevels) != 0 {
		t.Fatalf("model-thinking-levels must stay empty, got %v", cfg.ModelThinkingLevels)
	}
}

// EOF: "thinking_level_test.go"
