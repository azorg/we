// File: "approval.go"

package tui

import (
	"fmt"
	"strings"

	"github.com/azorg/we/internal/core"
)

// approvalPromptLines returns the two (or more) lines of the approval request:
// line 1 states what must be allowed; line 2 is the question with hints for
// exact action vs directory subtree scopes.
func approvalPromptLines(req core.ApprovalRequest) []string {
	head := fmt.Sprintf("[approval] allow %s %q?", req.Tool, req.Resource)
	if core.DirectoryCapability(req.Tool) != "" {
		return []string{
			head,
			"allow: Enter/P=dir-project o/s/p/g=once/session/project/global O/S/G=dir",
			"deny: d or Esc | ?=help",
		}
	}
	return []string{
		head,
		"allow: Enter/P=project o=once s=session p=project g=global",
		"deny: d or Esc | ?=help",
	}
}

// approvalHelpText returns the complete in-TUI explanation of approval keys
// and trust schemes for the current request.
func approvalHelpText(req core.ApprovalRequest) string {
	lines := []string{
		"Approval help — " + req.Tool + " " + fmt.Sprintf("%q", req.Resource),
		"What: the agent asks before running a tool not covered by rules/mode.",
		"Exact action scopes:",
		"  o       allow once (not saved)",
		"  s       allow for this session (memory)",
		"  p       allow for this project (~/.we/permissions.yaml)",
		"  g       allow for all user projects",
		"  Enter   same as P (project)",
		"  d, Esc  deny this call",
		"Directory grants (file tools read/grep/find/ls/write/edit only):",
		"  O/S/P/G allow the directory + subdirectories (once/session/project/global)",
		"  For bash and other non-file tools uppercase keys use exact scopes.",
		"Broader trust schemes (TUI; CLI: we perm ...):",
		fmt.Sprintf("  /perm allow %s --scope session    all %s calls this session", req.Tool, req.Tool),
		fmt.Sprintf("  /perm allow %s --scope project    all %s calls in this project", req.Tool, req.Tool),
		"  /perm allow read --scope project  allow read on any path (careful)",
		"  /perm read-all --scope project    read/grep/find/ls on project files",
		"  /perm all --scope session         all built-in tools this session",
		"  /perm mode ask|read-all           read-only without approval",
		"  /full-access                      bypass approvals/guards (session)",
		"  /perm list                        show rules and sources",
		"  /perm revoke <id|tool> [resource] remove a rule",
		"  /perm reset [scope]               clear rules",
		"  /mode chat|ask|accept-edits|full-access",
		"  /help /perm                       full command help",
	}
	return strings.Join(lines, "\n")
}

func (s *session) approvalFooterHint(req core.ApprovalRequest) string {
	if cap := core.DirectoryCapability(req.Tool); cap != "" {
		return fmt.Sprintf("allow: Enter/P o/s/p/g/O/S/G | dir-%s | deny: d/Esc", cap)
	}
	return "allow: Enter/P o/s/p/g | deny: d/Esc"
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
