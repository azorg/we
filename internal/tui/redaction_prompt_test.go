// File: "redaction_prompt_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/pkg/redact"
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
		if !strings.Contains(redactionHelpText(), "Inverse #as-is[...]") {
			t.Errorf("help text missing as-is note")
		}
		t.Errorf("help text missing #hide note")
	}
}

func TestConfigRedactionPolicyAndResetCommands(t *testing.T) {
	s := setupTestSession(t)
	out := s.handleCommand("/redaction policy")
	if !strings.Contains(out, "policy: ask") || !strings.Contains(out, "effective-policy: ask") {
		t.Fatalf("policy = %q", out)
	}
	out = s.handleCommand("/redaction policy mask session")
	if !strings.Contains(out, "set (session)") || s.redaction.SessionPolicy() != redact.PolicyMask {
		t.Fatalf("set session = %q policy=%q", out, s.redaction.SessionPolicy())
	}
	status := s.handleCommand("/redaction status")
	if !strings.Contains(status, "session-policy: mask") || !strings.Contains(status, "effective-policy: mask") {
		t.Fatalf("status with session policy = %q", status)
	}
	out = s.handleCommand("/redaction reset session")
	if !strings.Contains(out, "reset: session") || s.redaction.SessionPolicy() != "" {
		t.Fatalf("reset session = %q policy=%q", out, s.redaction.SessionPolicy())
	}
	out = s.handleCommand("/redaction policy send project")
	if !strings.Contains(out, "set (project)") {
		t.Fatalf("set project = %q", out)
	}
	status = s.handleCommand("/redaction status")
	if !strings.Contains(status, "project-policy: send") || !strings.Contains(status, "effective-policy: send") {
		t.Fatalf("status with project policy = %q", status)
	}
	out = s.handleCommand("/redaction reset project")
	if !strings.Contains(out, "reset: project") {
		t.Fatalf("reset project = %q", out)
	}
	out = s.handleCommand("/redaction policy bogus session")
	if !strings.Contains(out, "invalid redaction policy") {
		t.Fatalf("invalid policy = %q", out)
	}
	// Footer marker appears when the effective policy is not ask.
	s.redaction.SetSessionPolicy(redact.PolicyMask)
	if marker := s.redactionPolicyMarker(); !strings.Contains(marker, "mask/session") {
		t.Fatalf("policy marker = %q", marker)
	}
	s.redaction.SetSessionPolicy("")
	if marker := s.redactionPolicyMarker(); marker != "" {
		t.Fatalf("ask policy marker = %q", marker)
	}
}

// TestRedactionFooterMarkerMatchesEffectiveSource is the BUG 0099 regression:
// the footer marker must use the same effective-policy resolver as
// /redaction status, distinguish user/project/session sources, and appear in
// both the full and compact footers when the width allows.
func TestRedactionFooterMarkerMatchesEffectiveSource(t *testing.T) {
	s := setupTestSession(t)
	s.opts.WorkDir = "/tmp/project"
	s.cfg.Redaction.Policy = "send"
	check := func(policy, source string) {
		t.Helper()
		want := policy + "/" + source
		if got := s.redactionPolicyMarker(); got != want {
			t.Fatalf("footer marker = %q, want %q", got, want)
		}
		status := s.handleCommand("/redaction status")
		if !strings.Contains(status, "effective-policy: "+policy) ||
			!strings.Contains(status, "effective-source: "+source) {
			t.Fatalf("status does not match footer marker %q: %q", want, status)
		}
		full := strings.Join(s.fullFooterLines(80), "\n")
		if !strings.Contains(full, want) {
			t.Errorf("full footer missing %q: %q", want, full)
		}
		compact := s.compactFooterLines(60, 24)[0]
		if !strings.Contains(compact, want) {
			t.Errorf("compact footer missing %q: %q", want, compact)
		}
		if !strings.Contains(compact, "0.0%/128K") {
			t.Errorf("compact footer with marker dropped context: %q", compact)
		}
	}
	check("send", "user")
	if err := config.SetProjectRedactionPolicy(s.agentDir(), s.opts.WorkDir, "mask"); err != nil {
		t.Fatalf("set project redaction policy: %v", err)
	}
	check("mask", "project")
	s.redaction.SetSessionPolicy(redact.PolicySend)
	check("send", "session")
	// In the narrow compact footer the marker is dropped without overflow and
	// without displacing the context suffix when the context fits.
	narrow := s.compactFooterLines(32, 10)[0]
	if markdown.VisibleWidth(narrow) > 32 {
		t.Errorf("narrow compact footer exceeds 32 cols: %q", narrow)
	}
	if strings.Contains(narrow, "send/session") {
		t.Errorf("narrow compact footer kept the redaction marker: %q", narrow)
	}
	if !strings.Contains(narrow, "0.0%/128K") {
		t.Errorf("narrow compact footer dropped context: %q", narrow)
	}
}

