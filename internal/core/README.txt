package core // import "github.com/azorg/we/internal/core"

Package core implements the We Extend agent loop.

The loop sends messages to an LLM provider, executes tool calls through
internal/tools under a permission mode, feeds tool results back to the model,
and repeats until the model returns a final text answer or the step limit is
reached. Session persistence and TUI integration are added on top of this core
in later slices.

FUNCTIONS

func RawInputString(raw json.RawMessage) string
    RawInputString returns a short string form of raw tool input (for tests).

func Run(ctx context.Context, opts Options, prompt string) (string, error)
    Run executes one user prompt through the tool-using agent loop.


TYPES

type Loop interface {
	// Run executes one user prompt and returns the final assistant text.
	Run(ctx context.Context, opts Options, prompt string) (string, error)
}
    Loop is the agent-loop component contract.

type MessagesClient interface {
	// Messages performs one Messages API request.
	Messages(ctx context.Context, req llm.Request) (*llm.Response, error)
}
    MessagesClient is the LLM provider component used by the loop.

type Options struct {
	// WorkDir is the working directory for tools and context files.
	WorkDir string

	// Model is the provider model identifier.
	Model string

	// MaxTokens limits each model response.
	MaxTokens int

	// MaxSteps limits LLM/tool iterations.
	MaxSteps int

	// SystemPrompt overrides the built-in system prompt when non-empty.
	SystemPrompt string

	// Mode is the permission mode.
	Mode PermissionMode

	// Registry is the tool registry; NewBuiltins is used when nil.
	Registry *tools.Registry

	// Client is the LLM provider client (required).
	Client MessagesClient

	// Stdout receives final output; Stderr receives tool status lines.
	Stdout io.Writer
	Stderr io.Writer
}
    Options configures one agent loop run.

type PermissionMode string
    PermissionMode controls which tools may run non-interactively.

const (
	// PermissionAsk denies writes and shell commands in non-interactive mode.
	PermissionAsk PermissionMode = "ask"
	// PermissionAcceptEdits allows writes/edits but denies shell commands.
	PermissionAcceptEdits PermissionMode = "accept-edits"
	// PermissionFullAccess allows all built-in tools.
	PermissionFullAccess PermissionMode = "full-access"
)
