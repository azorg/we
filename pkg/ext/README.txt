package ext // import "github.com/azorg/we/pkg/ext"


CONSTANTS

const (
	// CommandCompletionInvokePrefix identifies the reserved runtime invocation
	// name used to ask an extension for dynamic command argument completions.
	CommandCompletionInvokePrefix = "command-completion:"

	// DefaultCommandCompletionTimeout bounds one dynamic completion call.
	DefaultCommandCompletionTimeout = 500 * time.Millisecond
)
const (

	// ManifestFileName is the default extension manifest filename.
	ManifestFileName = "manifest.yaml"
)
    Immutable extension contract, filesystem and sandbox constants.

const (

	// DefaultTimeout bounds each Lua call.
	DefaultTimeout = 5 * time.Second

	// DefaultIndexTimeout bounds one index provider operation (build, query or
	// status) when LuaOptions.IndexTimeout is unset.
	DefaultIndexTimeout = 2 * time.Hour

	// DefaultIndexAPITimeout caps one workspace or private database index API call.
	DefaultIndexAPITimeout = 2 * time.Minute

	// DefaultMaxScriptBytes limits Lua/process entry script size.
	DefaultMaxScriptBytes = 1 << 20

	// DefaultMaxResultBytes limits values returned by extensions.
	DefaultMaxResultBytes = 1 << 20

	// DefaultMaxLogMessageBytes, DefaultMaxLogFields and the field bounds limit
	// records sent through we.logger.
	DefaultMaxLogMessageBytes    = 4096
	DefaultMaxLogFields          = 32
	DefaultMaxLogFieldKeyBytes   = 64
	DefaultMaxLogFieldValueBytes = 1024

	// DefaultSessionStateKeyBytes and DefaultSessionStateValueBytes bound
	// branch-aware session state entries.
	DefaultSessionStateKeyBytes   = 128
	DefaultSessionStateValueBytes = 64 << 10

	// DefaultMaxLogs caps retained extension log lines.
	DefaultMaxLogs = 200

	// DefaultProcessTimeout bounds each process-runtime RPC call.
	DefaultProcessTimeout = 15 * time.Second

	// DefaultCloseTimeout bounds graceful runtime shutdown.
	DefaultCloseTimeout = 2 * time.Second

	// DefaultMaxPackEntryBytes caps one unpacked pack entry.
	DefaultMaxPackEntryBytes = 64 << 20

	// DefaultMaxPackMetaBytes caps pack metadata entries.
	DefaultMaxPackMetaBytes = 1 << 20

	// DefaultScannerInitialBytes and DefaultScannerMaxBytes bound line scanning.
	DefaultScannerInitialBytes = 64 * 1024
	DefaultScannerMaxBytes     = 1024 * 1024

	// DefaultAgentDirName is the fallback agent directory name.
	DefaultAgentDirName = ".we"

	// DefaultStateFileName is the default extension state filename.
	DefaultStateFileName = "extensions.yaml"
)
    Default extension runtime and manifest values.

const LuaRecoveryHook = "provider_recovery_proposal"
    LuaRecoveryHook is the provides.hooks name for the recovery proposal hook.

const LuaRecoveryManifestKey = "recovery-proposal"
    LuaRecoveryManifestKey is the manifest key that declares the hook.

const LuaRecoveryPermission = "recovery-proposal"
    LuaRecoveryPermission is the manifest permission required for the recovery
    proposal hook. It is independent from the session timer permission.

const ManifestDBMaxMBDefault = 32
    ManifestDBMaxMBDefault is the default per-extension SQLite quota in MiB.

const ManifestDBMaxMBMax = 256
    ManifestDBMaxMBMax is the maximum allowed per-extension SQLite quota.

const ResponsePresentedHook = "response_presented"
    ResponsePresentedHook is emitted by the frontend after writing a final
    reply.

const ToolFilterHook = "tool_call_before"
    ToolFilterHook is reserved for synchronous authorization, not event
    delivery.


FUNCTIONS

func CommandCompletionInvokeName(name string) string
    CommandCompletionInvokeName returns the reserved runtime invocation name for
    one extension command.

func DescriptionText(d any) string
    DescriptionText returns a readable description (string or {ru,en}).

func ExpandPrompt(content, args string) string
    ExpandPrompt substitutes $ARGUMENTS and $1..$N placeholders.

func ExtensionEnabled(dir, name string, enabled, disabled []string) bool
    ExtensionEnabled reports the effective enabled state for name with
    config-level enabled/disabled lists merged over persisted state: an entry
    in disabled wins, a non-empty enabled list enables only listed extensions,
    and otherwise the persisted state applies (default true).

