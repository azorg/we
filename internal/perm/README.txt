package perm // import "github.com/azorg/we/internal/perm"


CONSTANTS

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
    Permission directive names accepted as shorthands by CLI, TUI and config.

const (
	// PermissionsAltYAMLFile is the alternate YAML store filename.
	PermissionsAltYAMLFile = "permissions.yml"

	// PermissionsJSONFile is the JSON store filename.
	PermissionsJSONFile = "permissions.json"
)
    Permission store contract constants.

const (
	// DefaultAgentDirName is the fallback agent directory name.
	DefaultAgentDirName = ".we"

	// DefaultPermissionsFile is the default permission store filename.
	DefaultPermissionsFile = "permissions.yaml"
)
    Default permission store locations.


FUNCTIONS

func CanonicalWorkspace(path string) (string, error)
    CanonicalWorkspace resolves a workspace path to a canonical absolute path
    (following symlinks where the path already exists).

func DefaultDir() string
    DefaultDir returns the agent directory (WE_AGENT_DIR or ~/.we).

func StorePath(dir string) string
    StorePath returns the permission store path in dir. Existing stores are
    reused in YAML-first order (permissions.yaml/.yml/.json); new stores default
    to YAML (permissions.yaml).


TYPES

type Directive struct {
	// Name is the canonical directive name (read-all or all).
	Name string

	// Tools lists the built-in tools covered by the directive.
	Tools []string

	// Resource is the default resource pattern for the directive.
	Resource string
}
    Directive is an expanded permission preset.

func ParseDirective(value string) (Directive, bool)
    ParseDirective parses a permission directive name (read-all or all).

type Effect string
    Effect is the outcome of a permission rule.

const (
	// Allow permits the action without prompting.
	Allow Effect = "allow"

	// Ask requires explicit user approval.
	Ask Effect = "ask"

	// Deny blocks the action.
	Deny Effect = "deny"
)
    Permission effects.

func ParseEffect(value string) (Effect, error)
    ParseEffect validates an effect string.

type File struct {
	Version  int                     `json:"version" yaml:"version"`
	Projects map[string]ProjectRules `json:"projects,omitempty" yaml:"projects,omitempty"`
	User     ProjectRules            `json:"user" yaml:"user"`
}
    File is the persistent permission store format.

type ListEntry struct {
	Rule
	Workspace string `json:"workspace,omitempty" yaml:"workspace,omitempty"`
}
    ListEntry is a rule plus its effective source for CLI/TUI display.

type Mode string
    Mode is the effective permission posture.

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
    Permission modes.

func ParseMode(value string) (Mode, error)
    ParseMode validates a permission mode string. The short directives
    "read-all" (alias ask) and "all" (alias full-access) normalize to the
    canonical mode values.

type ProjectRules struct {
	Rules []Rule `json:"rules" yaml:"rules"`
}
    ProjectRules is the rule list for a workspace or the user scope.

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
    Rule is one permission rule.

type Scope string
    Scope is where a permission rule is stored.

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
    Permission scopes.

func ParseScope(value string) (Scope, error)
    ParseScope validates a scope string.

type Service struct {
	// Dir is the agent directory holding the permission store (permissions.yaml, or permissions.json as the second format).
	Dir string

	// Workspace is the canonical absolute workspace root.
	Workspace string

	// Has unexported fields.
}
    Service manages session, project, and user permission rules.

func NewService(dir, workspace string) (*Service, error)
    NewService creates a Service for dir and workspace.

func NewSessionService(workspace string) *Service
    NewSessionService creates an in-memory Service for tests. It keeps project
    and user rules in memory and never reads or writes the user permission
    store.

func (s *Service) Decide(tool, resource string) (Effect, Rule, bool)
    Decide evaluates all active rules for a tool call. Deny always wins over
    ask, and ask wins over allow. A rule with scope Once is never persisted.
    The last matching allow/ask/deny rule is reported for display.

func (s *Service) DecideExplicit(tool, resource string) (Effect, Rule, bool)
    DecideExplicit applies the same deny and ask rules as Decide, but requires
    an exact allow with a stored rule identity. Wildcards cannot grant access.

func (s *Service) Grant(scope Scope, tool, resource string, effect Effect) (Rule, error)
    Grant adds a rule for tool/resource/effect in scope.

func (s *Service) GrantDirective(scope Scope, directive, resource string, effect Effect) ([]Rule, error)
    GrantDirective adds all rules of a permission directive (read-all or all)
    atomically to scope. An empty resource uses the directive's recursive
    default ("**": all files and subdirectories). It returns the added rules.

func (s *Service) List() ([]ListEntry, error)
    List returns all effective rules for the current workspace.

func (s *Service) Reset(scope Scope) (int, error)
    Reset removes all rules in scope for the current workspace (scope empty or
    "all" resets session, project workspace entry, and user rules).

func (s *Service) Revoke(scope Scope, id, tool, resource string) (int, error)
    Revoke removes rules matching id or tool/resource across the given scope
    (empty scope searches all scopes). It returns the number removed.

func (s *Service) RevokeDirective(scope Scope, directive, resource string) (int, error)
    RevokeDirective removes the rules created by a permission directive in scope
    (empty scope searches all scopes). A custom resource pattern may be given;
    empty uses the directive default ("**"). It returns the number removed.

func (s *Service) SetWorkspace(workspace string) error
    SetWorkspace switches the canonical workspace used for subsequent permission
    decisions without replacing the service pointer. Callers MUST NOT switch
    while an agent run is using the service.

