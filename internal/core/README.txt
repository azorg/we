package core // import "github.com/azorg/we/internal/core"

Package core implements the We Extend agent loop.

The loop sends messages to an LLM provider, executes tool calls through
internal/tools under a permission mode, feeds tool results back to the model,
and repeats until the model returns a final text answer or the step limit is
reached. Session persistence and TUI integration are added on top of this core
in later slices.

CONSTANTS

const (
	// DefaultMaxTokens limits one model response; aligned with the
	// new-model wizard default so long answers fit without truncation.
	DefaultMaxTokens = 32768

	// DefaultMaxSteps limits model/tool iterations.
	DefaultMaxSteps = 100
)
    Default agent-loop limits used when Options fields are zero.

const O_NOFOLLOW = syscall.O_NOFOLLOW
    O_NOFOLLOW is the open(2) flag that rejects a final symlink component when a
    file is created or opened for writing (SPEC-F C-01, D-001).

const ProjectInstructionsTemplate = `# Project instructions

Guidance for AI coding agents working in this repository.

## Overview

Describe what this project does and who uses it.

## Build, test and run

List the commands for building, testing and running the project.

## Conventions

Record project-specific rules and constraints here.
`
    ProjectInstructionsTemplate is the starting content of a new project
    instructions file created by `we init` and the TUI /init command.

const ProviderResumePhase = "provider_auto_resume"
    ProviderResumePhase identifies the long phase in retry events.


VARIABLES

var ErrRedactionCancelled = errors.New("core: redaction cancelled by user")
    ErrRedactionCancelled is returned when the user cancels an outbound request
    at the redaction prompt. The provider is not called.

var ErrRedactionNoApprover = errors.New("core: redaction requires an interactive approver")
    ErrRedactionNoApprover is returned when policy ask has candidates but no
    interactive approver is configured (headless/CI run). The provider is not
    called; the caller must choose mask/send explicitly (BUG 0060).


FUNCTIONS

func BaseContextTokens(opts Options) int
    BaseContextTokens estimates the static request prefix without running hooks
    or contacting a provider. The caller supplies the active tool registry.

func ContextFiles(workDir string) string
    ContextFiles returns the AGENTS.md/CLAUDE.md project instructions loaded
    from workDir and its parents, limited as in the system prompt.

func CreateProjectInstructions(dir string, names ...string) ([]string, error)
    CreateProjectInstructions creates the named project instruction files
    (AGENTS.md and/or CLAUDE.md) in dir without overwriting existing files.
    When names is empty, AGENTS.md is created. It returns the created paths.
    The caller performs this as an explicit host action; agent file tools keep
    their protected-path denial for these files.

func DirectoryCapability(tool string) string
    DirectoryCapability reports the directory-subtree capability for a tool:
    "read" for read/grep/find/ls/idx/handbook, "write" for write/edit, or ""
    otherwise.

func DirectoryGrantPlan(workDir, tool, resource string) (pattern string, allowTools []string, ok bool)
    DirectoryGrantPlan normalizes a tool call resource into a directory glob
    pattern ("dir/**", or "*" for the workspace root) and the list of tools
    sharing that capability. Read grants cover read/grep/find/ls/idx/handbook;
    write grants cover write/edit. Other tools cannot receive directory grants.

func FormatRedactionCandidate(c RedactionCandidateSummary) string
    FormatRedactionCandidate renders one candidate kind for the local ask
    dialog: kind, count when greater than one, and explicit value -> replacement
    pairs (never masked with asterisks).

func FormatRedactionKinds(req RedactionRequest) string
    FormatRedactionKinds renders candidate kinds and counts without values for
    transcript, session and audit-safe decision summaries.

func FormatRedactionSummaryLines(req RedactionRequest) []string
    FormatRedactionSummaryLines renders the candidate list header and one line
    per kind for TUI/CLI local dialogs. The returned text contains raw candidate
    values and their replacements; callers must keep it in the local dialog and
    out of transcripts, sessions, audit and logs.

