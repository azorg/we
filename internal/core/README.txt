package core // import "github.com/azorg/we/internal/core"

Package core implements the We Extend agent loop.

The loop sends messages to an LLM provider, executes tool calls through
internal/tools under a permission mode, feeds tool results back to the model,
and repeats until the model returns a final text answer or the step limit is
reached. Session persistence and TUI integration are added on top of this core
in later slices.

FUNCTIONS

func DirectoryCapability(tool string) string
    DirectoryCapability reports the directory-subtree capability for a tool:
    "read" for read/grep/find/ls, "write" for write/edit, or "" otherwise.

func DirectoryGrantPlan(workDir, tool, resource string) (pattern string, allowTools []string, ok bool)
    DirectoryGrantPlan normalizes a tool call resource into a directory glob
    pattern ("dir/**", or "*" for the workspace root) and the list of tools
    sharing that capability. Read grants cover read/grep/find/ls; write grants
    cover write/edit. Other tools cannot receive directory grants.

func PreviewRequest(opts Options, prompt string) (llm.Request, error)
    PreviewRequest builds the first provider request for prompt with the same
    system prompt, history, tools and redaction as Run, without sending it.


TYPES

type ApprovalDecision string
    ApprovalDecision is the user's response to one approval request.

const (
	// ApprovalOnce allows exactly this call once.
	ApprovalOnce ApprovalDecision = "once"
	// ApprovalSession allows matching calls until the session ends.
	ApprovalSession ApprovalDecision = "session"
	// ApprovalProject allows matching calls for this project (persisted).
	ApprovalProject ApprovalDecision = "project"
	// ApprovalGlobal allows matching calls globally for this user (persisted).
	ApprovalGlobal ApprovalDecision = "global"
	// ApprovalShellSession allows all shell (bash) commands for this session.
	ApprovalShellSession ApprovalDecision = "shell-session"
	// ApprovalShellProject allows all shell (bash) commands for this project.
	ApprovalShellProject ApprovalDecision = "shell-project"
	// ApprovalDeny rejects the call.
	ApprovalDeny ApprovalDecision = "deny"

	// ApprovalDir* decisions grant directory-subtree capabilities (read tools
	// or write/edit tools) on the resource's directory and all subdirectories.
	ApprovalDirOnce    ApprovalDecision = "dir-once"
	ApprovalDirSession ApprovalDecision = "dir-session"
	ApprovalDirProject ApprovalDecision = "dir-project"
	ApprovalDirGlobal  ApprovalDecision = "dir-global"
)
type ApprovalRequest struct {
	Tool     string
	Resource string
	WorkDir  string
	Mode     PermissionMode
	Input    string
	Reason   string
}
    ApprovalRequest describes an action waiting for explicit user approval.

type Approver interface {
	Approve(ctx context.Context, req ApprovalRequest) (ApprovalDecision, error)
}
    Approver asks the user to approve an action. Frontends (TUI/CLI REPL)
    implement it; non-interactive runs pass nil (fail-closed).

