// File: "redaction_prompt_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/redact"
)

func TestRedactionPromptMenuActionsAndScopes(t *testing.T) {
	s := setupTestSession(t)
	req := core.RedactionRequest{
		Candidates: []core.RedactionCandidateSummary{{Kind: "EMAIL", Count: 2}, {Kind: "SECRET", Count: 1}},
		Total:      3,
	}
	start := func() chan core.RedactionDecision {
		resp := make(chan core.RedactionDecision, 1)
		s.pendingRedaction = &redactionCall{req: req, resp: resp}
		s.redactionStage = "action"
		s.redactionAction = ""
		return resp
	}
	// m -> action, 2 -> session scope => mask/session.
	resp := start()
	s.handleRedactionInput('m', 0, nil)
	if s.redactionStage != "scope" || s.redactionAction != core.RedactionActionMask {
		t.Fatalf("after m stage=%q action=%q", s.redactionStage, s.redactionAction)
	}
	s.handleRedactionInput('2', 0, nil)
	dec := <-resp
	if dec.Action != core.RedactionActionMask || dec.Scope != core.RedactionScopeSession {
		t.Fatalf("mask decision = %+v", dec)
	}
	if s.pendingRedaction != nil || len(s.transcript) == 0 || !strings.Contains(s.transcript[len(s.transcript)-1], "masked (session)") {
		t.Errorf("decision transcript = %v", s.transcript)
	}
	// a -> send, 3 -> project.
	resp = start()
	s.handleRedactionInput('a', 0, nil)
	s.handleRedactionInput('3', 0, nil)
	dec = <-resp
	if dec.Action != core.RedactionActionSend || dec.Scope != core.RedactionScopeProject {
		t.Fatalf("send decision = %+v", dec)
	}
	// Esc in scope goes back to action; Esc in action cancels.
	resp = start()
	s.handleRedactionInput('m', 0, nil)
	s.handleRedactionInput(27, 0, nil)
	if s.redactionStage != "action" || s.pendingRedaction == nil {
		t.Fatalf("Esc did not return to action stage: %q", s.redactionStage)
	}
	s.handleRedactionInput(27, 0, nil)
	dec = <-resp
	if dec.Action != core.RedactionActionCancel {
		t.Fatalf("Esc cancel decision = %+v", dec)
	}
	// d cancels immediately.
	resp = start()
	s.handleRedactionInput('d', 0, nil)
	if dec = <-resp; dec.Action != core.RedactionActionCancel {
		t.Fatalf("d cancel decision = %+v", dec)
	}
	// Prompt lines/footer/help include the unified approval-style controls.
	lines := strings.Join(redactionPromptLines(req, "action", ""), "\n")
	for _, want := range []string{"[redaction]", "EMAIL x2", "m=mask", "a=send as is", "d/Esc=cancel"} {
		if !strings.Contains(lines, want) {
			t.Errorf("action prompt missing %q:\n%s", want, lines)
		}
	}
	scopeLines := strings.Join(redactionPromptLines(req, "scope", core.RedactionActionMask), "\n")
	for _, want := range []string{"[redaction] mask", "1=once 2=session 3=project 4=global"} {
		if !strings.Contains(scopeLines, want) {
			t.Errorf("scope prompt missing %q:\n%s", want, scopeLines)
		}
	}
	if !strings.Contains(redactionFooterHint("scope"), "1=once 2=session 3=project 4=global") {
		t.Errorf("footer hint = %q", redactionFooterHint("scope"))
	}
	if !strings.Contains(redactionHelpText(), "Explicit #hide[...]") {
		t.Errorf("help text missing #hide note")
	}
}

func TestConfigRedactionPolicyAndResetCommands(t *testing.T) {
	s := setupTestSession(t)
	out := s.handleCommand("/config redaction policy show")
	if !strings.Contains(out, "policy: ask") || !strings.Contains(out, "effective-policy: ask") {
		t.Fatalf("policy show = %q", out)
	}
	out = s.handleCommand("/config redaction policy set mask session")
	if !strings.Contains(out, "set (session)") || s.redaction.SessionPolicy() != redact.PolicyMask {
		t.Fatalf("set session = %q policy=%q", out, s.redaction.SessionPolicy())
	}
	status := s.handleCommand("/config redaction status")
	if !strings.Contains(status, "session-policy: mask") || !strings.Contains(status, "effective-policy: mask") {
		t.Fatalf("status with session policy = %q", status)
	}
	out = s.handleCommand("/config redaction reset session")
	if !strings.Contains(out, "reset: session") || s.redaction.SessionPolicy() != "" {
		t.Fatalf("reset session = %q policy=%q", out, s.redaction.SessionPolicy())
	}
	out = s.handleCommand("/config redaction policy set send project")
	if !strings.Contains(out, "set (project)") {
		t.Fatalf("set project = %q", out)
	}
	status = s.handleCommand("/config redaction status")
	if !strings.Contains(status, "project-policy: send") || !strings.Contains(status, "effective-policy: send") {
		t.Fatalf("status with project policy = %q", status)
	}
	out = s.handleCommand("/config redaction reset project")
	if !strings.Contains(out, "reset: project") {
		t.Fatalf("reset project = %q", out)
	}
	out = s.handleCommand("/config redaction policy set bogus session")
	if !strings.Contains(out, "invalid redaction policy") {
		t.Fatalf("invalid policy = %q", out)
	}
	// Footer marker appears when the effective policy is not ask.
	s.redaction.SetSessionPolicy(redact.PolicyMask)
	if marker := s.redactionPolicyMarker(); !strings.Contains(marker, "redaction:mask(session)") {
		t.Fatalf("policy marker = %q", marker)
	}
	s.redaction.SetSessionPolicy("")
	if marker := s.redactionPolicyMarker(); marker != "" {
		t.Fatalf("ask policy marker = %q", marker)
	}
}

// EOF: "redaction_prompt_test.go"