func GuardPanic()
    GuardPanic restores registered process state (the TUI terminal modes) and
    aborts with the panic message, stack and exit status 2 when the current
    goroutine panics. A panic in a background goroutine skips the event loop's
    deferred teardown and would leave the terminal raw; defer GuardPanic in
    every background worker that can panic while the TUI owns the terminal.

func PreviewRequest(opts Options, prompt string) (llm.Request, error)
    PreviewRequest builds the first provider request for prompt with the same
    system prompt, history, tools and redaction as Run, without sending it.

func PreviewRequestContext(ctx context.Context, opts Options, prompt string) (llm.Request, error)
    PreviewRequestContext applies request additions with the caller deadline.

func SetPanicHook(f func())
    SetPanicHook registers f to run before a recovered panic in a background
    worker aborts the process (nil clears the hook). The TUI registers its
    terminal restore so a panic outside the event loop still returns the
    terminal to its original state.

func ThinkingLevelFrom(ctx context.Context) func() string
    ThinkingLevelFrom returns the dynamic thinking level source carried by ctx,
    or nil when only the static Options.Thinking value applies.

func WithHeadlessProviderResume(ctx context.Context) context.Context
    WithHeadlessProviderResume selects the finite admission window and passes
    that mode through to child turns without changing their parent deadline.

func WithThinkingLevel(ctx context.Context, fn func() string) context.Context
    WithThinkingLevel attaches a dynamic thinking level source to ctx.
    The agent loop calls it before every model request; the returned value takes
    precedence over Options.Thinking for that step.


TYPES

type Agent struct {
	// Has unexported fields.
}
    Agent is a stateful agent-loop instance. It keeps the conversation,
    cumulative usage, steering/follow-up queues and hooks across Run calls.
    One Agent must not run two prompts concurrently; Steer/FollowUp are safe to
    call from another goroutine while Run is active.

func NewAgent(opts Options) (*Agent, error)
    NewAgent validates options and creates a stateful agent with optional
    initial History. Call Run to execute a prompt.

func (a *Agent) DequeueQueues() (steering, followUps []string)
    DequeueQueues removes and returns all pending steering and follow-up
    prompts. TUI/frontends use it for Alt+Up/Esc queue return semantics while
    keeping queue ownership in the core Agent.

func (a *Agent) FollowUp(prompt string, attachments []llm.ContentBlock) error
    FollowUp queues a user message to run after the current turn would end.

func (a *Agent) Messages() []llm.Message
    Messages returns a copy of the current masked conversation history.

func (a *Agent) QueuedPrompts() (steering, followUps []string)
    QueuedPrompts returns the currently pending steering and follow-up prompts.

func (a *Agent) Run(ctx context.Context, prompt string, attachments []llm.ContentBlock) (Result, error)
    Run executes one prompt through the stateful loop. Attachments are extra
    content blocks (for example images) for this prompt. Queued steering
    and follow-up prompts are consumed inside the same Run according to pi
    semantics; Result.Usage covers this Run only.

func (a *Agent) Steer(prompt string, attachments []llm.ContentBlock) error
    Steer queues a user message to be delivered before the next model request
    while a Run is active (pi steering semantics).

func (a *Agent) Usage() Usage
    Usage returns the cumulative usage across all Run calls on this Agent.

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
    Approval decisions and scopes.