// TestRedactionStatusEnabledWithSendPolicy is the BUG 0061 regression for the
// TUI /redaction status view: engine always enabled, effective source shown.
func TestRedactionStatusEnabledWithSendPolicy(t *testing.T) {
	s := setupTestSession(t)
	s.cfg.Redaction.Policy = "send"
	out := s.handleCommand("/redaction status")
	if !strings.Contains(out, "redaction: enabled") || !strings.Contains(out, "policy: send") ||
		!strings.Contains(out, "effective-source: user") || strings.Contains(out, "redaction: disabled") {
		t.Fatalf("status with send policy = %q", out)
	}
	if err := config.SetProjectRedactionPolicy(config.DefaultDir(), s.opts.WorkDir, "mask"); err != nil {
		t.Fatalf("set project policy: %v", err)
	}
	out = s.handleCommand("/redaction status")
	if !strings.Contains(out, "effective-policy: mask") || !strings.Contains(out, "effective-source: project") {
		t.Fatalf("status with project policy = %q", out)
	}
	s.redaction.SetSessionPolicy(redact.PolicyMask)
	out = s.handleCommand("/redaction status")
	if !strings.Contains(out, "effective-source: session") {
		t.Fatalf("status with session policy = %q", out)
	}
}

// TestRedactionPromptShowsValueReplacements is the redaction dialog
// regression: the ask prompt renders explicit value -> replacement pairs and
// never asterisk-masked previews; the transcript decision line keeps only
// kinds/counts.
func TestRedactionPromptShowsValueReplacements(t *testing.T) {
	req := core.RedactionRequest{
		Candidates: []core.RedactionCandidateSummary{{
			Kind:  "PASSWORD",
			Count: 1,
			Replacements: []core.RedactionReplacement{{
				Value:       "hunter2",
				Replacement: "gxkzjj8",
			}},
		}},
		Total: 1,
	}
	pair := "\"" + req.Candidates[0].Replacements[0].Value + "\" -> \"" + req.Candidates[0].Replacements[0].Replacement + "\""
	lines := strings.Join(redactionPromptLines(req, "action", ""), "\n")
	for _, want := range []string{
		"[redaction] found 1 candidate(s):",
		"  PASSWORD: " + pair,
		"m=mask — send with the values replaced as shown above",
		"a=send as is — send raw values without replacement",
		"d/Esc=cancel — do not send",
	} {
		if !strings.Contains(lines, want) {
			t.Errorf("prompt missing %q:\n%s", want, lines)
		}
	}
	if strings.Contains(lines, "***") {
		t.Fatalf("prompt still contains masked previews: %q", lines)
	}
	scope := strings.Join(redactionPromptLines(req, "scope", core.RedactionActionMask), "\n")
	if !strings.Contains(scope, "PASSWORD: "+pair) || !strings.Contains(scope, "1=once 2=session 3=project 4=global") {
		t.Fatalf("scope lines = %q", scope)
	}
	decision := redactionDecisionLine(core.RedactionDecision{Action: core.RedactionActionMask, Scope: core.RedactionScopeOnce}, req)
	if !strings.Contains(decision, "masked (once) — PASSWORD") {
		t.Fatalf("decision line = %q", decision)
	}
	for _, leaked := range []string{
		req.Candidates[0].Replacements[0].Value,
		req.Candidates[0].Replacements[0].Replacement,
		"***",
	} {
		if strings.Contains(decision, leaked) {
			t.Fatalf("decision line leaked dialog value %q: %q", leaked, decision)
		}
	}
}

// EOF: "redaction_prompt_test.go"
