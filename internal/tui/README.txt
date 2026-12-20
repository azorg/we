package tui // import "github.com/azorg/we/internal/tui"


CONSTANTS

const (
	// DefaultContextWindow is the context-window size used for the usage
	// indicator when the selected model does not specify one.
	DefaultContextWindow = 128000
)
    Default fallback values used by the TUI when a configuration field is empty
    or absent.


VARIABLES

var BuiltinThemeNames = []string{
	"dark", "light", "gost", "green-unix", "youth", "cyberpunk", "dracula",
	"gruvbox", "nord", "catppuccin", "tokyo-night", "one-dark", "one-half",
	"pi",
}
    BuiltinThemeNames lists the built-in themes (cterm-inspired palette set).


FUNCTIONS

func DefaultKeybindings() map[string][]string
    DefaultKeybindings returns a copy of the built-in default key bindings.

func IsKeyAction(action string) bool
    IsKeyAction reports whether action is a known configurable action id.

func IsKnownTheme(name string) bool
    IsKnownTheme reports whether name resolves to a built-in or user theme.

func IsTerminal(f *os.File) bool
    IsTerminal reports whether f is connected to a terminal.

func KeyActionDesc(action string) string
    KeyActionDesc returns the human description of a keybinding action.

func KeyActions() []string
    KeyActions returns the ordered configurable keybinding actions.

func KeybindingsPath() string
    KeybindingsPath returns the effective keybindings file path.

func Paint(text, code string, colors bool) string
    Paint wraps text in an SGR sequence; it returns plain text when code is
    empty or colors are disabled.

func ParseKeybindingList(action, raw string) ([]string, error)
    ParseKeybindingList parses and normalizes a keybinding list for an action.

func ThemeNames() []string
    ThemeNames lists built-in and user theme names (sorted).

func VisibleWidthLine(s string) int
    VisibleWidthLine returns visible width of one line (exported wrapper used by
    tests via markdown).


TYPES

type App interface {
	// Run starts the interactive session and returns when the user exits.
	Run(ctx context.Context, opts Options) error
}
    App is the TUI component contract.

func New() App
    New returns the default TUI App implementation.

type Executor func(ctx context.Context, prompt string, attachments []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, onEvent func(core.Event)) (core.Result, error)
    Executor runs one prompt through the agent core using the requested mode,
    model and approver. It is provided by cmd/we so the TUI reuses the core.

type ExtensionCommand struct {
	Name        string
	Description string
	Run         func(args []string) (string, error)
}
    ExtensionCommand is a dynamic slash command contributed by an extension.

type Keybindings struct {
	Bindings map[string][]string
	Path     string
}
    Keybindings maps action ids to key combinations.

func LoadKeybindings(path string) *Keybindings
    LoadKeybindings loads keybindings.yaml (JSON keybindings.json accepted as
    the second format) merged over defaults.

func (kb *Keybindings) Action(key string) string
    Action returns the action bound to a normalized key name, or "".

func (kb *Keybindings) Save() error
    Save writes bindings to the configured path (YAML by default; JSON if path
    ends with .json), creating parent directories with 0700/0600 permissions.

func (kb *Keybindings) Set(action string, keys []string) error
    Set replaces the key list for an action and saves the file.

type Options struct {
	Streams     Streams
	WorkDir     string
	Config      config.Config
	Permissions *perm.Service
	Redaction   *redact.Engine
	ModelRef    string
	TuiMode     string
	Thinking    string
	Mode        core.PermissionMode
	Executor    Executor
	Queue       QueueController
	Previewer   Previewer
	Summarizer  Summarizer

	// ExtensionCommands are dynamic slash commands advertised by extensions.
	ExtensionCommands []ExtensionCommand

	// UIHost is the shared UI bridge used by extension UI API calls.
	UIHost       *UIHost
	SessionStore *sessionpkg.FileStore

	// InitialSession preloads an existing or forked session into the TUI.
	InitialSession *sessionpkg.Session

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
}
    Options configures one TUI session.

type Previewer func(prompt string, attachments []llm.ContentBlock, history []llm.Message, modelRef string) (string, error)
    Previewer builds a masked provider request preview without sending it.