func GenerateSigningKey() (privPEM, pubPEM []byte, fingerprint string, err error)
    GenerateSigningKey creates an Ed25519 private/public key pair in PEM form
    and returns the SHA-256 fingerprint of the public key.

func HasToolFilter(m Manifest) bool
    HasToolFilter reports explicit manifest opt-in, independent of register().

func InspectPack(packPath, trustedKeysDir string) (Manifest, PackMeta, error)
    InspectPack verifies pack checksums/signature, parses the manifest,
    and reports the review hash and signature trust status without extracting.

func Install(packPath, destRoot string, overwrite bool) (Info, Manifest, error)
    Install verifies and extracts a .we-pack into destRoot/<name> without
    executing its contents. Existing destination requires overwrite=true.

func InstallWithOptions(packPath, destRoot string, opts InstallOptions) (Info, Manifest, PackMeta, error)
    InstallWithOptions verifies, extracts and installs a .we-pack without
    executing its contents.

func IsEnabled(dir, name string) bool
    IsEnabled reports whether name is enabled (unset defaults to true).

func Lint(dir string) (Manifest, []Diagnostic, error)
    Lint validates the manifest and entry file in dir.

func LoggerHint(m Manifest) (level, format string)
    LoggerHint returns validated manifest logger hints (level, format).

func ManifestDBMaxMB(m Manifest) (int, bool)
    ManifestDBMaxMB parses permissions.limits.db-max-mb. The boolean result is
    false for an invalid value; an absent field returns the default and true.

func ManifestPath(dir string) string
    ManifestPath returns the manifest path in dir (YAML default, JSON second).

func ManifestProvides(m Manifest, key string) []any
    ManifestProvides returns normalized entries for one provides key
    (tools/commands/hooks/providers/renderers) from a manifest.

func MigrateManifestFile(path string) (bool, error)
    MigrateManifestFile rewrites the legacy api_version manifest key to the
    canonical api-version while preserving YAML comments and unrelated lines.
    It returns whether the file changed.

func New(baseDir, name, runtime string) (string, error)
    New scaffolds a new extension directory with manifest, entry and README.

func ParseFrontmatter(text string) (map[string]string, string, error)
    ParseFrontmatter splits optional YAML-like frontmatter (--- ... ---) from
    markdown content and returns simple key:value fields.

func PermissionAllowsHost(perms map[string]any, host string) bool
    PermissionAllowsHost reports whether permissions.net allows host.

func PermissionAllowsName(perms map[string]any, kind, name string) bool
    PermissionAllowsName reports whether a manifest permission list allows name.

func PublicKeyFingerprint(pub ed25519.PublicKey) string
    PublicKeyFingerprint returns the SHA-256 hex fingerprint of an Ed25519 key.

func ResolveSkillFile(path string) string
    ResolveSkillFile returns the SKILL.md file for a skill directory or the
    given file path unchanged.

func Runtimes() []string
    Runtimes lists supported extension runtimes.

func SaveState(dir string, st ExtensionState) error
    SaveState writes extension state atomically with 0600 permissions.

func SetEnabled(dir, name string, enabled bool) error
    SetEnabled persists the enabled flag for name.

func StatePath(dir string) string
    StatePath returns the extension state store path in dir (extensions.yaml
    default; extensions.json is the second/legacy format when present).

func Uninstall(root, name string) error
    Uninstall removes an installed extension directory under root after
    validating its name and manifest. It refuses symlinks and paths outside
    root.

func ValidIndexID(id string) bool
    ValidIndexID reports whether id is a valid index provider identifier.

func ValidateName(name string) error
    ValidateName checks an extension identifier against the manifest rules.

func ValidateSkill(path string) (Skill, []Diagnostic, error)
    ValidateSkill validates one SKILL.md file or skill directory: YAML
    frontmatter with a valid name and description plus a non-empty Markdown
    body. It returns the parsed skill even when diagnostics are present.

func WithShortcutEditor(ctx context.Context, editor ShortcutEditor) context.Context
    WithShortcutEditor supplies the input owner's callbacks to a shortcut only.


TYPES

type AsyncEditorUI interface {
	RequestEditorText(text string, valid func(submit bool) bool) uint64
	CancelEditorText(id uint64) bool
	EditorTextStatus(id uint64) string
}
    AsyncEditorUI is implemented by UI hosts that can queue one verified text
    for the TUI editor (submit when empty, insert at cursor otherwise) and
    report its terminal state.

type CommandCompletion struct {
	Name        string
	Description string
}
    CommandCompletion is one dynamic argument completion candidate returned by
    an extension command.