type ApprovalRequest struct {
	Tool     string
	Resource string
	WorkDir  string
	Mode     PermissionMode
	Input    string
	Reason   string

	// OnceOnly prevents offering or storing a persistent grant.
	OnceOnly bool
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

	// RetryPhase distinguishes long provider recovery from existing retries.
	RetryPhase string

	// DurationMs is the elapsed tool execution time for tool events.
	DurationMs int64

	// Usage is the cumulative usage for the current Run on EventUsage.
	Usage Usage

	// AgentID identifies the subagent that produced the event: "s1", "s2", ...
	// for top-level subagents and "s1.1" for nested runs. Empty for the main
	// agent.
	AgentID string

	// AgentRole is the role name of the subagent that produced the event.
	AgentRole string

	// Subagent carries the subagent state snapshot for subagent_start and
	// subagent_end events.
	Subagent *SubagentInfo

	// Step, Window and MaxSteps describe a step-budget checkpoint event.
	Step     int
	Window   int
	MaxSteps int

	// ContextTokens is the estimated conversation token count after
	// compaction (EventCompact).
	ContextTokens int

	// HasToolCalls reports whether a finalized turn requested tool calls
	// (EventTurnEnd); intermediate assistant text is associated with them.
	HasToolCalls bool

	// Final reports whether a finalized turn is the final user-facing answer
	// of the run (EventTurnEnd).
	Final bool
}
    Event is a UI-agnostic notification emitted by the agent loop.

type EventType string
    EventType identifies an agent-loop event for UI frontends.

const (
	// EventTurnEnd is emitted after an assistant message is finalized; Delta
	// carries the unmasked assistant text for this turn (may be empty).
	EventTurnEnd EventType = "turn_end"

	// EventUserMessage is emitted when a queued steering/follow-up prompt is
	// delivered into the conversation; Delta carries the prompt text.
	EventUserMessage EventType = "user_message"

	// EventUsage is emitted after each provider call with cumulative usage
	// for the current Run so interactive frontends can update live cost/counters.
	EventUsage EventType = "usage"

	// EventCompact is emitted after automatic context compaction replaced the
	// conversation history (auto threshold or provider overflow recovery).
	// Delta carries the compaction reason ("auto" or "overflow") and
	// ContextTokens the estimated conversation tokens after compaction.
	EventCompact EventType = "compact"
)
    Additional stateful-agent event types used by interactive frontends to
    commit streamed assistant turns and queued user messages in order.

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

	// EventStepCheckpoint is emitted when a productive step window reaches
	// MaxSteps and the run continues automatically (ADR-0033).
	EventStepCheckpoint EventType = "step_checkpoint"

	// EventSubagentStart is emitted when a subagent run starts; Subagent
	// carries the initial state snapshot.
	EventSubagentStart EventType = "subagent_start"

	// EventSubagentEnd is emitted when a subagent run finishes; Subagent
	// carries the final state snapshot.
	EventSubagentEnd EventType = "subagent_end"
)
    Agent-loop event types.

const EventRetryReady EventType = "retry_ready"
    EventRetryReady clears waiting status without counting another retry.

type FinishReason string
    FinishReason classifies how an agent run ended (ADR-0033).

const (
	// FinishCompleted means the model produced a final answer normally.
	FinishCompleted FinishReason = "completed"

	// FinishProgressStall means identical tool batches stopped making progress.
	FinishProgressStall FinishReason = "progress_stall"

	// FinishBudgetExhausted means a step checkpoint had no productive progress.
	FinishBudgetExhausted FinishReason = "budget_exhausted"

	// FinishSessionLimit means a session resource budget was exceeded.
	FinishSessionLimit FinishReason = "session_limit"

	// FinishProviderError means a provider/transport failure ended the run.
	FinishProviderError FinishReason = "provider_error"

	// FinishProtocolError means malformed protocol/tool-call content ended the run.
	FinishProtocolError FinishReason = "protocol_error"

	// FinishUserAborted means the user cancelled the run via context.
	FinishUserAborted FinishReason = "user_aborted"

	// FinishError means another execution error ended the run.
	FinishError FinishReason = "error"
)
    FinishReason values reported in Result.Outcome and session JSONL.

