// File: "redaction_prompt.go"

package tui

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

type redactionCall struct {
	req  core.RedactionRequest
	resp chan core.RedactionDecision
}

func redactionPromptLines(req core.RedactionRequest, stage string, action core.RedactionAction) []string {
	if stage == "scope" {
		label := string(action)
		detail := "send with the replacements shown below"
		if action == core.RedactionActionSend {
			label = "send as is"
			detail = "send raw values without replacement"
		}
		lines := []string{fmt.Sprintf("[redaction] %s — %s", label, detail)}
		for _, c := range req.Candidates {
			lines = append(lines, "  "+core.FormatRedactionCandidate(c))
		}
		lines = append(lines,
			"scope: 1=once 2=session 3=project 4=global",
			"keys: Esc=back  d=cancel  ?=help",
		)
		return lines
	}
	lines := core.FormatRedactionSummaryLines(req)
	lines = append(lines,
		"m=mask — send with the values replaced as shown above",
		"a=send as is — send raw values without replacement",
		"d/Esc=cancel — do not send  ?=help",
	)
	return lines
}

func redactionFooterHint(stage string) string {
	if stage == "scope" {
		return "redaction scope: 1=once 2=session 3=project 4=global | Esc=back d=cancel ?=help"
	}
	return "redaction: m=mask a=send as is d/Esc=cancel ?=help"
}

func redactionHelpText() string {
	return strings.Join([]string{
		"Redaction approval help",
		"Values that look sensitive are not sent to the provider until you decide.",
		"Candidates are shown as VALUE -> REPLACEMENT: what the provider would receive under m.",
		"These pairs are local to this dialog and are not written to the session, audit or logs.",
		"  m = replace candidates with the shown replacements and send",
		"  a = send raw candidate values as is (no replacement) and send",
		"  d or Esc = cancel sending this request",
		"Scope (after m/a): 1=once 2=session 3=project 4=global",
		"  2/3/4 selects maskAll/sendAll for that scope until reset.",
		"  Explicit #hide[...] values are always masked regardless of sendAll.",
		"  Inverse #as-is[...] marker passes its enclosed literal text without redaction.",
		"Use /redaction status|policy|reset to inspect or clear policies.",
	}, "\n")
}

func redactionDecisionLine(dec core.RedactionDecision, req core.RedactionRequest) string {
	action := string(dec.Action)
	switch dec.Action {
	case core.RedactionActionSend:
		action = "sent as is"
	case core.RedactionActionMask:
		action = "masked"
	}
	kinds := core.FormatRedactionKinds(req)
	if dec.Action == core.RedactionActionCancel || dec.Action == "" {
		return fmt.Sprintf("redaction: cancelled (%s)", kinds)
	}
	scope := string(dec.Scope)
	if scope == "" || scope == string(core.RedactionScopeOnce) {
		scope = "once"
	}
	return fmt.Sprintf("redaction: %s (%s) — %s", action, scope, kinds)
}

func parseRedactionAction(raw string) (core.RedactionAction, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "m", "mask":
		return core.RedactionActionMask, true
	case "a", "send", "allow":
		return core.RedactionActionSend, true
	case "d", "esc", "escape", "cancel", "deny":
		return core.RedactionActionCancel, true
	}
	return "", false
}

func parseRedactionScope(raw string) (core.RedactionScope, bool) {
	switch strings.TrimSpace(raw) {
	case "1", "once":
		return core.RedactionScopeOnce, true
	case "2", "session":
		return core.RedactionScopeSession, true
	case "3", "project":
		return core.RedactionScopeProject, true
	case "4", "global":
		return core.RedactionScopeGlobal, true
	}
	return "", false
}

