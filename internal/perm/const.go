// File: "const.go"

package perm

// Permission effects.
const (
	// Allow permits the action without prompting.
	Allow Effect = "allow"

	// Ask requires explicit user approval.
	Ask Effect = "ask"

	// Deny blocks the action.
	Deny Effect = "deny"
)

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

// Permission store contract constants.
const (
	// PermissionsAltYAMLFile is the alternate YAML store filename.
	PermissionsAltYAMLFile = "permissions.yml"

	// PermissionsJSONFile is the JSON store filename.
	PermissionsJSONFile = "permissions.json"

	// permissionStoreVersion is the current permission store format version.
	permissionStoreVersion = 1

	// permissionDirPerm is the mode for agent/store directories.
	permissionDirPerm = 0o700

	// permissionFilePerm is the mode for the permission store file.
	permissionFilePerm = 0o600

	// ruleIDBytes is the random rule id size.
	ruleIDBytes = 6

	// defaultRuleResource matches every resource.
	defaultRuleResource = "*"

	// fallbackRuleID is used when random rule id generation fails.
	fallbackRuleID = "rule"
)

// EOF: "const.go"
