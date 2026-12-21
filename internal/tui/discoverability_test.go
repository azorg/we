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

// TestConfigRedactionPolicyScopePickerInteractive covers the canonical TUI
// grammar (BUG 0067): bare `/redaction policy` prints the policy and
// `/redaction policy <ask|mask|send>` opens the interactive scope picker.
func TestConfigRedactionPolicyScopePickerInteractive(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	if out := s.handleCommand("/redaction policy"); !strings.Contains(out, "policy: ask") || s.cfgMenu != nil {
		t.Fatalf("bare /redaction policy = %q menu=%v", out, s.cfgMenu != nil)
	}
	out := s.handleCommand("/redaction policy mask")
	if strings.Contains(out, "error:") {
		t.Fatalf("policy scope picker errored: %q", out)
	}
	if !strings.Contains(out, "[config] Configuration / Redaction / Scope") ||
		!strings.Contains(out, "value>") || !strings.Contains(out, "(1/3)") {
		t.Fatalf("scope picker output = %q", out)
	}
	view := s.configMenuView()
	if view.Path != "config:redaction.scope" || !view.Editing || len(view.Items) != 3 {
		t.Fatalf("scope picker view = %+v", view)
	}
	// TAB/arrows cycle session|project|global without writing yet.
	s.handleKeyName(ctx, "tab", 0, nil)
	if got := s.configMenuView().Input; got != "session" {
		t.Fatalf("TAB scope = %q, want session", got)
	}
	if s.redaction.SessionPolicy() != "" || s.cfg.Redaction.EffectivePolicy() != "ask" {
		t.Fatalf("policy applied before Enter: session=%q cfg=%q", s.redaction.SessionPolicy(), s.cfg.Redaction.EffectivePolicy())
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("menu did not close after scope apply")
	}
	if s.redaction.SessionPolicy() != redact.PolicyMask {
		t.Fatalf("session policy = %q, want mask", s.redaction.SessionPolicy())
	}
}

func TestConfigRedactionPolicyScopePickerCancelNoWrite(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	s.handleCommand("/redaction policy send")
	if got := s.configMenuView().Path; got != "config:redaction.scope" {
		t.Fatalf("scope path = %q", got)
	}
	s.handleKeyName(ctx, "escape", 0, nil)
	if s.cfgMenu != nil {
		t.Fatalf("Esc did not close redaction scope picker")
	}
	if s.redaction.SessionPolicy() != "" || s.cfg.Redaction.EffectivePolicy() != "ask" {
		t.Fatalf("cancel wrote policy: session=%q cfg=%q", s.redaction.SessionPolicy(), s.cfg.Redaction.EffectivePolicy())
	}
}

func TestConfigRedactionPolicySetCompletion(t *testing.T) {
	s := setupTestSession(t)
	for _, want := range []string{"ask", "mask", "send"} {
		if !completionValues(s, "/redaction policy ")[want] {
			t.Errorf("missing policy completion %q: %v", want, completionValues(s, "/redaction policy "))
		}
	}
	for _, want := range []string{"session", "project", "global"} {
		if !completionValues(s, "/redaction policy mask ")[want] {
			t.Errorf("missing scope completion %q: %v", want, completionValues(s, "/redaction policy mask "))
		}
	}
	has := completionValues(s, "/redaction policy ")
	if has["show"] || has["set"] {
		t.Errorf("policy completions must not offer show/set verbs: %v", has)
	}
}