// ApproveRedaction implements core.RedactionApprover using the shared
// approval-style input (raw single-key mode or line mode).
func (a *tuiApprover) ApproveRedaction(_ context.Context, req core.RedactionRequest) (core.RedactionDecision, error) {
	s := a.session
	if s.redactionCh != nil {
		resp := make(chan core.RedactionDecision, 1)
		s.redactionCh <- redactionCall{req: req, resp: resp}
		d, ok := <-resp
		if !ok {
			return core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce}, nil
		}
		return d, nil
	}
	stage := "action"
	var action core.RedactionAction
	for {
		uiOutWriteln(s.out, strings.Join(redactionPromptLines(req, stage, action), "\n"))
		uiOutWritestr(s.out, "redaction> ")
		line, err := s.lineReader.ReadString('\n')
		if err != nil && strings.TrimSpace(line) == "" {
			return core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce}, err
		}
		raw := strings.TrimSpace(strings.ToLower(line))
		if raw == "?" || raw == "h" || raw == "help" {
			uiOutWriteln(s.out, redactionHelpText())
			continue
		}
		if stage == "action" {
			if act, ok := parseRedactionAction(raw); ok {
				if act == core.RedactionActionCancel {
					return core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce}, nil
				}
				action = act
				stage = "scope"
				continue
			}
			uiOutWriteln(s.out, "press m, a, d or ?")
			continue
		}
		if raw == "esc" || raw == "escape" {
			stage = "action"
			continue
		}
		if sc, ok := parseRedactionScope(raw); ok {
			return core.RedactionDecision{Action: action, Scope: sc}, nil
		}
		uiOutWriteln(s.out, "press 1, 2, 3, 4, Esc or d")
	}
}

func (s *session) handleRedactionInput(b byte, fd uintptr, out *os.File) {
	call := s.pendingRedaction
	if call == nil {
		return
	}
	key := strings.ToLower(string(b))
	if b == 27 {
		// Bare Escape: cancel in action stage, back in scope stage.
		if s.redactionStage == "scope" {
			s.redactionStage = "action"
			s.redactionAction = ""
			return
		}
		s.finishRedaction(core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce})
		return
	}
	if key == "?" || key == "h" {
		s.sayHighlightedTrustHelp(redactionHelpText())
		return
	}
	if s.redactionStage == "action" {
		act, ok := parseRedactionAction(key)
		if !ok {
			return
		}
		if act == core.RedactionActionCancel {
			s.finishRedaction(core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce})
			return
		}
		s.redactionAction = act
		s.redactionStage = "scope"
		return
	}
	if key == "d" {
		s.finishRedaction(core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce})
		return
	}
	sc, ok := parseRedactionScope(key)
	if !ok {
		return
	}
	action := s.redactionAction
	if action == "" {
		action = core.RedactionActionCancel
	}
	s.finishRedaction(core.RedactionDecision{Action: action, Scope: sc})
}

func (s *session) finishRedaction(dec core.RedactionDecision) {
	call := s.pendingRedaction
	s.pendingRedaction = nil
	s.redactionStage = ""
	s.redactionAction = ""
	if call != nil {
		line := redactionDecisionLine(dec, call.req)
		s.appendElement(transcriptElement{Kind: entryService, Lines: []string{line}, Roles: []string{classifyServiceRole(line)}})
		select {
		case call.resp <- dec:
		default:
		}
	}
}

// effectiveRedactionPolicy returns the effective policy and its source layer
// (session|project|user), using the same resolver as /redaction status.
func (s *session) effectiveRedactionPolicy() (string, string) {
	policy, source := config.EffectiveRedactionPolicySource(s.cfg, s.agentDir(), s.opts.WorkDir)
	if s.redaction != nil && s.redaction.SessionPolicy() != "" {
		policy = string(s.redaction.SessionPolicy())
		source = "session"
	}
	return policy, source
}

// redactionPolicyMarker returns the compact footer indicator when the
// effective redaction policy is not ask: "<policy>/<source>".
func (s *session) redactionPolicyMarker() string {
	if s.redaction == nil || !s.redaction.Enabled() {
		return ""
	}
	pol, source := s.effectiveRedactionPolicy()
	if pol == "" || pol == "ask" {
		return ""
	}
	return fmt.Sprintf("%s/%s", pol, source)
}

// redactionMarkerSegments returns the footer marker segment styled as a
// warning, or nil when the effective policy is ask or redaction is disabled.
func (s *session) redactionMarkerSegments() []footerSegment {
	marker := s.redactionPolicyMarker()
	if marker == "" {
		return nil
	}
	return []footerSegment{{" " + marker, s.theme.Warning}}
}

// EOF: "redaction_prompt.go"