func ParseCommandCompletions(raw any) []CommandCompletion
    ParseCommandCompletions normalizes a raw dynamic completion result from a
    Lua or process runtime: an array of strings or objects with name/value and
    an optional description. Malformed entries are skipped and the result is
    bounded to at most 32 unique candidates.

type CommandSubcommand struct {
	Name        string
	Description string
}
    CommandSubcommand describes a static first-argument hint for an extension
    command.

type DBHandle interface {
	// Exec runs one statement that returns no rows and reports changes and
	// the last inserted row id.
	Exec(ctx context.Context, query string, args []any) (changes int64, lastInsertID int64, err error)

	// Query runs one SELECT-like statement and returns up to maxRows rows as
	// column-name/value maps.
	Query(ctx context.Context, query string, args []any, maxRows int) ([]map[string]any, error)

	// Begin starts an immediate transaction on the handle.
	Begin(ctx context.Context) error

	// Commit commits the active transaction.
	Commit(ctx context.Context) error

	// Rollback rolls back the active transaction.
	Rollback(ctx context.Context) error

	// UserVersion returns PRAGMA user_version for migrations.
	UserVersion(ctx context.Context) (int64, error)

	// SetUserVersion sets PRAGMA user_version to a non-negative 31-bit value.
	SetUserVersion(ctx context.Context, version int64) error

	// Close closes the connection; further calls return an error.
	Close() error
}
    DBHandle is one isolated SQLite handle exposed to a Lua extension through
    we.db.open. The host implements SQL isolation, permissions, quotas,
    transactions and statement limits; the Lua runtime only validates and
    converts values.

type Diagnostic struct {
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}
    Diagnostic is one lint/validation message.

func Validate(m Manifest) []Diagnostic
    Validate checks manifest fields and permission safety (deny-by-default).

type ExtensionState struct {
	// Extensions maps extension name to enabled state.
	Extensions map[string]bool `yaml:"extensions,omitempty" json:"extensions,omitempty"`
}
    ExtensionState stores per-extension enabled flags by name (default true).

func LoadState(dir string) (ExtensionState, error)
    LoadState reads extension state (missing file => empty/default states).

type IndexDecl struct {
	ID        string
	Contract  int
	Languages map[string][]string
	Kinds     []string
	Actions   []string
}
    IndexDecl is the validated index provider declaration from provides.index.

func ManifestIndexDecl(m Manifest) (IndexDecl, bool, error)
    ManifestIndexDecl parses and validates the provides.index declaration.
    It returns (decl, true, nil) when present and declared, (zero, false,
    nil) when absent, and an error with a safe English message when invalid.

type IndexFileInfo struct {
	// Path is the slash-separated path relative to the workspace root.
	Path string

	// Size is the file size in bytes.
	Size int64

	// ModTime is the modification time in Unix nanoseconds.
	ModTime int64
}
    IndexFileInfo is one allowed workspace file reported by the index broker.

type IndexFingerprint struct {
	// Path is the slash-separated path relative to the workspace root.
	Path string

	// SHA256 is the lowercase hex content digest.
	SHA256 string

	// Size is the file size in bytes.
	Size int64

	// ModTime is the modification time in Unix nanoseconds.
	ModTime int64
}
    IndexFingerprint is the content digest and metadata of one workspace file.

type Info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Runtime   string `json:"runtime"`
	Path      string `json:"path"`
	Valid     bool   `json:"valid"`
	Entry     string `json:"entry,omitempty"`
	ErrorText string `json:"error,omitempty"`
}
    Info describes a discovered extension.

func List(roots ...string) []Info
    List discovers extensions in roots (directories containing
    manifest.yaml/json).

type InstallOptions struct {
	Overwrite      bool
	TrustedKeysDir string
}
    InstallOptions controls pack installation.

