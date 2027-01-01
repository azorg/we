// File: "interface.go"

package tui

import (
	"context"
	"io"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/policy"
	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/redact"
)

// Streams groups the terminal streams used by the TUI.
type Streams struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Executor runs one prompt through the agent core using the requested mode,
// model and approver. It is provided by cmd/we so the TUI reuses the core.
type Executor func(ctx context.Context, prompt string, attachments []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, onEvent func(core.Event)) (core.Result, error)

// QueueController exposes the core Agent steering/follow-up queues to the
// TUI without keeping a duplicate queue in the UI layer.
type QueueController interface {
	Steer(prompt string, attachments []llm.ContentBlock) error
	FollowUp(prompt string, attachments []llm.ContentBlock) error
	QueuedPrompts() (steering, followUps []string)
	DequeueQueues() (steering, followUps []string)
}

// Previewer builds a masked provider request preview without sending it.
type Previewer func(ctx context.Context, prompt string, attachments []llm.ContentBlock, history []llm.Message, modelRef string) (string, error)

// Summarizer asks the selected model for a compaction summary.
type Summarizer func(ctx context.Context, modelRef, prompt string) (string, error)

// ExtensionCommand is a dynamic slash command contributed by an extension.
type ExtensionCommand struct {
	Name        string
	Description string
	Subcommands []ext.CommandSubcommand
	Complete    func(prior []string, prefix string) []ext.CommandCompletion
	Run         func(args []string) (string, error)
}

// SessionState exposes branch-aware session state to extension host callbacks.
// ModelState exposes the active model to extension host callbacks.
type ModelState interface {
	ModelCurrent() string
	ModelSelect(ref string) error
}

type SessionState interface {
	StateGet(extName, key string) (any, bool, error)
	StateSet(extName, key string, value any) error
	StateDelete(extName, key string) (bool, error)
	StateList(extName string) ([]string, error)
}

// Options configures one TUI session.
type Options struct {
	Streams       Streams
	WorkDir       string
	Config        config.Config
	Permissions   *perm.Service
	ManagedPolicy *policy.Policy
	Redaction     *redact.Engine
	ModelRef      string
	TuiMode       string
	Thinking      string
	Mode          core.PermissionMode
	Executor      Executor

	// DisplayWorkDir optionally preserves the logical startup path for the footer and /cd navigation.
	DisplayWorkDir string

	// ChangeWorkDir applies a working-directory switch to the host runtime
	// (workspace config, permissions, tools and trust) for subsequent turns.
	// The TUI calls it only while idle; a non-nil error aborts the switch.
	ChangeWorkDir func(dir string, trusted bool) error

	Queue      QueueController
	Previewer  Previewer
	Summarizer Summarizer

	// BaseContextTokens estimates the system prompt and active tool schemas.
	BaseContextTokens func(modelRef string, webEnabled bool, imageHint, renderHint string) int

	// RequestAppenders supply optional manual compaction instructions.
	RequestAppenders core.RequestAppenders

	// ExtensionSettings and ExtensionChoices expose the shared settings service.
	ExtensionSettings func([]string) (string, error)
	ExtensionChoices  func([]string) []string

	// ExtensionNames returns discovered extension names for /ext completion.
	ExtensionNames func() []string

	// ExtensionShortcuts maps normalized editor chords to interactive handlers.
	// A handler reports whether it claimed a reserved key such as escape.
	ExtensionShortcuts map[string]func(context.Context, ext.ShortcutEditor) (bool, error)

	// VoiceReadShortcut identifies the installed voice toggle allowed during a turn.
	VoiceReadShortcut string

	// ExtensionCommands are dynamic slash commands advertised by extensions.
	ExtensionCommands []ExtensionCommand

	// UIHost is the shared UI bridge used by extension UI API calls.
	UIHost *UIHost

	// ExtensionEvent delivers lifecycle events (session_*, model_select,
	// thinking_level_select, user_bash) to extension hooks.
	ExtensionEvent func(name string, payload map[string]any)

	// ExtensionSessionScope clears the old timer generation before a session
	// transition and publishes the new identity and history after it completes.
	// An empty ID keeps the timer scope closed.
	ExtensionSessionScope func(id, workdir string, history []llm.Message)

	// ExtensionSessionState receives the active session state bridge once.
	ExtensionSessionState func(SessionState)

	// ExtensionModelState receives the active model state bridge once.
	ExtensionModelState func(ModelState)
	SessionStore        *sessionpkg.FileStore

	// InitialSession preloads an existing or forked session into the TUI.
	InitialSession *sessionpkg.Session

	// NewSessionID reserves the session id announced at startup for a new
	// session before its first save.
	NewSessionID string

	// SessionName sets the display name for a newly started session.
	SessionName string

	// Resume opens the interactive session picker on startup.
	Resume bool

	// ModelsPatterns limits the model picker and Ctrl+P cycling to matches.
	ModelsPatterns []string

	// ExtensionPaths loads explicit extension paths (--extension/-e).
	ExtensionPaths []string

	// NoExtensions disables extension discovery but still honors explicit paths.
	NoExtensions bool

	// SkillPaths loads explicit skill files/directories (--skill).
	SkillPaths []string

	// NoSkills disables skill discovery but still honors explicit paths.
	NoSkills bool

	// PromptPaths loads explicit prompt template files/directories.
	PromptPaths []string

	// NoPrompts disables prompt template discovery but honors explicit paths.
	NoPrompts bool

	// ThemePaths loads explicit theme files/directories (--theme).
	ThemePaths []string

	// NoThemes disables user theme discovery but still honors built-ins/explicit paths.
	NoThemes bool

	// SkillsChanged is called after resources load with the current model
	// skill catalog entries for subsequent requests.
	SkillsChanged func([]core.SkillCatalogEntry)

	// InitialTheme overrides the initial theme for this run (--use-theme).
	InitialTheme string

	// NoMCP disables MCP startup and hides MCP from startup resource sections.
	NoMCP bool

	// NoTools disables extension/tool loading and hides tool extensions.
	NoTools bool

	// NoContextFiles excludes AGENTS.md/CLAUDE.md context instructions.
	NoContextFiles bool

	// MCPResources lists loaded MCP servers with scope for startup sections.
	MCPResources []string

	// ProjectTrusted overrides the stored project trust decision when non-nil.
	ProjectTrusted *bool

	// SkipSetupWizard disables auto-opening the setup wizard on missing config.
	SkipSetupWizard bool

	// AppletOperation runs a per-file command operation through the CLI
	// applet implementation (mcp enable|disable|expose|probe|call|login|logout,
	// permissions mode) so the TUI and CLI share one behavior (W-REQ-13).
	AppletOperation func(command, op string, args []string) (string, error)

	// IndexOperation runs one `we idx` subcommand through the CLI applet
	// (facade) and returns its combined printed output; arguments exclude
	// the leading "idx". A non-zero applet exit is returned as an error.
	IndexOperation func(args []string) (string, error)

	// Minillm activates and reports the runtime we/minillm pseudo-model
	// managed by the host (nil when unavailable in this session).
	Minillm MinillmController

	// MinillmOffer requests the first-run offer to download the we-minillm
	// model weights when no models are configured and no local model exists.
	MinillmOffer bool
}

