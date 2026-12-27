package tui // import "github.com/azorg/we/internal/tui"


CONSTANTS

const (
	// DefaultContextWindow is the context-window size used for the usage
	// indicator when the selected model does not specify one.
	DefaultContextWindow = 128000
)
    Default fallback values used by the TUI when a configuration field is empty
    or absent.

const O_NOFOLLOW = syscall.O_NOFOLLOW
    O_NOFOLLOW is the open(2) flag that rejects a final symlink component when a
    file is created or opened for writing (SPEC-F C-01, D-001).


VARIABLES

var BuiltinThemeNames = []string{
	"dark", "light", "gost", "green-unix", "youth", "cyberpunk", "dracula",
	"gruvbox", "nord", "catppuccin", "tokyo-night", "one-dark", "one-half",
	"pi",
}
    BuiltinThemeNames lists the built-in themes (cterm-inspired palette set).


FUNCTIONS

func ComputeOverlayRect(spec OverlaySpec, cols, rows int) (x, y, w, h int)
    ComputeOverlayRect computes the 1-based screen rectangle (x, y, w, h) for a
    spec on a cols x rows terminal. Coordinates are clamped to the screen.

func DefaultKeybindings() map[string][]string
    DefaultKeybindings returns a copy of the built-in default key bindings.

func HandbookCommandRefs() []handbook.TUICommand
    HandbookCommandRefs returns the built-in TUI slash command metadata for the
    embedded handbook reference generator.

func InlineImageHintFrom(ctx context.Context) string
    InlineImageHintFrom returns the inline image instructions for this TUI
    request.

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

func KeyProtocolDisable(kitty bool) string
    KeyProtocolDisable restores the previous keyboard protocol state.

func KeyProtocolEnable(kitty bool) string
    KeyProtocolEnable enables the Kitty keyboard protocol with flags 1+2+4
    (disambiguate/event types/alternate keys) or the modifyOtherKeys fallback.

func KeybindingsPath() string
    KeybindingsPath returns the effective keybindings file path.

func KittyGraphicsQuery() string
    KittyGraphicsQuery returns the Kitty graphics capability probe: a query
    (a=q) for a 1x1 RGB image. Terminals implementing Kitty graphics (Kitty,
    Ghostty, cterm, ...) answer ESC _G i=1;OK ESC\; other terminals ignore the
    sequence, so the reply has to be handled without waiting for it.

func Paint(text, code string, colors bool) string
    Paint wraps text in an SGR sequence; it returns plain text when code is
    empty or colors are disabled.

func PaletteQuery() string
    PaletteQuery returns the terminal palette query sequence: OSC 10 (fg), OSC
    11 (bg), OSC 4 for colors 0..15, OSC 2031 scheme query, and a DA1 sentinel
    so late/unsupported terminals terminate promptly.

func ParseKeybindingList(action, raw string) ([]string, error)
    ParseKeybindingList parses and normalizes a keybinding list for an action.

func ParseKittyGraphicsReply(data string) bool
    ParseKittyGraphicsReply reports whether data carries a positive answer to
    KittyGraphicsQuery (accepted with or without an image id).

func RenderHintFrom(ctx context.Context) string
    RenderHintFrom returns the terminal rendering instructions for this TUI
    request.

func RenderOverlayBox(spec OverlaySpec, cols, rows int, colors bool, borderColor string) ([]string, int, int)
    RenderOverlayBox draws a bordered overlay box sized w x h with content.

func ResolveAutomaticTheme(name string, pal TerminalPalette) string
    ResolveAutomaticTheme maps an automatic theme selector ("auto" or
    "automatic") to light/dark using the queried palette; explicit theme names
    are returned unchanged.

func TerminalCapabilitiesQuery() string
    TerminalCapabilitiesQuery asks for Kitty keyboard protocol status and the
    terminal palette (OSC 10/11/4 + OSC 2031), terminated by a DA1 sentinel.

func TerminalColorDepth() string
    TerminalColorDepth detects the supported color depth from the environment:
    "truecolor", "256", or "16".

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

