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

// approvalHelpText returns the complete in-TUI explanation of the shared
// approval/perm trust menu for the current request.
func approvalHelpText(req core.ApprovalRequest) string {
	lines := []string{
		"Approval help — " + req.Tool + " " + fmt.Sprintf("%q", req.Resource),
		"Choose a trust scheme in three steps:",
		"  1) access: r=read-only  w=read+write  b=shell",
		"  2) scope: 1=once 2=session 3=project 4=global",
		"  3) files (r/w, not once): c=current resource  a=all files + subdirs (**)",
		"  d=deny  Esc=back  ?=help",
		"What access grants:",
		"  r: read/grep/find/ls; w: those + write/edit; b: bash",
		"Scopes: session=memory; project=~/.we/permissions.yaml; global=all projects",
		"For bash: b + 2/3/4 grants all bash commands (session/project/global).",
		"Same menu manages rules: /perm (Esc closes, l=list, x=revoke, 0=reset, m=mode).",
		"CLI: we perm list|allow|deny|revoke|reset|mode|read-all|all; /help /perm",
		"Examples: /perm allow bash --scope session; /perm read-all --scope project;",
		"          /perm all --scope session; /full-access; /mode ask|read-only",
	}
	return strings.Join(lines, "\n")
}

func (s *session) approvalFooterHint(req core.ApprovalRequest) string {
	if req.Tool == "bash" {
		return "menu: b=shell -> scope 1/2/3/4 | d=deny ?=help"
	}
	return "menu: r/w/b -> scope 1/2/3/4 -> files c/a | d=deny ?=help"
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
