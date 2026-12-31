package tools // import "github.com/azorg/we/internal/tools"

Package tools provides built-in file and shell tools for the we agent.

The package exposes a small registry of JSON-Schema tools. It performs no
permission checks itself: core/agent code decides whether a tool is allowed
under the active permission mode before calling Execute.

CONSTANTS

const (
	// DefaultBashTimeout is the default shell command timeout.
	DefaultBashTimeout = 30 * time.Second

	// DefaultMaxReadBytes caps read tool output by default.
	DefaultMaxReadBytes = 256 * 1024

	// DefaultMaxOutputBytes caps captured shell output by default.
	DefaultMaxOutputBytes = 64 * 1024

	// DefaultMaxSearchLines caps grep matches by default.
	DefaultMaxSearchLines = 200
)
    Default runtime limits used when Limits leaves a field zero.

const (
	// WebSearchToolName is the built-in web search tool name.
	WebSearchToolName = "web_search"

	// WebFetchToolName is the built-in web fetch tool name.
	WebFetchToolName = "web_fetch"
)

FUNCTIONS

func CallResource(tool string, input json.RawMessage) string
    CallResource extracts the permission resource (command or path) from a tool
    call's JSON input.

func ContainsSecretContent(data []byte) bool
    ContainsSecretContent reports whether data contains a high-confidence secret
    value (private key block, cloud/API token) that must not be read by default
    even when the file name looks harmless (REQ-SEC-035).

func InstallShellRunner(run func(*exec.Cmd) error)
    InstallShellRunner binds a native process supervisor once before CLI
    dispatch.

func OptionalBuiltinNames() []string
    OptionalBuiltinNames lists built-in tools that are registered but inactive
    by default until explicitly enabled (for example via /web on or --tools).

func OutputBytes(ctx context.Context) int
    OutputBytes returns the effective maximum tool output size for ctx.

func SandboxKind() string
    SandboxKind reports the active OS sandbox backend ("linux-bwrap" or "none").

func SearchLines(ctx context.Context) int
    SearchLines returns the effective default search line limit for ctx.

func TruncateOutput(text string, max int) string
    TruncateOutput caps text at max bytes with an explicit marker.

func WebToolsEnabled(ctx context.Context) bool
    WebToolsEnabled reports whether built-in web tools are enabled in ctx.
    A mutable switch carried by ctx (WithWebToolsSwitch) wins over the static
    WithWebTools value.

func WithLimits(ctx context.Context, l Limits) context.Context
    WithLimits attaches tool limits to ctx.

func WithPrivGuard(ctx context.Context, g *PrivGuard) context.Context
    WithPrivGuard carries the guard to the shell execution boundary.

func WithWebAllowPrivate(ctx context.Context, allow bool) context.Context
    WithWebAllowPrivate permits private/local web_fetch targets for this call.
    By default private, loopback and metadata addresses are refused (SSRF).

func WithWebTools(ctx context.Context, enabled bool) context.Context
    WithWebTools marks whether built-in web tools are enabled for this
    call/session.

func WithWebToolsSwitch(ctx context.Context, sw *WebToolsSwitch) context.Context
    WithWebToolsSwitch attaches a mutable web-tools switch to ctx.

func WithWebTransport(ctx context.Context, rt http.RoundTripper) context.Context
    WithWebTransport attaches an HTTP transport (for example a configured proxy
    transport) for web tools. Nil keeps http.DefaultTransport.


TYPES

type AvailabilityFunc func(name string) (available bool, reason string)
    AvailabilityFunc reports whether a registered tool is currently available
    and, when it is not, a short reason shown to the model. Registries consult
    it on every call so a run in flight picks up tool-set changes (for example
    /web on|off) on its next model step.

type Handler func(ctx context.Context, workDir string, input json.RawMessage, pol Policy) (Result, error)
    Handler executes a tool with raw JSON input under the given guard policy.

type Limits struct {
	// BashTimeout is the default shell command timeout.
	BashTimeout time.Duration

	// MaxOutputBytes caps captured shell output.
	MaxOutputBytes int

	// MaxReadBytes caps read tool output.
	MaxReadBytes int

	// MaxSearchLines caps grep matches.
	MaxSearchLines int

	// SnapshotDir stores pre-change file snapshots (empty disables snapshots).
	SnapshotDir string

	// MemoryMB caps shell virtual memory (0: unlimited).
	MemoryMB int

	// ProcessMax caps shell process count (0: unlimited).
	ProcessMax int

	// FileSizeMB caps shell file writes in MB (0: unlimited).
	FileSizeMB int
}
    Limits configures runtime limits for built-in tools. Zero values use the
    package defaults.

type Policy struct {
	// AllowOutsideWorkspace permits paths outside the workspace root.
	AllowOutsideWorkspace bool

	// AllowProtectedWrites permits writes to agent config/rules/Git/CI paths.
	AllowProtectedWrites bool

	// AllowPrivilegeEscalation permits su/sudo/doas/pkexec/setuid actions.
	AllowPrivilegeEscalation bool

	// AllowDestructive permits destructive commands (rm -rf, dd, reset --hard).
	AllowDestructive bool

	// AllowNetwork permits network/exfiltration commands.
	AllowNetwork bool

	// AllowSecretReads permits reading known secret paths (.env, ~/.ssh, ...).
	AllowSecretReads bool

	// DisableExpandHome treats a leading ~ in file tool paths as a literal
	// workspace path instead of expanding it to the home directory
	// (config tools.expandHome=false).
	DisableExpandHome bool
}
    Policy controls the application-level safety guard for one tool call.
    The zero value is the strict default deny policy.

