package core // import "github.com/azorg/we/internal/core"

Package core implements the We Extend agent loop.

The loop sends messages to an LLM provider, executes tool calls through
internal/tools under a permission mode, feeds tool results back to the model,
and repeats until the model returns a final text answer or the step limit is
reached. Session persistence and TUI integration are added on top of this core
in later slices.

TYPES

type Event struct {
	// Type is the event kind.
	Type EventType

	// Tool is the tool name for tool events.
	Tool string

	// Output is the tool result text (tool_end).
	Output string

	// IsError marks a failed/denied tool result.
	IsError bool
}
    Event is a UI-agnostic notification emitted by the agent loop.

type EventType string
    EventType identifies an agent-loop event for UI frontends.

const (
	// EventToolStart is emitted before a tool executes.
	EventToolStart EventType = "tool_start"
	// EventToolEnd is emitted after a tool finishes.
	EventToolEnd EventType = "tool_end"
	// EventError is emitted when a tool fails or is denied.
	EventError EventType = "error"
)
type Loop interface {
	// Run executes one user prompt and returns the final result.
	Run(ctx context.Context, opts Options, prompt string) (Result, error)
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

	// History is an optional conversation history loaded by a UI/session layer.
	History []llm.Message

	// OnEvent receives UI-agnostic loop events; may be nil.
	OnEvent func(Event)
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
type Result struct {
	// Text is the final assistant text.
	Text string

	// Messages is the complete conversation transcript, including history,
	// user prompt, assistant messages, and tool results.
	Messages []llm.Message
}
    Result is the outcome of one agent-loop run.

func Run(ctx context.Context, opts Options, prompt string) (Result, error)
    Run executes one user prompt through the tool-using agent loop.

