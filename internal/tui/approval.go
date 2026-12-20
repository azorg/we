// File: "approval.go"

package tui

import (
	"fmt"

	"github.com/azorg/we/internal/core"
)

// approvalPromptLines returns the two (or more) lines of the approval request:
// line 1 states what must be allowed; line 2 is the question with hints for
// exact action vs directory subtree scopes.
func approvalPromptLines(req core.ApprovalRequest) []string {
	head := fmt.Sprintf("[approval] allow %s %q?", req.Tool, req.Resource)
	if cap := core.DirectoryCapability(req.Tool); cap != "" {
		return []string{
			head,
			"Press a key (exact action): o=once s=session p=project g=global d=deny",
			fmt.Sprintf("Press a key (dir-%s + subdirs): O=once S=session P=project G=global", cap),
		}
	}
	return []string{
		head,
		"Press a key (exact action only): o=once s=session p=project g=global d=deny",
		fmt.Sprintf("Allow all %s: /permissions allow %s --scope session", req.Tool, req.Tool),
	}
}

func (s *session) approvalFooterHint(req core.ApprovalRequest) string {
	if cap := core.DirectoryCapability(req.Tool); cap != "" {
		return fmt.Sprintf("press key: o/s/p/g=exact | O/S/P/G=dir-%s | d=deny", cap)
	}
	return "press key: o/s/p/g=once/session/project/global | d=deny"
}

func approvalDecisionLine(d core.ApprovalDecision, req core.ApprovalRequest) string {
	what := fmt.Sprintf("%s %q", req.Tool, req.Resource)
	scope := ""
	dir := false
	switch d {
	case core.ApprovalOnce:
		scope = "once"
	case core.ApprovalSession:
		scope = "session"
	case core.ApprovalProject:
		scope = "project"
	case core.ApprovalGlobal:
		scope = "global"
	case core.ApprovalDirOnce:
		scope, dir = "once", true
	case core.ApprovalDirSession:
		scope, dir = "session", true
	case core.ApprovalDirProject:
		scope, dir = "project", true
	case core.ApprovalDirGlobal:
		scope, dir = "global", true
	default:
		return fmt.Sprintf("denied: %s", what)
	}
	if dir {
		capName := core.DirectoryCapability(req.Tool)
		if capName == "" {
			capName = "dir"
		}
		return fmt.Sprintf("approved: %s — %s for directory + subdirectories (dir-%s)", scope, what, capName)
	}
	return fmt.Sprintf("approved: %s — %s (exact action)", scope, what)
}

// EOF: "approval.go"