type Hooks struct {
	// PrepareRequest may adjust the outbound request (system, tools, model
	// parameters) before redaction and sending.
	PrepareRequest func(ctx context.Context, req *llm.Request) error

	// TransformContext may rewrite/prune the conversation before each model
	// request (for example custom compaction).
	TransformContext func(ctx context.Context, messages []llm.Message) ([]llm.Message, error)

	// FinishTurn runs after an assistant turn and its tool batch.
	FinishTurn func(ctx context.Context, turn Turn) (TurnDecision, error)

	// BeforeToolCall may reject a tool call before execution.
	BeforeToolCall func(ctx context.Context, call llm.ContentBlock) error

	// AfterToolCall observes a completed tool call/result pair.
	AfterToolCall func(ctx context.Context, call, result llm.ContentBlock)
}
    Hooks are optional stateful-agent extension points. They run inside the core
    loop and may be wired by CLI/TUI/extension layers.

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

	// Provider is the provider name shown in the system prompt Model section
	// (SPEC-D 5.11); empty omits it.
	Provider string

	// ModelName is the human-readable model name shown in the system prompt
	// Model section; empty falls back to Model.
	ModelName string

	// Now supplies the current time for the system prompt Environment date
	// section; nil uses time.Now.
	Now func() time.Time

	// Thinking is the normalized thinking level (off..max) sent to providers.
	Thinking string

	// MaxTokens limits each model response.
	MaxTokens int

	// MaxSteps is the checkpoint interval for model/tool iterations: when a
	// productive window reaches it, the run emits a checkpoint and continues
	// automatically (ADR-0033; hard limits are resource budgets and stalls).
	MaxSteps int

	// SystemPrompt overrides the built-in system prompt when non-empty.
	SystemPrompt string

	// AppendSystemPrompt is appended to the effective system prompt.
	AppendSystemPrompt string

	// InlineImageHint describes the active TUI display in the default prompt.
	InlineImageHint string

	// RenderHint describes the active TUI terminal rendering in the default prompt.
	RenderHint string

	// Skills lists skills advertised in the system prompt catalog when a
	// read tool is available.
	Skills []SkillCatalogEntry

	// NoContextFiles disables loading AGENTS.md/CLAUDE.md context files.
	NoContextFiles bool

	// CompactSelfHelp adds the short built-in we self-help reference to the
	// default system prompt; it is set only for the compact we/minillm prompt
	// profile (REQ-MINILLM-083) and is replaced by SystemPrompt like the
	// other built-in sections.
	CompactSelfHelp bool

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

	// RequestAppenders add text to user input, transient context and summaries.
	RequestAppenders RequestAppenders

	// ExtensionEvent receives extension lifecycle/agent/tool events per
	// SPEC-D 5.6 (before_agent_start, agent_start/end, turn_*, message_*,
	// context*, provider_*, tool_*, subagent_start/end); nil disables
	// extension dispatch.
	ExtensionEvent func(name string, payload map[string]any)

	// ToolFilters are inherited by nested agent loops in registration order.
	ToolFilters []ToolFilter

	// Permissions evaluates explicit allow/ask/deny rules for the workspace;
	// may be nil (no rules configured).
	Permissions *perm.Service

	// Approver handles interactive approval prompts; nil means fail-closed.
	Approver Approver

	// Redaction masks sensitive data before sending to the LLM and restores it
	// on receive; nil uses the default enabled engine.
	Redaction *redact.Engine

	// RedactionApprover handles ASK decisions before sending a provider request;
	// nil means fail-closed (request not sent).
	RedactionApprover RedactionApprover

	// RedactionPolicyUpdate persists project/global maskAll/sendAll decisions.
	// Nil means the decision only applies in memory for the current run.
	RedactionPolicyUpdate func(scope RedactionScope, policy redact.Policy) error

	// Subagents executes the optional "agent" tool for subagents; nil disables
	// the tool definition.
	Subagents SubagentRunner

	// SubagentUsage receives usage reported by executed subagent runs so the
	// loop folds it into the session usage and limits; may be nil. NewAgent
	// wires it to the agent accumulator.
	SubagentUsage func(Usage)

	// SubagentEvents receives the events subagents emit through
	// SubagentRequest.Emit (REQ-AGENT-005); nil disables subagent event
	// emission. Calls are serialized even when parallel subagents emit
	// concurrently.
	SubagentEvents func(Event)

	// SubagentIDPrefix is prepended to the per-call subagent counter the loop
	// assigns to subagent tool calls: the loop numbers calls 1, 2, ... and
	// names them <prefix><N>. Empty names top-level subagents "s1", "s2", ...;
	// a nested run sets "<parent id>." and gets "s1.1", "s1.2", ...
	SubagentIDPrefix string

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

	// DisableToolHomeExpansion treats a leading ~ in file tool paths as a
	// literal workspace path instead of expanding it to the home directory
	// (config tools.expandHome=false).
	DisableToolHomeExpansion bool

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

	// Hooks configures optional stateful-agent extension points.
	Hooks Hooks

	// CompactionEnabled enables built-in deterministic context compaction
	// between model requests when ContextWindow is set.
	CompactionEnabled bool

	// ContextWindow is the model context window in tokens used by built-in
	// compaction (0 disables compaction).
	ContextWindow int

	// CompactionReserveTokens is reserved from ContextWindow before compaction.
	CompactionReserveTokens int

	// CompactionKeepRecentTokens is the recent-tail token budget kept verbatim.
	CompactionKeepRecentTokens int

	// AutoContinueAtUsageLimit waits for a provider usage/rate limit reset and
	// retries the same request instead of failing the run.
	AutoContinueAtUsageLimit bool

	// ProviderResume configures recovery for the current prepared model request.
	ProviderResume ProviderResumePolicy

	// RecoveryProposals supplies bounded delay/deny proposals for an admitted
	// long retry; nil keeps the Go-only recovery path unchanged.
	RecoveryProposals RecoveryProposalSource
}
    Options configures one agent loop run.

