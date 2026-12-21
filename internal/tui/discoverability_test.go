// File: "discoverability_test.go"

package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/redact"
)

func completionValues(s *session, text string) map[string]bool {
	s.editBuffer = []rune(text)
	s.cursor = len(s.editBuffer)
	s.stopCompletionCycle()
	items := s.computeCompletions()
	out := make(map[string]bool, len(items))
	for _, it := range items {
		out[it.Value] = true
	}
	return out
}

func TestConfigRedactionPolicySetInteractive(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	out := s.handleCommand("/config redaction policy set")
	if strings.Contains(out, "value is required") {
		t.Fatalf("interactive set still errors: %q", out)
	}
	if !strings.Contains(out, "[config] Configuration / Redaction / Policy") ||
		!strings.Contains(out, "value>") || !strings.Contains(out, "(1/3)") {
		t.Fatalf("policy picker output = %q", out)
	}
	view := s.configMenuView()
	if view.Path != "config:redaction.policy" || !view.Editing || len(view.Items) != 3 {
		t.Fatalf("policy picker view = %+v", view)
	}
	// TAB/arrows cycle ask|mask|send without writing yet.
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView().Input; got != "mask" {
		t.Fatalf("TAB policy = %q, want mask", got)
	}
	s.handleKeyName(ctx, "up", 0, nil)
	if got := s.configMenuView().Input; got != "ask" {
		t.Fatalf("Up policy = %q, want ask", got)
	}
	s.handleKeyName(ctx, "down", 0, nil)
	if got := s.configMenuView().Input; got != "mask" {
		t.Fatalf("Down policy = %q, want mask", got)
	}
	if s.redaction.SessionPolicy() != "" || s.cfg.Redaction.EffectivePolicy() != "ask" {
		t.Fatalf("policy applied before scope: session=%q cfg=%q", s.redaction.SessionPolicy(), s.cfg.Redaction.EffectivePolicy())
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	view = s.configMenuView()
	if view.Path != "config:redaction.scope" || !view.Editing || len(view.Items) != 3 {
		t.Fatalf("scope picker view after policy Enter = %+v", view)
	}
	// Default scope is global; TAB wraps to session.
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView().Input; got != "session" {
		t.Fatalf("TAB scope = %q, want session", got)
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("menu did not close after scope apply")
	}
	if s.redaction.SessionPolicy() != redact.PolicyMask {
		t.Fatalf("session policy = %q, want mask", s.redaction.SessionPolicy())
	}
}

func TestConfigRedactionPolicySetInteractiveCancelNoWrite(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	s.handleCommand("/config redaction policy set")
	s.handleKeyName(ctx, "tab", 0, nil)
	s.handleKeyName(ctx, "enter", 0, nil)
	if got := s.configMenuView().Path; got != "config:redaction.scope" {
		t.Fatalf("scope path = %q", got)
	}
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("Esc did not close redaction picker")
	}
	if s.redaction.SessionPolicy() != "" || s.cfg.Redaction.EffectivePolicy() != "ask" {
		t.Fatalf("cancel wrote policy: session=%q cfg=%q", s.redaction.SessionPolicy(), s.cfg.Redaction.EffectivePolicy())
	}
}

func TestConfigRedactionPolicySetCompletion(t *testing.T) {
	s := setupTestSession(t)
	for _, want := range []string{"ask", "mask", "send"} {
		if !completionValues(s, "/config redaction policy set ")[want] {
			t.Errorf("missing policy completion %q: %v", want, completionValues(s, "/config redaction policy set "))
		}
	}
	for _, want := range []string{"session", "project", "global"} {
		if !completionValues(s, "/config redaction policy set mask ")[want] {
			t.Errorf("missing scope completion %q: %v", want, completionValues(s, "/config redaction policy set mask "))
		}
	}
	has := completionValues(s, "/config redaction policy ")
	if !has["show"] || !has["set"] {
		t.Errorf("policy completions = %v", has)
	}
}

func TestConfigRedactionPolicySetInteractiveLineMode(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	out := s.handleCommand("/config redaction policy set")
	if !strings.Contains(out, "value>") {
		t.Fatalf("line-mode policy picker = %q", out)
	}
	s.submit(ctx, "tab")
	if got := s.configMenuView().Input; got != "mask" {
		t.Fatalf("line-mode TAB policy = %q, want mask", got)
	}
	s.submit(ctx, "enter")
	if got := s.configMenuView().Path; got != "config:redaction.scope" {
		t.Fatalf("line-mode scope path = %q", got)
	}
	s.submit(ctx, "tab")
	if got := s.configMenuView().Input; got != "session" {
		t.Fatalf("line-mode TAB scope = %q, want session", got)
	}
	s.submit(ctx, "enter")
	if s.cfgMenu != nil || s.redaction.SessionPolicy() != redact.PolicyMask {
		t.Fatalf("line-mode apply: menu=%v session=%q", s.cfgMenu != nil, s.redaction.SessionPolicy())
	}
}

func TestTUICompletionPathsNoDeadEnds(t *testing.T) {
	// Every token offered by the redaction completion path must either apply
	// immediately or open the next interactive picker (REQ-TUI-037).
	for _, token := range []string{"status", "policy", "reset", "preview"} {
		s := setupTestSession(t)
		out := s.handleCommand("/config redaction " + token)
		if strings.Contains(out, "error:") {
			t.Errorf("offered /config redaction %s dead-ended: %q", token, out)
		}
		if token == "preview" && s.cfgMenu == nil {
			t.Errorf("preview did not open text input: %q", out)
		}
	}
	for _, token := range []string{"show", "set"} {
		s := setupTestSession(t)
		out := s.handleCommand("/config redaction policy " + token)
		if strings.Contains(out, "error:") {
			t.Errorf("offered policy %s dead-ended: %q", token, out)
		}
		if token == "set" && (s.cfgMenu == nil || s.configMenuView().Path != "config:redaction.policy") {
			t.Errorf("policy set did not open picker: %q", out)
		}
	}
	for _, value := range []string{"ask", "mask", "send"} {
		s := setupTestSession(t)
		out := s.handleCommand("/config redaction policy set " + value)
		if strings.Contains(out, "error:") {
			t.Errorf("offered policy value %s dead-ended: %q", value, out)
			continue
		}
		// An explicit value with omitted scope applies to global directly;
		// when scoped interactively, the next screen is the scope picker.
		if s.cfgMenu != nil && s.configMenuView().Path != "config:redaction.scope" {
			t.Errorf("policy value %s opened unexpected menu: %+v", value, s.configMenuView())
		}
	}
	for _, scope := range []string{"session", "project", "global"} {
		s := setupTestSession(t)
		out := s.handleCommand("/config redaction policy set mask " + scope)
		if strings.Contains(out, "error:") || !strings.Contains(out, "redaction policy mask set ("+scope+")") {
			t.Errorf("offered scope %s dead-ended: %q", scope, out)
		}
	}
	for _, scope := range []string{"session", "project", "global", "all"} {
		s := setupTestSession(t)
		out := s.handleCommand("/config redaction reset " + scope)
		if strings.Contains(out, "error:") {
			t.Errorf("offered reset scope %s dead-ended: %q", scope, out)
		}
	}
}

// EOF: "discoverability_test.go"