type LuaCapabilities struct {
	// ConfigGet reads one schema key (for example "theme" or "config:theme").
	ConfigGet func(key string) (any, error)

	// ConfigSet writes one schema key within the allowed configuration schema.
	ConfigSet func(key string, value any) error

	// ConfigSchema returns the allowed configuration schema description.
	ConfigSchema func() (any, error)

	// NetRequest performs one HTTP request to a domain allowed by permissions.net.
	// Task-enabled hosts must support concurrent calls and stop on cancellation.
	NetRequest func(ctx context.Context, method, url string, opts map[string]any) (any, error)

	// NetRequestUnlisted asks the host to confirm a host not listed in
	// permissions.net when permissions.net-ask is enabled.
	NetRequestUnlisted func(ctx context.Context, method, url string, opts map[string]any) (any, error)

	// ModelComplete runs one LLM completion when permissions.model is granted.
	// Task-enabled hosts must support concurrent calls and stop on cancellation.
	ModelComplete func(ctx context.Context, messages []any, opts map[string]any) (any, error)

	// ModelStream emits only display text, never reasoning, and returns the
	// same final shape as ModelComplete. Do not call emit after returning.
	ModelStream func(context.Context, []any, map[string]any, func(string)) (any, error)

	// ModelList returns configured model metadata (non-secret fields).
	ModelList func() (any, error)

	// ModelCurrent returns the active model reference.
	ModelCurrent func() (string, error)

	// ModelSelect switches the active model in the interactive host.
	ModelSelect func(ref string) error

	// DBOpen opens one isolated SQLite database when permissions.db is granted.
	DBOpen func(ctx context.Context, name string) (DBHandle, error)

	// DBList returns sorted names of the extension SQLite databases.
	DBList func(ctx context.Context) ([]string, error)

	// IndexScan lists allowed workspace files through the restricted broker.
	IndexScan func(ctx context.Context, extensions []string, limit int) ([]IndexFileInfo, bool, error)

	// IndexRead reads one allowed regular workspace file as text.
	IndexRead func(ctx context.Context, path string) (string, error)

	// IndexFingerprint returns content digests for allowed workspace files.
	IndexFingerprint func(ctx context.Context, paths []string) ([]IndexFingerprint, error)

	// IndexDBOpen opens the private per-provider index database for the root.
	IndexDBOpen func(ctx context.Context, providerID string) (DBHandle, error)

	// IndexDBBytes returns the private index storage size in bytes for the root.
	IndexDBBytes func(ctx context.Context, providerID string) (int64, error)

	// AgentSpawn starts a subagent when permissions.agent allows the role.
	AgentSpawn func(ctx context.Context, role, prompt string, opts map[string]any) (any, error)

	// SessionMessages returns the current session messages read-only.
	SessionMessages func() (any, error)

	// SessionStateGet/Set/Delete/List access branch-aware session state.
	SessionStateGet    func(key string) (any, bool, error)
	SessionStateSet    func(key string, value any) error
	SessionStateDelete func(key string) (bool, error)
	SessionStateList   func() ([]string, error)

	// Context returns the active session ID and workdir for ctx fields.
	Context func() (sessionID, workdir string)

	// WSDial dials one WebSocket URL allowed by permissions.net (or
	// permissions.net-ask via WSDialUnlisted).
	WSDial         func(ctx context.Context, rawURL string, opts map[string]any) (WSConn, error)
	WSDialUnlisted func(ctx context.Context, rawURL string, opts map[string]any) (WSConn, error)

	// OAuthPostForm posts one application/x-www-form-urlencoded OAuth request
	// and returns the parsed JSON object (or {"error": code}).
	OAuthPostForm func(ctx context.Context, endpoint string, form map[string]string) (map[string]any, error)

	// OAuthAuthorizeStart/Poll/Cancel run the non-blocking browser PKCE flow.
	OAuthAuthorizeStart  func(ctx context.Context, opts map[string]any) (map[string]any, error)
	OAuthAuthorizePoll   func(ctx context.Context, handle string) (map[string]any, error)
	OAuthAuthorizeCancel func(handle string) error

	// ProviderRegister/ProviderRemove manage dynamic providers at runtime.
	ProviderRegister func(spec map[string]any) error
	ProviderRemove   func(name string) error

	// AuthSet/AuthStatus/AuthDelete manage stored credentials without
	// returning secret values.
	AuthSet    func(provider, typ, secret string) error
	AuthStatus func(provider string) (map[string]any, error)
	AuthDelete func(provider string) error

	// StorageGet/StorageSet/StorageDelete/StorageList persist per-extension
	// storage values. List returns keys matching prefix, sorted.
	StorageGet    func(key string) (any, bool, error)
	StorageSet    func(key string, value any) error
	StorageDelete func(key string) (bool, error)
	StorageList   func(prefix string) ([]string, error)

	// Log accepts one validated structured extension log record.
	Log func(level, message string, fields map[string]any) error

	// EmitEvent emits an internal extension event.
	EmitEvent func(name string, payload any) error
}
    LuaCapabilities is the host-side capability contract exposed to Lua
    extensions (SPEC-D 5.2). All calls are checked against manifest permissions
    by the Lua runtime before the callback is invoked.