type Outcome struct {
	// Reason classifies how the run ended.
	Reason FinishReason `json:"reason"`

	// Error is the masked error text when the run failed.
	Error string `json:"error,omitempty"`

	// Steps is the total number of model steps across checkpoint windows.
	Steps int `json:"steps"`

	// Windows is the number of executed step-budget windows (>=1).
	Windows int `json:"windows,omitempty"`

	// ToolCalls is the number of tool_use calls requested across the run.
	ToolCalls int `json:"tool-calls,omitempty"`

	// Retries is the number of provider retry attempts.
	Retries int `json:"retries,omitempty"`

	// Compactions is the number of automatic compactions performed.
	Compactions int `json:"compactions,omitempty"`

	// TokenContinuations is the number of max-tokens continuation recoveries.
	TokenContinuations int `json:"token-continuations,omitempty"`

	// DurationMs is the wall-clock duration of the run.
	DurationMs int64 `json:"duration-ms,omitempty"`
}
    Outcome is the typed result metadata of one agent run (ADR-0033).

func (o *Outcome) UnmarshalJSON(data []byte) error
    UnmarshalJSON decodes an Outcome with both canonical kebab-case keys and
    legacy snake_case aliases stored in older sessions.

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
    Permission modes and zero-config defaults.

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

type ProviderResumePolicy struct {
	// Delay is the initial interval before a long retry.
	Delay time.Duration

	// MaxDelay caps local backoff, not the provider not-before time.
	MaxDelay time.Duration
}
    ProviderResumePolicy configures long retries for prepared model requests.
    A zero policy leaves them off for callers that do not opt in.

type RecoveryProposalDecision struct {
	// Kind is "", "abstain", "deny" or "delay"; other values fail closed.
	Kind string

	// DelayMS is the required bounded positive delay for kind "delay".
	DelayMS int64
}
    RecoveryProposalDecision is one callback's strict decision. The zero value
    abstains; a denial or delay never grants permission to retry.

type RecoveryProposalInput struct {
	// Reason is the closed transient-error classification (network,
	// header_timeout or provider_unavailable).
	Reason string

	// Attempt is the one-based number of the next long retry attempt.
	Attempt int
}
    RecoveryProposalInput is the closed, minimal input passed to every recovery
    proposal callback.

