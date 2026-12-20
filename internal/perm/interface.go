// File: "interface.go"

package perm

// Effect is the outcome of a permission rule.
type Effect string

// Scope is where a permission rule is stored.
type Scope string

// Mode is the effective permission posture.
type Mode string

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
