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
	// The short directive "read-all" is an alias for ask.
	ModeAsk Mode = "ask"
	// ModeAcceptEdits allows workspace edits and asks for commands/outside.
	ModeAcceptEdits Mode = "accept-edits"
	// ModeFullAccess grants all powers for this process/session.
	// The short directive "all" is an alias for full-access.
	ModeFullAccess Mode = "full-access"
)

// Permission directive names accepted as shorthands by CLI, TUI and config.
const (
	// DirectiveReadAll grants all read tools (read, grep, find, ls) on every
	// file and subdirectory pattern ("**") in the selected scope.
	DirectiveReadAll = "read-all"
	// DirectiveAll grants all built-in tools (read, write, edit, bash, grep,
	// find, ls) on every file and subdirectory pattern ("**") in the selected scope.
	DirectiveAll = "all"
	// DirectiveResource is the default resource pattern covering all files and
	// subdirectories for permission directives.
	DirectiveResource = "**"
)

// Directive is an expanded permission preset.
type Directive struct {
	// Name is the canonical directive name (read-all or all).
	Name string
	// Tools lists the built-in tools covered by the directive.
	Tools []string
	// Resource is the default resource pattern for the directive.
	Resource string
}

// Rule is one permission rule.
type Rule struct {
	// ID uniquely identifies a stored rule.
	ID string `json:"id,omitempty" yaml:"id,omitempty"`
	// Tool is the tool/action name (supports * and ? wildcards).
	Tool string `json:"tool" yaml:"tool"`
	// Resource is the action resource (command, path, host; * and ? wildcards).
	Resource string `json:"resource" yaml:"resource"`
	// Effect is allow, ask, or deny.
	Effect Effect `json:"effect" yaml:"effect"`
	// Scope is the rule origin (session, project, user, or process-local).
	Scope Scope `json:"scope,omitempty" yaml:"scope,omitempty"`
	// Created is the RFC3339 timestamp when the rule was created.
	Created string `json:"created,omitempty" yaml:"created,omitempty"`
	// Source labels the effective rule origin for listings (optional).
	Source string `json:"source,omitempty" yaml:"source,omitempty"`
}

// ListEntry is a rule plus its effective source for CLI/TUI display.
type ListEntry struct {
	Rule
	Workspace string `json:"workspace,omitempty" yaml:"workspace,omitempty"`
}

// EOF: "interface.go"
