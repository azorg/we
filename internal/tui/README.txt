package tui // import "github.com/azorg/we/internal/tui"


VARIABLES

var BuiltinThemeNames = []string{
	"dark", "light", "gost", "green-unix", "youth", "cyberpunk", "dracula",
	"gruvbox", "nord", "catppuccin", "tokyo-night", "one-dark", "one-half",
	"pi",
}
    BuiltinThemeNames lists the built-in themes (cterm-inspired palette set).


FUNCTIONS

func IsKnownTheme(name string) bool
    IsKnownTheme reports whether name resolves to a built-in or user theme.

func IsTerminal(f *os.File) bool
    IsTerminal reports whether f is connected to a terminal.

func Paint(text, code string, colors bool) string
    Paint wraps text in an SGR sequence; it returns plain text when code is
    empty or colors are disabled.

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

type Executor func(ctx context.Context, prompt string, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, onEvent func(core.Event)) (core.Result, error)
    Executor runs one prompt through the agent core using the requested mode,
    model and approver. It is provided by cmd/we so the TUI reuses the core.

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
	Streams      Streams
	WorkDir      string
	Config       config.Config
	Permissions  *perm.Service
	Redaction    *redact.Engine
	ModelRef     string
	TuiMode      string
	Thinking     string
	Mode         core.PermissionMode
	Executor     Executor
	SessionStore *sessionpkg.FileStore
}
    Options configures one TUI session.

type Streams struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}
    Streams groups the terminal streams used by the TUI.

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
}
    Theme is one TUI color scheme expressed as SGR parameter strings.

func LookupTheme(name string) (Theme, bool)
    LookupTheme resolves a built-in or user theme by name. User themes are YAML
    files in ~/.we/themes (JSON is accepted as the second format).