// MinillmModel describes one downloadable we-minillm model for the TUI offer.
type MinillmModel struct {
	// ID is the model identifier passed to the download (empty: default).
	ID string

	// Filename is the GGUF file name.
	Filename string

	// Size is the download size in bytes.
	Size int64

	// Default reports whether this is the default model.
	Default bool
}

// MinillmController exposes the runtime we/minillm pseudo-model to the TUI.
// The host probes or starts we-minillm and registers the runtime provider in
// the session config; the TUI only selects the canonical we/minillm reference.
type MinillmController interface {
	// Status reports availability without starting a process.
	Status() string

	// Ensure makes we/minillm available (probes a running server or starts
	// we-minillm) and returns a short description such as
	// "running at http://127.0.0.1:11435/v1".
	Ensure() (string, error)

	// Register adds the runtime "we" provider to cfg when we/minillm is
	// active, so cfg.Resolve("we/minillm") succeeds.
	Register(cfg *config.Config)

	// Off returns the configured default model reference to switch back to
	// (empty when none is configured).
	Off() string

	// SetOptions configures the we/minillm profile for subsequent requests:
	// contextWindow is the serving context in tokens (0 resets the default)
	// and full selects the full prompt profile instead of the compact one.
	SetOptions(contextWindow int, full bool)

	// Full reports whether the full prompt profile is active for we/minillm.
	Full() bool

	// NeedsDownload reports whether the we-minillm executable exists but its
	// model weights are not downloaded yet.
	NeedsDownload() bool

	// Models returns the downloadable we-minillm models (default first).
	Models() []MinillmModel

	// Download downloads modelID into the agent models directory and returns
	// the ready path; progress receives diagnostic lines when non-nil.
	Download(ctx context.Context, modelID string, progress func(string)) (string, error)
}

// App is the TUI component contract.
type App interface {
	// Run starts the interactive session and returns when the user exits.
	Run(ctx context.Context, opts Options) error
}

// EOF: "interface.go"
