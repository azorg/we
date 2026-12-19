package tui // import "github.com/azorg/we/internal/tui"


FUNCTIONS

func IsTerminal(f *os.File) bool
    IsTerminal reports whether f is connected to a terminal.


TYPES

type App interface {
	// Run starts the interactive session and returns when the user exits.
	Run(ctx context.Context, opts Options) error
}
    App is the TUI component contract.

func New() App
    New returns the default TUI App implementation.

type Executor func(ctx context.Context, prompt string, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver) (core.Result, error)
    Executor runs one prompt through the agent core using the requested mode,
    model and approver. It is provided by cmd/we so the TUI reuses the core.

type Options struct {
	Streams     Streams
	WorkDir     string
	Config      config.Config
	Permissions *perm.Service
	Redaction   *redact.Engine
	ModelRef    string
	Mode        core.PermissionMode
	Executor    Executor
}
    Options configures one TUI session.

type Streams struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}
    Streams groups the terminal streams used by the TUI.