type CachedComponent struct {
	// Has unexported fields.
}
    CachedComponent wraps a render callback with width-keyed output caching and
    explicit invalidation. Render always returns a copy so callers cannot mutate
    cached lines.

func NewCachedComponent(render func(width int) []string) *CachedComponent
    NewCachedComponent creates a component backed by render.

func (c *CachedComponent) Invalidate()
    Invalidate drops the cached render output.

func (c *CachedComponent) Render(width int) []string
    Render returns cached lines for width, fitting each line to width with
    ANSI-aware truncation when needed.

type Component interface {
	// Render returns display lines fitted to width (ANSI/grapheme-aware).
	Render(width int) []string

	// Invalidate discards cached output after state changes.
	Invalidate()
}
    Component is the TUI renderable contract (REQ-TUI-011): render one immutable
    slice of display lines for the given terminal width in columns.

type Executor func(ctx context.Context, prompt string, attachments []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, onEvent func(core.Event)) (core.Result, error)
    Executor runs one prompt through the agent core using the requested mode,
    model and approver. It is provided by cmd/we so the TUI reuses the core.

type ExtensionCommand struct {
	Name        string
	Description string
	Subcommands []ext.CommandSubcommand
	Run         func(args []string) (string, error)
}
    ExtensionCommand is a dynamic slash command contributed by an extension.

type ImageCellSize struct {
	// WidthPx is the cell width in pixels.
	WidthPx int

	// HeightPx is the cell height in pixels.
	HeightPx int
}
    ImageCellSize is the pixel size of one terminal cell, needed to scale an
    image into terminal cells.

type ImageEnv struct {
	// Getenv returns one environment variable (os.Getenv when nil).
	Getenv func(string) string

	// GOOS overrides the platform for Windows console detection (runtime.GOOS
	// when empty).
	GOOS string
}
    ImageEnv is the terminal environment used for inline image capability
    detection; tests inject a fake environment instead of the process one.

type ImageProtocol string
    ImageProtocol names an inline image protocol a terminal can display.

const (
	// ImageProtocolNone means inline images are not available.
	ImageProtocolNone ImageProtocol = ""

	// ImageProtocolKitty selects the Kitty graphics protocol (ESC _G).
	ImageProtocolKitty ImageProtocol = "kitty"

	// ImageProtocolITerm2 selects the iTerm2 inline image protocol
	// (ESC ]1337;File=).
	ImageProtocolITerm2 ImageProtocol = "iterm2"
)
type Keybindings = config.Keybindings
    Keybindings maps action ids to key combinations.

func LoadKeybindings(path string) *Keybindings
    LoadKeybindings loads keybindings.yaml (JSON keybindings.json accepted as
    the second format) merged over defaults.

type ModelState interface {
	ModelCurrent() string
	ModelSelect(ref string) error
}
    SessionState exposes branch-aware session state to extension host callbacks.
    ModelState exposes the active model to extension host callbacks.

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
	ExtensionShortcuts map[string]func(context.Context, ext.ShortcutEditor) error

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
}
    Options configures one TUI session.

type OverlayRegistry struct {
	// Has unexported fields.
}
    OverlayRegistry stores extension overlays in z-order (last wins).

func NewOverlayRegistry() *OverlayRegistry
    NewOverlayRegistry returns an empty overlay registry.

func (r *OverlayRegistry) Active() []OverlaySpec
    Active returns visible overlays in z-order.

func (r *OverlayRegistry) Blocking() bool
    Blocking reports whether any visible overlay blocks input.

func (r *OverlayRegistry) Clear()
    Clear removes all overlays.

func (r *OverlayRegistry) List() []OverlaySpec
    List returns overlays in z-order (oldest to newest).

func (r *OverlayRegistry) OverlayIDs() []string
    OverlayIDs returns sorted overlay IDs (for deterministic diagnostics).

func (r *OverlayRegistry) Remove(id string)
    Remove deletes one overlay by ID.

