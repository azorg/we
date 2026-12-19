// File: "interface.go"

package perm

// Effect is the outcome of a permission rule.
type Effect string

// Permission effects.
const (
	// Allow permits the action without prompting.
	Allow Effect = "allow"
	// Ask requires explicit user approval.
	Ask Effect = "ask"
	// Deny blocks the action.
	Deny Effect = "deny"
)

// Scope is where a permission rule is stored.
type Scope string

// Permission scopes.
const (
	// Once approves exactly one pending call (not stored).
	Once Scope = "once"
	// Session stores the rule in memory until the session ends.
	Session Scope = "session"
	// Project stores the rule for one canonical workspace.
	Project Scope = "project"
	// User stores a global user rule.
	User Scope = "user"
)

// Mode is the effective permission posture.
type Mode string

// Permission modes.
const (
	// ModeChat is the zero-config default: no action runs without approval.
	ModeChat Mode = "chat"
	// ModeAsk allows read-only workspace tools and asks for the rest.
	ModeAsk Mode = "ask"
	// ModeAcceptEdits allows workspace edits and asks for commands/outside.
	ModeAcceptEdits Mode = "accept-edits"
	// ModeFullAccess grants all powers for this process/session.
	ModeFullAccess Mode = "full-access"
)

// Rule is one permission rule.
type Rule struct {
	// ID uniquely identifies a stored rule.
	ID string `json:"id,omitempty"`
	// Tool is the tool/action name (supports * and ? wildcards).
	Tool string `json:"tool"`
	// Resource is the action resource (command, path, host; * and ? wildcards).
	Resource string `json:"resource"`
	// Effect is allow, ask, or deny.
	Effect Effect `json:"effect"`
	// Scope is the rule origin (session, project, user, or process-local).
	Scope Scope `json:"scope,omitempty"`
	// Created is the RFC3339 timestamp when the rule was created.
	Created string `json:"created,omitempty"`
	// Source labels the effective rule origin for listings (optional).
	Source string `json:"source,omitempty"`
}

// ListEntry is a rule plus its effective source for CLI/TUI display.
type ListEntry struct {
	Rule
	Workspace string `json:"workspace,omitempty"`
}

// EOF: "interface.go"
