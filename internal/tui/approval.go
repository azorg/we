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
			"allow exact: o=once s=session p=project g=global",
			"allow dir+subdirs: O=once S=session P=project G=global | Enter=P",
			"deny: d or Esc | ?=help",
		}
	}
	if req.Tool == "bash" {
		return []string{
			head,
			"allow exact: o=once s=session p=project g=global | P=p",
			"allow all bash: b=session B/Enter=project | deny: d/Esc ?=help",
		}
	}
	return []string{
		head,
		"allow exact: o=once s=session p=project g=global | P/Enter=p",
		"deny: d or Esc | ?=help",
	}
}

// approvalHelpText returns the complete in-TUI explanation of approval keys
// and trust schemes for the current request.
func approvalHelpText(req core.ApprovalRequest) string {
	lines := []string{
		"Approval help — " + req.Tool + " " + fmt.Sprintf("%q", req.Resource),
		"What: the agent asks before running a tool not covered by rules/mode.",
		"Exact action scopes (lowercase = this action only):",
		"  o       allow once (not saved)",
		"  s       allow for this session (memory)",
		"  p       allow for this project (~/.we/permissions.yaml)",
		"  g       allow for all user projects",
		"  b       allow all bash commands this session (current project)",
		"  B/Enter allow all bash commands this project (incl. subdirs), saved",
		"  d, Esc  deny this call",
		"Directory grants (file tools read/grep/find/ls/write/edit only):",
		"  O/S/P/G allow the directory + subdirectories (once/session/project/global)",
		"  p = exact action only; P = directory + subdirectories (file tools)",
		"  Enter = P for file tools (dir-project); Enter = B for bash (all project)",
		"  For bash/other non-file tools O/S/P/G act as o/s/p/g exact scopes.",
		"  For bash, b/B allow all shell commands (session/project).",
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
		return fmt.Sprintf("allow exact o/s/p/g | dir-%s O/S/P/G | Enter=P | deny d/Esc", cap)
	}
	return "allow exact o/s/p/g | b=all bash session B/Enter=project | deny d/Esc"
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
	case core.ApprovalShellSession:
		return fmt.Sprintf("approved: all bash commands this session — %s", what)
	case core.ApprovalShellProject:
		return fmt.Sprintf("approved: all bash commands this project — %s", what)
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