func (r *OverlayRegistry) Set(spec OverlaySpec)
    Set adds or replaces an overlay (moving it to the top of the z-order).

type OverlaySpec struct {
	// ID is the unique overlay identifier.
	ID string

	// Anchor is center, top-left, top-right, bottom-left, bottom-right,
	// top, bottom, left, right (default center).
	Anchor string

	// Width and Height are in terminal cells (0 = auto from content).
	Width  int
	Height int

	// Margin is the distance in cells from the anchored screen edge.
	Margin int

	// Visible controls whether the overlay is rendered.
	Visible bool

	// Blocked marks the overlay as blocking input/focus for layers below.
	Blocked bool

	// Content are the raw display lines (already sanitized by the host).
	Content []string
}
    OverlaySpec describes a custom component/overlay registered by an extension
    (REQ-TUI-018): anchor, width/height, margin, visibility and whether it
    blocks input behind it.

type Previewer func(ctx context.Context, prompt string, attachments []llm.ContentBlock, history []llm.Message, modelRef string) (string, error)
    Previewer builds a masked provider request preview without sending it.

type QueueController interface {
	Steer(prompt string, attachments []llm.ContentBlock) error
	FollowUp(prompt string, attachments []llm.ContentBlock) error
	QueuedPrompts() (steering, followUps []string)
	DequeueQueues() (steering, followUps []string)
}
    QueueController exposes the core Agent steering/follow-up queues to the TUI
    without keeping a duplicate queue in the UI layer.

type Renderer struct {
	Kind        string
	Name        string
	Description string
	Render      func(ctx context.Context, input any) (string, error)
}
    Renderer is one registered extension renderer callback (message, entry or
    tool). The TUI renderer consumes these registrations in the visual layer.

type SessionState interface {
	StateGet(extName, key string) (any, bool, error)
	StateSet(extName, key string, value any) error
	StateDelete(extName, key string) (bool, error)
	StateList(extName string) ([]string, error)
}

type Streams struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}
    Streams groups the terminal streams used by the TUI.

type Summarizer func(ctx context.Context, modelRef, prompt string) (string, error)
    Summarizer asks the selected model for a compaction summary.

type TerminalPalette struct {
	// Detected reports whether any palette response was parsed.
	Detected bool

	// Foreground and Background are the terminal default colors (SGR color
	// specs like "38;2;r;g;b" or "48;2;r;g;b").
	Foreground string
	Background string

	// ANSI holds the first 16 palette colors (foreground SGR specs).
	ANSI [16]string

	// Dark reports the terminal background is dark (luminance < 0.5).
	Dark bool

	// ReportedScheme is the optional OSC 2031 scheme ("light"/"dark"/...).
	ReportedScheme string
}
    TerminalPalette holds colors reported by the terminal in response to OSC
    10/11/4 queries (and optional OSC 2031 light/dark reports).

func ParsePaletteResponses(data string) TerminalPalette
    ParsePaletteResponses parses OSC 10/11/4/2031 and DA1 replies accumulated
    from a terminal. Unknown or malformed sequences are ignored safely.