type RecoveryProposalSnapshot struct {
	// Current rechecks the captured scope and exact participant identities.
	Current func(context.Context) bool

	// Calls are evaluated once in order; nil entries fail closed.
	Calls []func(context.Context, RecoveryProposalInput) (RecoveryProposalDecision, error)
}
    RecoveryProposalSnapshot is one ordered, immutable snapshot of active
    authorized participants. Current reports whether every captured scope,
    grant and runtime generation remains valid.

type RecoveryProposalSource func(context.Context) (RecoveryProposalSnapshot, error)
    RecoveryProposalSource supplies the snapshot for one admitted candidate.
    A nil source leaves the Go-only path unchanged; an error fails closed.

type RedactionAction string
    RedactionAction is the user's decision for redaction candidates.

const (
	RedactionActionMask   RedactionAction = "mask"
	RedactionActionSend   RedactionAction = "send"
	RedactionActionCancel RedactionAction = "cancel"
)
    Redaction actions.

type RedactionApprover interface {
	ApproveRedaction(ctx context.Context, req RedactionRequest) (RedactionDecision, error)
}
    RedactionApprover asks the user how to handle redaction candidates.

type RedactionApproverFunc func(ctx context.Context, req RedactionRequest) (RedactionDecision, error)
    RedactionApproverFunc adapts a function to RedactionApprover.

func (f RedactionApproverFunc) ApproveRedaction(ctx context.Context, req RedactionRequest) (RedactionDecision, error)
    ApproveRedaction implements RedactionApprover.

type RedactionCandidateSummary struct {
	Kind         string
	Count        int
	Replacements []RedactionReplacement
}
    RedactionCandidateSummary describes one kind of redaction candidate. Count
    is the number of candidate values and Replacements holds up to four distinct
    value -> substitution pairs for the local ask dialog.

type RedactionDecision struct {
	Action RedactionAction
	Scope  RedactionScope
}
    RedactionDecision is the user's redaction menu answer.

type RedactionReplacement struct {
	Value       string
	Replacement string
}
    RedactionReplacement pairs one candidate value with the exact substitution
    masking would use for it. It is shown only in the local interactive ask
    dialog so the user can see what would be replaced with what.

type RedactionRequest struct {
	Candidates []RedactionCandidateSummary
	Total      int
}
    RedactionRequest asks the user to decide how to handle redaction candidates
    before an outbound provider request.

type RedactionScope string
    RedactionScope selects how long a redaction decision applies.

const (
	RedactionScopeOnce    RedactionScope = "once"
	RedactionScopeSession RedactionScope = "session"
	RedactionScopeProject RedactionScope = "project"
	RedactionScopeGlobal  RedactionScope = "global"
)
    Redaction decision scopes (mirroring permission scopes).

type RequestAppender struct {
	Name   string
	Append func(context.Context, string, map[string]any) (string, error)
}
    RequestAppender contributes text only. The host owns roles and attribution.

type RequestAppenders []RequestAppender
    RequestAppenders runs in extension load order, independently of event
    observers.

func (hooks RequestAppenders) Compact(ctx context.Context, history []llm.Message, opts compaction.Options, reason string, window int) (compaction.Result, string, error)
    Compact applies extra instructions only when there is a summary to build.

type Result struct {
	// Text is the final assistant text.
	Text string

	// Messages is the complete conversation transcript, including history,
	// user prompt, assistant messages, and tool results.
	Messages []llm.Message

	// Usage is accumulated provider token usage (zero when unknown).
	Usage Usage

	// Outcome is the typed finish reason and run diagnostics (ADR-0033).
	Outcome Outcome
}
    Result is the outcome of one agent-loop run.

func Run(ctx context.Context, opts Options, prompt string) (Result, error)
    Run executes one user prompt through the tool-using agent loop.