type LuaOptions struct {
	// Timeout limits each initialization/invoke/event call (default 5s).
	Timeout time.Duration

	// MaxScriptBytes limits the entry script size (default 1 MiB).
	MaxScriptBytes int

	// MaxModuleBytes limits one required module file (default 1 MiB).
	MaxModuleBytes int

	// MaxTotalBytes limits the sum of all required modules per runtime
	// (default 4 MiB).
	MaxTotalBytes int

	// MaxModules limits the number of required modules (default 64).
	MaxModules int

	// MaxModuleDepth limits nested require calls (default 8).
	MaxModuleDepth int

	// MaxResultBytes limits the JSON result value returned by invoke/register (default 1 MiB).
	MaxResultBytes int

	// MaxLogs caps retained log lines (default 200).
	MaxLogs int

	// WorkDir is the workspace root used by capability APIs (fs/exec).
	WorkDir string

	// SettingsDir is set only for verified user installations; empty means temporary.
	SettingsDir string

	// UI receives optional TUI/CLI UI API calls from the extension.
	UI UI

	// TimerHost is the explicit authority for deferred session callbacks.
	// Nil disables timers and session tasks even when the manifest opts in.
	TimerHost *LuaTimerHost

	// TaskGrant checks the explicit session-tasks rule independently of timers.
	// It must tolerate concurrent calls and must not access the Lua VM.
	TaskGrant func(workspace string) string

	// TimerGrant returns the current explicit grant identity for the captured
	// workspace, or empty on denial. It must be safe for concurrent calls.
	TimerGrant func(workspace string) string

	// TimerFrontendOwned blocks direct calls into unsynchronized UI-thread state
	// from the deferred worker. It does not affect ordinary Lua invocations.
	TimerFrontendOwned bool

	// EditorGrant rechecks an explicit editor-read/write/submit grant for the
	// captured installation and workspace. Nil disables asynchronous editor
	// delivery; an empty result denies the permission.
	EditorGrant func(permission string) string

	// IndexGrant rechecks the explicit index capability grant for the captured
	// installation and workspace. Nil or false denies workspace and private
	// database access.
	IndexGrant func() bool

	// IndexTimeout bounds one index provider operation (build, query or
	// status). Zero or negative values select DefaultIndexTimeout.
	IndexTimeout time.Duration

	// Capabilities provides host callbacks for config/net/model/agent/
	// session/storage/events capability APIs. Missing callbacks fail closed
	// with a structured "unavailable" error.
	Capabilities LuaCapabilities
}
    LuaOptions configures the in-process Lua runtime limits.

type LuaRecoveryHost struct {
	// Has unexported fields.
}
    LuaRecoveryHost is the explicit host-side authority for the recovery
    proposal hook. Its zero value has no live scope and grants. One instance is
    used per host, not per Lua VM. Before changing live scope, update it with
    SetScope; publish it only when the session, branch, and workspace are ready.
    Active failures (bad compile or grant registration) must fail closed through
    FailClosed and cannot be cleared on the same host instance.

func (h *LuaRecoveryHost) Close()
    Close permanently closes the host and invalidates all snapshots. It clears
    entries and scope and cannot be undone.

func (h *LuaRecoveryHost) FailClosed()
    FailClosed permanently marks this host as unsafe for automatic recovery.
    A failure from an active subscriber (including compile or grant failure)
    must call FailClosed rather than disappear as an empty subscriber set.

func (h *LuaRecoveryHost) Register(name string, program *LuaRecoveryProgram, grantID string, grant func(workdir string) string) error
    Register adds one hook participant at the next stable order position.
    The grant callback must be safe for concurrent calls and return the current
    explicit grant identity for the captured workspace, or empty on denial.
    Invalid compile or grant inputs call FailClosed; duplicate names and the
    eight participant limit are rejected without changing existing entries.

func (h *LuaRecoveryHost) Remove(name string)
    Remove deletes one participant and invalidates snapshots by advancing the
    host epoch. Removing an unknown name still invalidates old snapshots.

func (h *LuaRecoveryHost) SetScope(sessionID, branch, workdir string, trusted bool)
    SetScope replaces the live scope and invalidates all previous snapshots,
    even when reopening the same session or branch. Empty session, branch,
    or workdir clears the scope. The trusted flag is stored with the scope.

func (h *LuaRecoveryHost) Snapshot(ctx context.Context) (LuaRecoverySnapshot, error)
    Snapshot returns a stable ordered snapshot of at most eight registered
    participants. Missing scope, missing trust, closed or failed hosts, more
    than eight participants, a canceled context, or a stale grant fail closed
    with an error. Authoritative emptiness returns an empty Calls slice.

type LuaRecoveryProgram struct {
	// Has unexported fields.
}
    LuaRecoveryProgram is a compiled and validated pure Lua recovery proposal
    hook. It is immutable after compilation and safe for concurrent evaluation.
    Every evaluation uses a fresh restricted Lua state without libraries.