type Event struct {
	// Type is the event kind.
	Type EventType

	// Tool is the tool name for tool events.
	Tool string

	// Input is the raw JSON tool-call input for tool_start events.
	Input string

	// Output is the tool result text (tool_end).
	Output string

	// Delta is incremental text for streaming deltas.
	Delta string

	// IsError marks a failed/denied tool result.
	IsError bool

	// RetryAttempt/RetryTotal/DelayMs describe a scheduled retry.
	RetryAttempt int
	RetryTotal   int
	DelayMs      int64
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
	// EventTextDelta is emitted for incremental assistant text during streaming.
	EventTextDelta EventType = "text_delta"
	// EventThinkingDelta is emitted for incremental thinking content.
	EventThinkingDelta EventType = "thinking_delta"
	// EventRetry is emitted when a provider request is scheduled for retry.
	EventRetry EventType = "retry"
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

	// Thinking is the normalized thinking level (off..max) sent to providers.
	Thinking string

	// MaxTokens limits each model response.
	MaxTokens int

	// MaxSteps limits LLM/tool iterations.
	MaxSteps int

	// SystemPrompt overrides the built-in system prompt when non-empty.
	SystemPrompt string

	// AppendSystemPrompt is appended to the effective system prompt.
	AppendSystemPrompt string

	// NoContextFiles disables loading AGENTS.md/CLAUDE.md context files.
	NoContextFiles bool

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

	// Permissions evaluates explicit allow/ask/deny rules for the workspace;
	// may be nil (no rules configured).
	Permissions *perm.Service

	// Approver handles interactive approval prompts; nil means fail-closed.
	Approver Approver

	// Redaction masks sensitive data before sending to the LLM and restores it
	// on receive; nil uses the default enabled engine.
	Redaction *redact.Engine

	// Subagents executes the optional "agent" tool for subagents; nil disables
	// the tool definition.
	Subagents SubagentRunner

	// Pricing configures optional token/energy cost accounting for this run.
	Pricing Pricing

	// Attachments are extra content blocks (for example images) appended to
	// the user prompt message.
	Attachments []llm.ContentBlock

	// ModelInput lists the selected model's supported input modalities
	// (text, image, ...). Empty means unknown capabilities.
	ModelInput []string

	// Audit receives normalized tool decision/action records; nil disables auditing.
	Audit *audit.Recorder

	// AuditActor labels audit entries for this run (for example "main" or a subagent role).
	AuditActor string

	// SessionID links audit entries to a session when available.
	SessionID string

	// ToolLimits configures built-in tool time/output/read limits.
	ToolLimits tools.Limits

	// SessionMaxTokens caps total provider tokens for this run (0: unlimited).
	SessionMaxTokens int

	// SessionMaxCost caps accumulated provider/energy cost (0: unlimited).
	SessionMaxCost float64

	// SessionMaxDuration caps wall-clock run duration (0: unlimited).
	SessionMaxDuration time.Duration

	// ManagedPolicy is the highest-priority system policy (nil when none).
	ManagedPolicy *policy.Policy

	// MaxParallelSubagents limits concurrent agent tool calls (<=1 sequential).
	MaxParallelSubagents int
}
    Options configures one agent loop run.

type PermissionMode string
    PermissionMode controls which tools may run non-interactively.

const (
	// PermissionChat is the zero-config default: no tool call runs without
	// explicit approval; non-interactive runs fail closed.
	PermissionChat PermissionMode = "chat"
	// PermissionAsk allows read-only workspace tools and denies writes/shell
	// commands in non-interactive mode.
	PermissionAsk PermissionMode = "ask"
	// PermissionAcceptEdits allows writes/edits but denies shell commands.
	PermissionAcceptEdits PermissionMode = "accept-edits"
	// PermissionFullAccess allows all built-in tools.
	PermissionFullAccess PermissionMode = "full-access"
)
type Pricing struct {
	InputCost       float64
	OutputCost      float64
	CacheReadCost   float64
	CacheWriteCost  float64
	Currency        string
	PowerWatts      float64
	EnergyPriceKWh  float64
	EnergyJPerToken float64
}
    Pricing configures optional per-model API token prices (per 1M tokens) and
    local energy accounting: calibrated joules per token, or power in watts
    multiplied by call duration, converted with price per kWh.

func (p Pricing) Configured() bool
    Configured reports whether any cost or energy accounting input is present.

func (p Pricing) CurrencyOrDefault() string
    CurrencyOrDefault returns the configured currency or USD.

func (p Pricing) HasEnergyInput() bool
    HasEnergyInput reports whether energy can be estimated from tokens or power.

func (p Pricing) HasMonetaryTariff() bool
    HasMonetaryTariff reports whether a configured tariff yields a currency
    cost.

func (p Pricing) HasTokenPricing() bool
    HasTokenPricing reports whether any per-token price is configured.

type Result struct {
	// Text is the final assistant text.
	Text string

	// Messages is the complete conversation transcript, including history,
	// user prompt, assistant messages, and tool results.
	Messages []llm.Message

	// Usage is accumulated provider token usage (zero when unknown).
	Usage Usage
}
    Result is the outcome of one agent-loop run.

func Run(ctx context.Context, opts Options, prompt string) (Result, error)
    Run executes one user prompt through the tool-using agent loop.

type SubagentRequest struct {
	// Role is the optional role name (agents/*.md).
	Role string
	// Model is the optional explicit model override provider/model[:thinking].
	Model string
	// Prompt is the task given to the subagent.
	Prompt string
	// ParentModel is the current parent model reference.
	ParentModel string
}
    SubagentRequest asks a frontend runner to execute a subagent task.

type SubagentRunner func(ctx context.Context, req SubagentRequest) (string, error)
    SubagentRunner executes a subagent task (frontend wiring, model resolution).

type Usage struct {
	InputTokens   int
	OutputTokens  int
	TotalTokens   int
	RequestBytes  int
	ResponseBytes int
	DurationMs    int64
	EnergyKWh     float64
	Cost          float64
	CostKnown     bool
	Currency      string
}
    Usage holds accumulated token counts, latency and computed cost for a run.