func ParseTerminalCapabilities(data string) (TerminalPalette, bool)
    ParseTerminalCapabilities parses capability/palette replies and reports
    whether Kitty keyboard protocol is supported.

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

	// Dim is the subdued secondary foreground token.
	Dim string `yaml:"dim,omitempty" json:"dim,omitempty"`

	// Border, BorderAccent and BorderMuted are the frame/border tokens.
	Border       string `yaml:"border,omitempty" json:"border,omitempty"`
	BorderAccent string `yaml:"borderAccent,omitempty" json:"borderAccent,omitempty"`
	BorderMuted  string `yaml:"borderMuted,omitempty" json:"borderMuted,omitempty"`

	// ThinkingText colors reasoning/thinking runs.
	ThinkingText string `yaml:"thinkingText,omitempty" json:"thinkingText,omitempty"`

	// SelectedBg is the selected-list-item background.
	SelectedBg string `yaml:"selectedBg,omitempty" json:"selectedBg,omitempty"`

	// SearchMatch and SearchMatchCurrent highlight search matches.
	SearchMatch        string `yaml:"searchMatch,omitempty" json:"searchMatch,omitempty"`
	SearchMatchCurrent string `yaml:"searchMatchCurrent,omitempty" json:"searchMatchCurrent,omitempty"`

	// ScrollbarTrack and ScrollbarThumb style the transcript scrollbar.
	ScrollbarTrack string `yaml:"scrollbarTrack,omitempty" json:"scrollbarTrack,omitempty"`
	ScrollbarThumb string `yaml:"scrollbarThumb,omitempty" json:"scrollbarThumb,omitempty"`

	// CustomMessageText/Bg style custom extension messages.
	CustomMessageText string `yaml:"customMessageText,omitempty" json:"customMessageText,omitempty"`
	CustomMessageBg   string `yaml:"customMessageBg,omitempty" json:"customMessageBg,omitempty"`

	// Tool component tokens for pending/success/error states, title and output.
	ToolPendingBg string `yaml:"toolPendingBg,omitempty" json:"toolPendingBg,omitempty"`
	ToolSuccessBg string `yaml:"toolSuccessBg,omitempty" json:"toolSuccessBg,omitempty"`
	ToolErrorBg   string `yaml:"toolErrorBg,omitempty" json:"toolErrorBg,omitempty"`
	ToolTitle     string `yaml:"toolTitle,omitempty" json:"toolTitle,omitempty"`
	ToolOutput    string `yaml:"toolOutput,omitempty" json:"toolOutput,omitempty"`

	// Markdown tokens.
	MDHeading     string `yaml:"mdHeading,omitempty" json:"mdHeading,omitempty"`
	MDBold        string `yaml:"mdBold,omitempty" json:"mdBold,omitempty"`
	MDItalic      string `yaml:"mdItalic,omitempty" json:"mdItalic,omitempty"`
	MDStrike      string `yaml:"mdStrike,omitempty" json:"mdStrike,omitempty"`
	MDCode        string `yaml:"mdCode,omitempty" json:"mdCode,omitempty"`
	MDCodeBlock   string `yaml:"mdCodeBlock,omitempty" json:"mdCodeBlock,omitempty"`
	MDLink        string `yaml:"mdLink,omitempty" json:"mdLink,omitempty"`
	MDQuote       string `yaml:"mdQuote,omitempty" json:"mdQuote,omitempty"`
	MDList        string `yaml:"mdList,omitempty" json:"mdList,omitempty"`
	MDTableBorder string `yaml:"mdTableBorder,omitempty" json:"mdTableBorder,omitempty"`
	MDHr          string `yaml:"mdHr,omitempty" json:"mdHr,omitempty"`

	// Tool diff tokens.
	ToolDiffAdded   string `yaml:"toolDiffAdded,omitempty" json:"toolDiffAdded,omitempty"`
	ToolDiffRemoved string `yaml:"toolDiffRemoved,omitempty" json:"toolDiffRemoved,omitempty"`
	ToolDiffContext string `yaml:"toolDiffContext,omitempty" json:"toolDiffContext,omitempty"`

	// Code syntax highlighting tokens.
	SyntaxKeyword     string `yaml:"syntaxKeyword,omitempty" json:"syntaxKeyword,omitempty"`
	SyntaxString      string `yaml:"syntaxString,omitempty" json:"syntaxString,omitempty"`
	SyntaxComment     string `yaml:"syntaxComment,omitempty" json:"syntaxComment,omitempty"`
	SyntaxNumber      string `yaml:"syntaxNumber,omitempty" json:"syntaxNumber,omitempty"`
	SyntaxFunction    string `yaml:"syntaxFunction,omitempty" json:"syntaxFunction,omitempty"`
	SyntaxVariable    string `yaml:"syntaxVariable,omitempty" json:"syntaxVariable,omitempty"`
	SyntaxOperator    string `yaml:"syntaxOperator,omitempty" json:"syntaxOperator,omitempty"`
	SyntaxType        string `yaml:"syntaxType,omitempty" json:"syntaxType,omitempty"`
	SyntaxPunctuation string `yaml:"syntaxPunctuation,omitempty" json:"syntaxPunctuation,omitempty"`

	// Thinking level tokens (off..max).
	ThinkingOff     string `yaml:"thinkingOff,omitempty" json:"thinkingOff,omitempty"`
	ThinkingMinimal string `yaml:"thinkingMinimal,omitempty" json:"thinkingMinimal,omitempty"`
	ThinkingLow     string `yaml:"thinkingLow,omitempty" json:"thinkingLow,omitempty"`
	ThinkingMedium  string `yaml:"thinkingMedium,omitempty" json:"thinkingMedium,omitempty"`
	ThinkingHigh    string `yaml:"thinkingHigh,omitempty" json:"thinkingHigh,omitempty"`
	ThinkingXHigh   string `yaml:"thinkingXHigh,omitempty" json:"thinkingXHigh,omitempty"`
	ThinkingMax     string `yaml:"thinkingMax,omitempty" json:"thinkingMax,omitempty"`

	// BashMode colors the editor frame in !/!! bash input mode.
	BashMode string `yaml:"bashMode,omitempty" json:"bashMode,omitempty"`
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