func CompileLuaRecoveryProgram(source []byte) (program *LuaRecoveryProgram, err error)
    CompileLuaRecoveryProgram compiles a hook body and strongly validates the
    resulting gopher-lua prototypes before accepting it. The body is wrapped
    as return function(input) ... end and must be at most 2 KiB. Only pure
    conditionals, local tables, and primitive constants are allowed.

type LuaRecoverySnapshot struct {
	// Current reports whether the captured scope and participants are still
	// valid for this call.
	Current func(context.Context) bool

	// Calls are ordered by registration order and bounded by eight entries.
	Calls []func(context.Context, string, int) (string, int64, error)
}
    LuaRecoverySnapshot is an immutable ordered snapshot of granted hook
    participants. Current revalidates the captured scope, trust, lifecycle,
    epoch, and grants. Calls return a proposal kind ("delay" or "deny"),
    or an empty kind for abstention, with the delay in milliseconds. Errors fail
    closed; callers must not interpret them as abstention.

type LuaRuntime struct {
	L *lua.LState

	// Has unexported fields.
}
    LuaRuntime is an in-process gopher-lua extension runtime with a restricted,
    deny-by-default environment (no os/io/package/dofile/loadfile).

func StartLua(dir string, m Manifest, opts LuaOptions) (*LuaRuntime, error)
    StartLua launches a Lua extension from its manifest entry.

func (r *LuaRuntime) Close()
    Close closes the runtime without invoking shutdown().

func (r *LuaRuntime) Event(ctx context.Context, name string, payload any) error
    Event invokes registered event handlers and event(name, payload) if present.
    Handler errors are collected without preventing remaining handlers from
    running.

func (r *LuaRuntime) FilterToolCall(ctx context.Context, id, tool, resource string) string
    FilterToolCall runs the decision function under the VM lock. An empty action
    means failure; VM diagnostics never become tool results.

func (r *LuaRuntime) IndexRegistration() (string, int, []string)
    IndexRegistration returns the registered index provider id, contract version
    and sorted operation names; id is empty when nothing is registered.

func (r *LuaRuntime) Invoke(ctx context.Context, name string, args map[string]any) (json.RawMessage, error)
    Invoke calls invoke(name, arguments) and returns its JSON-encoded result.

func (r *LuaRuntime) Logs() []string
    Logs returns retained extension log lines.

func (r *LuaRuntime) Register(ctx context.Context) (Registration, error)
    Register calls the script's register() function if present and merges
    registrations collected via global register* helpers.

func (r *LuaRuntime) Reload(ctx context.Context) error
    Reload re-initializes the Lua state and re-runs the entry script.

func (r *LuaRuntime) RequestAppend(ctx context.Context, stage string, data map[string]any) (string, error)
    RequestAppend evaluates a permitted stage against an isolated metadata
    table. The host never interprets a result as a message, command or tool
    descriptor.

func (r *LuaRuntime) ShortcutHandlers() map[string]func(context.Context, string) (bool, error)
    ShortcutHandlers snapshots registered functions for interactive hosts only.
    The host supplies a canonical key, never editor contents or raw input. A
    handler may return true to claim the reserved escape key; the host consumes
    any other registered shortcut key regardless of the returned value.

func (r *LuaRuntime) Shutdown(ctx context.Context) error
    Shutdown calls shutdown() if present and closes the Lua state.

type LuaTimerHost struct {
	// Has unexported fields.
}
    LuaTimerHost is the explicit host-side timer authority. Its zero value has
    neither a live scope nor grants. Use one instance per host, not per Lua VM.
    Before mutating live host state, clear the scope; publish the new scope
    only when the session, branch, workspace and capability sinks are ready.
    Canceling a callback does not roll back its effects. Hosts must fence
    their capability sinks against stale session state and honor callback
    cancellation. A name grant must be bound by the host to a verified,
    unambiguous extension identity.

func (h *LuaTimerHost) Close()
    Close permanently stops scheduling and cancels and drains admitted
    callbacks. It has the same calling restrictions as SetScope.

func (h *LuaTimerHost) RunningTasks() bool
    RunningTasks reports whether any session task for the active scope is still
    running. Pending timers alone do not count; a one-shot CLI waits only for
    work already launched for the current presentation.

func (h *LuaTimerHost) SetGrant(name string, allowed bool)
    SetGrant changes the explicit grant for a manifest name. Revocation cancels
    pending and executing work and cannot be undone for already scheduled
    timers.

