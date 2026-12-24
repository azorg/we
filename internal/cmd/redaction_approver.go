// File: "redaction_approver.go"

package cmd

import (
	"bufio"
	"context"
	"os"
	"strings"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/core"
)

// newCLIRedactionApprover returns an interactive line-based redaction menu for
// TTY runs. Non-interactive runs return nil (policy ask fails closed).
func newCLIRedactionApprover(streams IO) core.RedactionApprover {
	f, ok := streams.Stdin.(*os.File)
	if !ok || !cliui.IsTerminal(f) {
		return nil
	}
	reader := bufio.NewReader(f)
	return core.RedactionApproverFunc(func(_ context.Context, req core.RedactionRequest) (core.RedactionDecision, error) {
		summary := redactionCandidateSummary(req)
		stage := "action"
		var action core.RedactionAction
		for {
			if stage == "action" {
				outWriteln(streams.Stdout, summary)
				outWriteln(streams.Stdout, "m=mask — send with the values replaced as shown above")
				outWriteln(streams.Stdout, "a=send as is — send raw values without replacement")
				outWriteln(streams.Stdout, "d/Esc=cancel — do not send  ?=help")
				outWritestr(streams.Stdout, "redaction> ")
			} else {
				label := string(action)
				detail := "send with the replacements shown below"
				if action == core.RedactionActionSend {
					label = "send as is"
					detail = "send raw values without replacement"
				}
				outWritef(streams.Stdout, "[redaction] %s — %s · %d candidate(s)\n", label, detail, req.Total)
				for _, c := range req.Candidates {
					outWriteln(streams.Stdout, "  "+core.FormatRedactionCandidate(c))
				}
				outWriteln(streams.Stdout, "scope: 1=once 2=session 3=project 4=global | Esc=back d=cancel")
				outWritestr(streams.Stdout, "scope> ")
			}
			line, err := reader.ReadString('\n')
			if err != nil && strings.TrimSpace(line) == "" {
				return core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce}, nil
			}
			raw := strings.ToLower(strings.TrimSpace(line))
			if raw == "?" || raw == "h" || raw == "help" {
				outWriteln(streams.Stdout, "candidates are shown as VALUE -> REPLACEMENT (local to this dialog; never logged)")
				outWriteln(streams.Stdout, "m=mask (replace as shown), a=send as is (raw), d/Esc=cancel; scope 1=once 2=session 3=project 4=global; explicit #hide[...] is always masked")
				continue
			}
			if stage == "action" {
				switch raw {
				case "m", "mask":
					action, stage = core.RedactionActionMask, "scope"
				case "a", "send", "allow":
					action, stage = core.RedactionActionSend, "scope"
				case "d", "esc", "escape", "cancel", "deny":
					return core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce}, nil
				default:
					outWriteln(streams.Stdout, "press m, a, d or ?")
				}
				continue
			}
			switch raw {
			case "esc", "escape":
				stage = "action"
			case "1", "once":
				return core.RedactionDecision{Action: action, Scope: core.RedactionScopeOnce}, nil
			case "2", "session":
				return core.RedactionDecision{Action: action, Scope: core.RedactionScopeSession}, nil
			case "3", "project":
				return core.RedactionDecision{Action: action, Scope: core.RedactionScopeProject}, nil
			case "4", "global":
				return core.RedactionDecision{Action: action, Scope: core.RedactionScopeGlobal}, nil
			case "d", "cancel":
				return core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce}, nil
			default:
				outWriteln(streams.Stdout, "press 1, 2, 3, 4, Esc or d")
			}
		}
	})
}

// redactionCandidateSummary renders the candidate dialog block (header plus
// value -> replacement pairs) for the interactive CLI redaction menu.
func redactionCandidateSummary(req core.RedactionRequest) string {
	return strings.Join(core.FormatRedactionSummaryLines(req), "\n")
}

// EOF: "redaction_approver.go"
