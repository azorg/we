// File: "redaction_approver.go"

package cmd

import (
	"bufio"
	"context"
	"fmt"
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
				fmt.Fprintf(streams.Stdout, "[redaction] found %d candidate(s): %s\n", req.Total, summary)
				fmt.Fprintln(streams.Stdout, "action: m=mask  a=send as is  d/Esc=cancel  ?=help")
				fmt.Fprint(streams.Stdout, "redaction> ")
			} else {
				label := string(action)
				if action == core.RedactionActionSend {
					label = "send as is"
				}
				fmt.Fprintf(streams.Stdout, "[redaction] %s · %s\n", label, summary)
				fmt.Fprintln(streams.Stdout, "scope: 1=once 2=session 3=project 4=global | Esc=back d=cancel")
				fmt.Fprint(streams.Stdout, "scope> ")
			}
			line, err := reader.ReadString('\n')
			if err != nil && strings.TrimSpace(line) == "" {
				return core.RedactionDecision{Action: core.RedactionActionCancel, Scope: core.RedactionScopeOnce}, nil
			}
			raw := strings.ToLower(strings.TrimSpace(line))
			if raw == "?" || raw == "h" || raw == "help" {
				fmt.Fprintln(streams.Stdout, "m=mask, a=send as is, d/Esc=cancel; scope 1=once 2=session 3=project 4=global; explicit #hide[...] is always masked")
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
					fmt.Fprintln(streams.Stdout, "press m, a, d or ?")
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
				fmt.Fprintln(streams.Stdout, "press 1, 2, 3, 4, Esc or d")
			}
		}
	})
}

// redactionCandidateSummary renders candidate kinds, counts and masked value
// previews for the interactive CLI redaction menu.
func redactionCandidateSummary(req core.RedactionRequest) string {
	parts := make([]string, 0, len(req.Candidates))
	for _, c := range req.Candidates {
		parts = append(parts, core.FormatRedactionCandidate(c))
	}
	return strings.Join(parts, ", ")
}

// EOF: "redaction_approver.go"