func (h *LuaTimerHost) SetScope(sessionID, branch, workdir string, trusted bool)
    SetScope replaces the live scope and invalidates all previous work, even
    when reopening the same session or branch. Empty fields clear the scope.
    It cancels and drains previously admitted callbacks. Do not call it from
    those callbacks or while holding a lock needed by their capability sinks.

type Manifest struct {
	// Name is the extension identifier.
	Name string `yaml:"name" json:"name"`

	// Version is the SemVer version.
	Version string `yaml:"version" json:"version"`

	// APIVersion must be "1".
	APIVersion string `yaml:"api-version" json:"api-version"`

	// Runtime is prompt, lua, go, python, mcp, or skill.
	Runtime string `yaml:"runtime" json:"runtime"`

	// Description is a string or {ru,en} mapping.
	Description any `yaml:"description,omitempty" json:"description,omitempty"`

	// Entry is the entry file relative to the extension directory.
	Entry string `yaml:"entry,omitempty" json:"entry,omitempty"`

	// Config defines typed extension settings, not host configuration.
	Config SettingSchema `yaml:"config,omitempty" json:"config,omitempty"`

	// Logger holds optional manifest logger hints (level, format); user settings win.
	Logger map[string]any `yaml:"logger,omitempty" json:"logger,omitempty"`

	// Permissions lists explicit capabilities (default deny).
	Permissions map[string]any `yaml:"permissions,omitempty" json:"permissions,omitempty"`

	// Provides lists tools/commands/hooks/providers/renderers.
	Provides map[string]any `yaml:"provides,omitempty" json:"provides,omitempty"`

	// Flags lists registered long flags.
	Flags []string `yaml:"flags,omitempty" json:"flags,omitempty"`
}
    Manifest is the extension manifest (manifest.yaml|json).

func LoadManifest(path string) (Manifest, error)
    LoadManifest reads a manifest.yaml|json file.

func Pack(dir, outPath string) (string, Manifest, error)
    Pack writes a .we-pack (tar.gz) with manifest, files and MANIFEST.sha256.

func PackSigned(dir, outPath, keyPath string) (string, Manifest, error)
    PackSigned writes a .we-pack and adds MANIFEST.sig signed by the Ed25519
    private key in keyPath.

type PackMeta struct {
	ReviewHash        string `json:"review-hash"`
	Signed            bool   `json:"signed"`
	SignatureStatus   string `json:"signature-status"` // none|verified|untrusted
	SignerFingerprint string `json:"signer-fingerprint,omitempty"`
}
    PackMeta describes the review hash and signature of a .we-pack.

type Prompt struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	Path    string `json:"path"`
}
    Prompt is a loaded markdown prompt template (/name).

func LoadPromptPaths(paths ...string) []Prompt
    LoadPromptPaths loads explicit prompt template files or directories
    (--prompt-template). Directories contribute their direct markdown files.