type SkillCatalogEntry struct {
	// Name is the skill name.
	Name string

	// Description is the skill description.
	Description string

	// Location is the path to the skill file the model can read.
	Location string
}
    SkillCatalogEntry describes one skill advertised to the model in the system
    prompt <available_skills> catalog.

type SubagentInfo struct {
	// ID is the unique subagent identifier ("s1", "s1.1", ...).
	ID string

	// ParentID is the identifier of the parent subagent; empty at top level.
	ParentID string

	// Role is the subagent role name.
	Role string

	// Prompt is the task text given to the subagent (masked by the session
	// redaction engine before display in the observation tab).
	Prompt string

	// Model is the resolved provider/model reference of the subagent.
	Model string

	// Depth is the nesting depth (1 for top-level subagents).
	Depth int

	// Status is one of running, done, error, timeout or aborted.
	Status string

	// Step is the number of completed subagent turns.
	Step int

	// MaxSteps is the subagent step budget.
	MaxSteps int

	// Usage is the subagent usage snapshot (final for subagent_end).
	Usage Usage
}
    SubagentInfo is a state snapshot of one subagent run, carried by
    subagent_start and subagent_end events (REQ-AGENT-005).

type SubagentRequest struct {
	// ToolFilters are inherited by nested agent loops in registration order.
	ToolFilters []ToolFilter

	// Role is the optional role name (agents/*.md).
	Role string

	// Model is the optional explicit model override provider/model[:thinking].
	Model string

	// Prompt is the task given to the subagent.
	Prompt string

	// ParentModel is the current parent model reference.
	ParentModel string

	// ReportUsage, when non-nil, is called by the runner with the subagent's
	// own usage (including partial usage before an error) so the parent can
	// fold it into the session usage and limits.
	ReportUsage func(Usage)

	// ID is the subagent identifier assigned by the parent loop: "s1", "s2",
	// ... for top-level subagents and "s1.1", "s1.2", ... for nested runs.
	ID string

	// Emit forwards one subagent event to the parent event stream; the runner
	// tags events with ID and the role name. Nil means events are not emitted.
	Emit func(Event)
}
    SubagentRequest asks a frontend runner to execute a subagent task.

type SubagentRunner func(ctx context.Context, req SubagentRequest) (string, error)
    SubagentRunner executes a subagent task (frontend wiring, model resolution).

type ThinkingSwitch struct {
	// Has unexported fields.
}
    ThinkingSwitch is a thread-safe thinking level shared between the TUI
    command loop and a run in flight: the agent reads it before every model
    request, so /thinking during Working applies to the remaining steps of the
    current Run.

func NewThinkingSwitch(level string) *ThinkingSwitch
    NewThinkingSwitch returns a switch with the given initial level.

func (s *ThinkingSwitch) Level() string
    Level returns the current requested thinking level; safe for concurrent use.

func (s *ThinkingSwitch) Set(level string)
    Set updates the requested thinking level; safe for concurrent use.

type ToolFilter struct {
	Name  string
	Check func(ctx context.Context, id, tool, resource string) string
}
    ToolFilter is a restrictive check on masked call metadata, not arguments.

type Turn struct {
	// Assistant is the masked assistant message stored in history.
	Assistant llm.Message

	// ToolResults are the masked tool results produced by this turn.
	ToolResults []llm.ContentBlock

	// Messages is the current masked conversation history.
	Messages []llm.Message

	// Usage is the cumulative usage of the current Run so far.
	Usage Usage
}
    Turn describes one completed assistant turn for FinishTurn hooks.

type TurnDecision string
    TurnDecision controls whether the stateful agent loop ends or continues
    after a completed turn.

const (
	// TurnEnd stops the current Run after the completed turn.
	TurnEnd TurnDecision = "end"

	// TurnContinue asks the loop to make another model call even without a
	// tool call or queued message.
	TurnContinue TurnDecision = "continue"
)
    TurnDecision values returned by FinishTurn hooks.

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