func (h *UIHost) Editor(ctx context.Context, title, defaultValue string) (string, error)
    Editor opens a multiline text editor dialog (Enter submits, Shift+Enter or
    Ctrl+J inserts a newline, Esc cancels).

func (h *UIHost) Input(ctx context.Context, title, defaultValue string) (string, error)
    Input opens a blocking text input dialog.

func (h *UIHost) LookupRenderer(kind, name string) (Renderer, bool)
    LookupRenderer returns the renderer registered for kind and name.

func (h *UIHost) Notify(text string)
    Notify queues a notification line for the transcript.

func (h *UIHost) OverlayBlocking() bool
    OverlayBlocking reports whether a visible blocking overlay is active.

func (h *UIHost) Overlays() []OverlaySpec
    Overlays returns active overlays for compositing.

func (h *UIHost) RegisterEntryRenderer(name, description string, fn func(ctx context.Context, input any) (string, error)) error
    RegisterEntryRenderer stores an entry renderer callback.

func (h *UIHost) RegisterMessageRenderer(name, description string, fn func(ctx context.Context, input any) (string, error)) error
    RegisterMessageRenderer stores a message renderer callback.

func (h *UIHost) RegisterRenderer(kind, name, description string, fn func(ctx context.Context, input any) (string, error)) error
    RegisterRenderer stores an extension renderer callback. Unknown kinds,
    empty names and duplicate kind/name pairs fail closed with an error.

func (h *UIHost) RegisterToolRenderer(name, description string, fn func(ctx context.Context, input any) (string, error)) error
    RegisterToolRenderer stores a tool renderer callback.

func (h *UIHost) RemoveCustomOverlay(id string)
    RemoveCustomOverlay deletes one custom overlay by ID.

func (h *UIHost) Renderers() []Renderer
    Renderers returns a copy of the registered extension renderers.

func (h *UIHost) Select(ctx context.Context, title string, options []string) (string, error)
    Select opens a blocking select dialog and returns the chosen option.

func (h *UIHost) SetCustomOverlay(spec map[string]any) error
    SetCustomOverlay stores or replaces a custom extension overlay. The spec
    accepts anchor, width, height, margin, visible, blocked and content/lines.

func (h *UIHost) SetFooter(text string)

func (h *UIHost) SetHeader(text string)

func (h *UIHost) SetHiddenThinkingLabel(text string)

func (h *UIHost) SetInteractive(v bool)
    SetInteractive enables blocking dialogs (raw TUI mode).

func (h *UIHost) SetStatus(text string)

func (h *UIHost) SetWidget(position, text string)

func (h *UIHost) SetWorkingIndicator(text string)

func (h *UIHost) SetWorkingMessage(text string)