func LoadPrompts(roots ...string) []Prompt
    LoadPrompts discovers markdown prompt templates under roots/*.md.

type Registration struct {
	// Tools are tool definitions advertised by the extension.
	Tools []any `json:"tools,omitempty"`

	// Commands are command definitions advertised by the extension.
	Commands []any `json:"commands,omitempty"`

	// Hooks are hook names advertised by the extension.
	Hooks []any `json:"hooks,omitempty"`

	// Shortcuts are shortcut registrations advertised by the extension.
	Shortcuts []any `json:"shortcuts,omitempty"`

	// Flags are long-flag registrations advertised by the extension.
	Flags []any `json:"flags,omitempty"`

	// Providers are declarative provider specifications advertised by the extension.
	Providers []any `json:"providers,omitempty"`

	// Renderers are UI renderer registrations advertised by the extension.
	Renderers []any `json:"renderers,omitempty"`
}
    Registration is the normalized register response from a process extension.

type RuntimeClient struct {
	// Has unexported fields.
}
    RuntimeClient is a JSON-RPC 2.0 stdio client for process extensions (Go and
    Python runtimes per SPEC-D 5.9). Every call is line-delimited JSON.

func StartRuntime(dir string, m Manifest) (*RuntimeClient, error)
    StartRuntime validates and launches a Go or Python process extension.

    Go extensions must provide an executable entry (a built binary, not a .go
    source file); Python extensions run with the system python3. Lua and other
    runtimes return a RuntimeUnavailableError. No permissions are granted
    implicitly: permissions remain deny-by-default and callers must enforce the
    declared manifest permissions before invoking the process.

func (c *RuntimeClient) Close() error
    Close terminates the extension process and closes pipes.

func (c *RuntimeClient) Event(ctx context.Context, name string, payload any) error
    Event sends a lifecycle notification event to the extension.

func (c *RuntimeClient) File() string
    File returns the extension directory associated with the client.

func (c *RuntimeClient) Initialize(ctx context.Context) (map[string]any, error)
    Initialize performs the initialize handshake with manifest and permissions.

func (c *RuntimeClient) Invoke(ctx context.Context, name string, args map[string]any) (json.RawMessage, error)
    Invoke calls one registered tool/command by name with arguments.

func (c *RuntimeClient) Register(ctx context.Context) (Registration, error)
    Register calls register and returns advertised tools/commands/hooks plus
    manifest declares (provided tools/commands/hooks/providers/renderers).

func (c *RuntimeClient) SetCapabilities(caps LuaCapabilities)
    SetCapabilities installs optional host capability callbacks for process
    extensions (config/net/model/agent/session/storage/events).

func (c *RuntimeClient) SetUI(ui UI)
    SetUI installs the optional UI API bridge for process extensions.

func (c *RuntimeClient) Shutdown(ctx context.Context) error
    Shutdown calls shutdown, closes the process, and waits for exit.

type RuntimeUnavailableError struct {
	Runtime string
	Reason  string
}
    RuntimeUnavailableError reports a missing or unsupported runtime.

func (e *RuntimeUnavailableError) Error() string

type SettingSchema map[string]map[string]any
    SettingSchema describes a flat set of scalar extension options.

func (schema SettingSchema) Parse(key, text string) (any, error)
    Parse converts a command argument without coercing strings or booleans.

type Settings struct {
	// Has unexported fields.
}
    Settings owns a validated schema and its overrides, never the host
    configuration.

func NewSettings(agentDir string, m Manifest) (*Settings, error)
    NewSettings uses in-memory overrides when agentDir is empty.

func (s *Settings) Get(key string) (any, string, error)
    Get returns a scalar and its source: user, temporary, legacy or default.

func (s *Settings) Set(key string, value any) error
    Set validates the value before writing. A nil value resets the override.

type ShortcutEditor struct {
	Reserve  func() bool
	Schedule func(TaskDelivery)
	Recheck  func(context.Context, string) string
	Grant    func(permission string) string
	Read     func() string
	Prepare  func(method, text string) func()
}
    ShortcutEditor grants access only for the duration of one interactive call.
    Prepare validates the operation and returns a synchronous commit function.

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Content     string `json:"content"`
	Path        string `json:"path"`

	// DisableModelInvocation excludes the skill from the model prompt catalog.
	DisableModelInvocation bool `json:"disable-model-invocation,omitempty"`
}
    Skill is a loaded SKILL.md resource.

func LoadSkillPaths(paths ...string) []Skill
    LoadSkillPaths loads explicit skill files or directories (--skill).
    A path may be a markdown skill file, a directory containing SKILL.md,
    or a directory of skill subdirectories/markdown files.

func LoadSkills(roots ...string) []Skill
    LoadSkills discovers SKILL.md files under roots/<name>/SKILL.md and
    root/<name>.md? (skills are directories with SKILL.md). Sorted by name.

type TaskDelivery struct {
	Done   <-chan struct{}
	Method string
	Cancel func()
	Take   func(context.Context) (string, bool)
}
    TaskDelivery binds one process result to one invocation. Only the input
    owner may consume it. It holds no Lua values or editor mutation callbacks.

type UI interface {
	Notify(text string)
	SetStatus(text string)
	SetWidget(position, text string)
	SetHeader(text string)
	SetFooter(text string)
	SetWorkingMessage(text string)
	SetWorkingIndicator(text string)
	SetHiddenThinkingLabel(text string)
	Select(ctx context.Context, title string, options []string) (string, error)
	Confirm(ctx context.Context, title string) (bool, error)
	Input(ctx context.Context, title, defaultValue string) (string, error)
}
    UI is the optional UI capability contract exposed to extensions.

type WSConn interface {
	// Read returns the next message, text=true for UTF-8 text frames.
	Read(ctx context.Context) (text bool, data []byte, err error)

	// Write sends one text or binary message.
	Write(ctx context.Context, text bool, data []byte) error

	// Close sends a close frame with code and reason and waits briefly.
	Close(code int, reason string) error

	// CloseNow closes the transport immediately without a close handshake.
	CloseNow() error

	// Subprotocol returns the negotiated subprotocol (empty when none).
	Subprotocol() string
}
    WSConn is one open WebSocket connection exposed to Lua client/server
    wrappers. Implementations are provided by the host for we.ws.connect and by
    the built-in HTTP server for ws routes.