func AllowAllPolicy() Policy
    AllowAllPolicy returns the full-access policy (explicit
    --full-access/--yolo). The built-in Bash tool independently enforces the
    operator's privilege guard.

func ApprovedPolicy() Policy
    ApprovedPolicy returns the policy for an explicitly approved action: paths,
    network, and destructive commands are allowed. Protected config writes
    and secret reads still require full-access; the Bash privilege guard is
    independent.

func StrictPolicy() Policy
    StrictPolicy returns the default guard policy (everything restricted).

type PrivGuard struct {
	// Has unexported fields.
}
    PrivGuard carries the operator's process-local shell privilege setting.
    Its zero value, or an absent guard, keeps the protection on.

func PrivGuardFrom(ctx context.Context) *PrivGuard
    PrivGuardFrom returns the guard carried by ctx, or nil for the default.

func (g *PrivGuard) Off() bool
    Off reports whether the operator disabled the application-level check.

func (g *PrivGuard) SetOff(off bool)
    SetOff updates the guard for subsequent shell calls.

type Registry struct {
	// Has unexported fields.
}
    Registry is the tool registry component used by the agent loop.

func NewBuiltins() *Registry
    NewBuiltins returns a registry with read, write, edit, bash, grep, find and
    ls. Web tools are optional and inactive by default; use NewDefaultBuiltins
    when only default-active tools are wanted. The idx tool is registered by the
    command layer only while an index provider is active.

func NewDefaultBuiltins() *Registry
    NewDefaultBuiltins returns the default-active built-in tools without
    optional tools such as web_search/web_fetch (off by default, REQ-TOOL-004).

func NewRegistry() *Registry
    NewRegistry returns an empty tool registry.

func (r *Registry) DisabledReason(name string) string
    DisabledReason reports why a registered tool is currently unavailable.
    It returns "" when the tool is available or not registered at all.

func (r *Registry) Execute(ctx context.Context, workDir, name string, input json.RawMessage) (Result, error)
    Execute runs a tool with raw JSON input under the strict guard policy.

func (r *Registry) ExecuteWithPolicy(ctx context.Context, workDir, name string, input json.RawMessage, pol Policy) (Result, error)
    ExecuteWithPolicy runs a tool with raw JSON input under pol.

func (r *Registry) Get(name string) (Tool, bool)
    Get returns a tool by name.

func (r *Registry) Names() []string
    Names returns available registered tool names in registration order.

func (r *Registry) Register(tool Tool)
    Register adds or replaces a tool by name.

func (r *Registry) SetAvailability(fn AvailabilityFunc)
    SetAvailability installs an optional availability filter that Names,
    SortedNames, Get and ExecuteWithPolicy consult on every call (TD-014).
    A nil filter makes every registered tool available.

func (r *Registry) SortedNames() []string
    SortedNames returns registered tool names sorted alphabetically.

type Result struct {
	// Output is the textual tool result returned to the model.
	Output string

	// IsError marks a failed tool result.
	IsError bool
}
    Result is the outcome of one tool execution.

type SnapshotMeta struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Rel     string `json:"rel,omitempty"`
	Existed bool   `json:"existed"`
	Time    string `json:"time"`
}
    SnapshotMeta describes one pre-change file snapshot.

func ListSnapshots(dir string) ([]SnapshotMeta, error)
    ListSnapshots returns snapshot metadata sorted newest-first.

func RestoreSnapshot(dir, id string) (SnapshotMeta, error)
    RestoreSnapshot restores one snapshot by ID. Existing files are overwritten
    atomically; files created after a non-existing snapshot are removed.

type Tool struct {
	// Name is the unique tool name.
	Name string

	// Description is shown to the model.
	Description string

	// Schema is the JSON Schema for tool input.
	Schema map[string]any

	// Handler executes the tool.
	Handler Handler
}
    Tool is one registered tool.

type WebToolsSwitch struct {
	// Has unexported fields.
}
    WebToolsSwitch is a thread-safe web-tools switch shared between the command
    loop (/web on|off) and a run in flight: the tool set of every model step is
    evaluated from it, so a toggle applies to the current run immediately.

func NewWebToolsSwitch(enabled bool) *WebToolsSwitch
    NewWebToolsSwitch returns a switch with the given initial state.

func WebToolsSwitchFrom(ctx context.Context) *WebToolsSwitch
    WebToolsSwitchFrom returns the mutable web-tools switch carried by ctx,
    or nil when the caller only passed a static WithWebTools value.

func (s *WebToolsSwitch) Enabled() bool
    Enabled reports the current switch state; safe for concurrent use.

func (s *WebToolsSwitch) Set(enabled bool)
    Set updates the switch state; safe for concurrent use.