func TestConfigRedactionPolicyScopePickerInteractiveLineMode(t *testing.T) {
	s := setupTestSession(t)
	ctx := context.Background()
	out := s.handleCommand("/redaction policy mask")
	if !strings.Contains(out, "value>") {
		t.Fatalf("line-mode scope picker = %q", out)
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

// TestRedactionPolicyGrammarRejectsVerbs is the BUG 0067 regression: the
// get/set/show verbs MUST NOT be part of the command grammar (SPEC-W
// W-REQ-07, ADR-0034) and are rejected with a canonical hint.
func TestRedactionPolicyGrammarRejectsVerbs(t *testing.T) {
	for _, line := range []string{
		"/redaction policy set",
		"/redaction policy set mask",
		"/redaction policy set mask session",
		"/redaction policy show",
		"/redaction policy get",
	} {
		s := setupTestSession(t)
		out := s.handleCommand(line)
		if !strings.Contains(out, "error:") || !strings.Contains(out, "use: /redaction policy") {
			t.Errorf("%q = %q, want verb rejection with canonical hint", line, out)
		}
		if s.cfgMenu != nil {
			t.Errorf("%q opened a menu instead of failing closed", line)
		}
		if s.redaction.SessionPolicy() != "" || s.cfg.Redaction.EffectivePolicy() != "ask" {
			t.Errorf("%q changed the policy: session=%q cfg=%q", line, s.redaction.SessionPolicy(), s.cfg.Redaction.EffectivePolicy())
		}
	}
}

func TestTUICompletionPathsNoDeadEnds(t *testing.T) {
	// Every token offered by the redaction completion path must either apply
	// immediately or open the next interactive picker (REQ-TUI-037).
	for _, token := range []string{"status", "policy", "reset", "preview"} {
		s := setupTestSession(t)
		out := s.handleCommand("/redaction " + token)
		if strings.Contains(out, "error:") {
			t.Errorf("offered /redaction %s dead-ended: %q", token, out)
		}
		if token == "policy" && s.cfgMenu != nil {
			t.Errorf("bare /redaction policy opened a menu instead of printing: %q", out)
		}
		if token == "preview" && s.cfgMenu == nil {
			t.Errorf("preview did not open text input: %q", out)
		}
	}
	for _, value := range []string{"ask", "mask", "send"} {
		s := setupTestSession(t)
		out := s.handleCommand("/redaction policy " + value)
		if strings.Contains(out, "error:") {
			t.Errorf("offered policy value %s dead-ended: %q", value, out)
			continue
		}
		// An explicit value without a scope opens the scope picker.
		if s.cfgMenu == nil || s.configMenuView().Path != "config:redaction.scope" {
			t.Errorf("policy value %s opened unexpected menu: %+v", value, s.configMenuView())
		}
	}
	for _, scope := range []string{"session", "project", "global"} {
		s := setupTestSession(t)
		out := s.handleCommand("/redaction policy mask " + scope)
		if strings.Contains(out, "error:") || !strings.Contains(out, "redaction policy mask set ("+scope+")") {
			t.Errorf("offered scope %s dead-ended: %q", scope, out)
		}
	}
	for _, scope := range []string{"session", "project", "global", "all"} {
		s := setupTestSession(t)
		out := s.handleCommand("/redaction reset " + scope)
		if strings.Contains(out, "error:") {
			t.Errorf("offered reset scope %s dead-ended: %q", scope, out)
		}
	}
}

// TestFileCommandsRejectGetSetVerbs is the BUG 0067 regression for the TUI
// file commands: get/set verbs are rejected without executing (W-REQ-07).
func TestFileCommandsRejectGetSetVerbs(t *testing.T) {
	for _, cmd := range []string{"/config", "/models", "/keys", "/mcp", "/permissions", "/trust", "/auth"} {
		s := setupTestSession(t)
		for _, line := range []string{cmd + " get theme"} {
			out := s.handleCommand(line)
			if !strings.Contains(out, "verb is not supported") {
				t.Errorf("%q = %q, want verb rejection", line, out)
			}
		}
		if cmd == "/auth" {
			// /auth set is a canonical operation (SPEC-D 2.4c).
			continue
		}
		out := s.handleCommand(cmd + " set theme dark")
		if !strings.Contains(out, "verb is not supported") {
			t.Errorf("%q set = %q, want verb rejection", cmd, out)
		}
	}
	s := setupTestSession(t)
	for _, line := range []string{"/redaction get theme", "/redaction set theme dark"} {
		out := s.handleCommand(line)
		if !strings.Contains(out, "error:") || !strings.Contains(out, "operations: status, policy, reset, preview") {
			t.Errorf("%q = %q, want fail-closed error", line, out)
		}
	}
}

// EOF: "discoverability_test.go"