type QueueController interface {
	Steer(prompt string, attachments []llm.ContentBlock) error
	FollowUp(prompt string, attachments []llm.ContentBlock) error
	QueuedPrompts() (steering, followUps []string)
	DequeueQueues() (steering, followUps []string)
}
    QueueController exposes the core Agent steering/follow-up queues to the TUI
    without keeping a duplicate queue in the UI layer.

type Streams struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}
    Streams groups the terminal streams used by the TUI.

type Summarizer func(ctx context.Context, modelRef, prompt string) (string, error)
    Summarizer asks the selected model for a compaction summary.

type Theme struct {
	Name    string `yaml:"name" json:"name"`
	Header  string `yaml:"header" json:"header"`
	Accent  string `yaml:"accent" json:"accent"`
	Muted   string `yaml:"muted" json:"muted"`
	Error   string `yaml:"error" json:"error"`
	Success string `yaml:"success" json:"success"`
	Warning string `yaml:"warning" json:"warning"`
	Prompt  string `yaml:"prompt" json:"prompt"`
	Text    string `yaml:"text" json:"text"`
	Rule    string `yaml:"rule,omitempty" json:"rule,omitempty"`
	Footer  string `yaml:"footer,omitempty" json:"footer,omitempty"`

	// Background is the optional base screen background SGR (for example
	// 48;5;255 for light themes); empty keeps the terminal default.
	Background string `yaml:"background,omitempty" json:"background,omitempty"`

	// Message group styles. Text is a foreground SGR code, Bg is a
	// background SGR code. Empty values fall back to Prompt/Text/Muted
	// (and no background) so existing user themes keep working.
	UserMessageText      string `yaml:"userMessageText,omitempty" json:"userMessageText,omitempty"`
	UserMessageBg        string `yaml:"userMessageBg,omitempty" json:"userMessageBg,omitempty"`
	AssistantMessageText string `yaml:"assistantMessageText,omitempty" json:"assistantMessageText,omitempty"`
	AssistantMessageBg   string `yaml:"assistantMessageBg,omitempty" json:"assistantMessageBg,omitempty"`
	IntermediateText     string `yaml:"intermediateText,omitempty" json:"intermediateText,omitempty"`
	IntermediateBg       string `yaml:"intermediateBg,omitempty" json:"intermediateBg,omitempty"`
}
    Theme is one TUI color scheme expressed as SGR parameter strings.

func LoadThemePaths(paths ...string) []Theme
    LoadThemePaths loads explicit theme files or directories (--theme).
    Directories contribute direct .yaml/.yml/.json files; the result is sorted
    by theme name with first definition winning.

func LookupTheme(name string) (Theme, bool)
    LookupTheme resolves a built-in or user theme by name. User themes are YAML
    files in ~/.we/themes (JSON is accepted as the second format).

type UIHost struct {
	// Has unexported fields.
}
    UIHost is the thread-safe bridge used by extensions to call the TUI UI API
    (notify/status/widgets/header/footer/working indicators and dialogs).

func NewUIHost() *UIHost
    NewUIHost returns an empty UI host.

func (h *UIHost) Confirm(ctx context.Context, title string) (bool, error)
    Confirm opens a blocking yes/no dialog.

func (h *UIHost) Input(ctx context.Context, title, defaultValue string) (string, error)
    Input opens a blocking text input dialog.

func (h *UIHost) Notify(text string)
    Notify queues a notification line for the transcript.

func (h *UIHost) Select(ctx context.Context, title string, options []string) (string, error)
    Select opens a blocking select dialog and returns the chosen option.

func (h *UIHost) SetFooter(text string)

func (h *UIHost) SetHeader(text string)

func (h *UIHost) SetHiddenThinkingLabel(text string)

func (h *UIHost) SetInteractive(v bool)
    SetInteractive enables blocking dialogs (raw TUI mode).

func (h *UIHost) SetStatus(text string)

func (h *UIHost) SetWidget(position, text string)

func (h *UIHost) SetWorkingIndicator(text string)

func (h *UIHost) SetWorkingMessage(text string)

