// File: "interface.go"

package core

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/policy"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/redact"
)

// PermissionMode controls which tools may run non-interactively.
type PermissionMode string

// EventType identifies an agent-loop event for UI frontends.
type EventType string

// Event is a UI-agnostic notification emitted by the agent loop.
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

// Pricing configures optional per-model API token prices (per 1M tokens) and
// local energy accounting: calibrated joules per token, or power in watts
// multiplied by call duration, converted with price per kWh.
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

// HasTokenPricing reports whether any per-token price is configured.
func (p Pricing) HasTokenPricing() bool {
	return p.InputCost != 0 || p.OutputCost != 0 || p.CacheReadCost != 0 || p.CacheWriteCost != 0
}

// HasEnergyInput reports whether energy can be estimated from tokens or power.
func (p Pricing) HasEnergyInput() bool {
	return p.EnergyJPerToken > 0 || p.PowerWatts > 0
}

// HasMonetaryTariff reports whether a configured tariff yields a currency cost.
func (p Pricing) HasMonetaryTariff() bool {
	return p.HasTokenPricing() || (p.EnergyPriceKWh > 0 && p.HasEnergyInput())
}

// Configured reports whether any cost or energy accounting input is present.
func (p Pricing) Configured() bool {
	return p.HasTokenPricing() || p.HasEnergyInput() || p.EnergyPriceKWh > 0
}

// CurrencyOrDefault returns the configured currency or USD.
func (p Pricing) CurrencyOrDefault() string {
	if v := strings.ToUpper(strings.TrimSpace(p.Currency)); v != "" {
		return v
	}
	return "USD"
}

// Usage holds accumulated token counts, latency and computed cost for a run.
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

// FinishReason classifies how an agent run ended (ADR-0033).
type FinishReason string

// FinishReason values reported in Result.Outcome and session JSONL.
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

// Outcome is the typed result metadata of one agent run (ADR-0033).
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

// UnmarshalJSON decodes an Outcome with both canonical kebab-case keys and
// legacy snake_case aliases stored in older sessions.
func (o *Outcome) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for from, to := range map[string]string{
		"tool_calls":          "tool-calls",
		"token_continuations": "token-continuations",
		"duration_ms":         "duration-ms",
	} {
		if v, ok := raw[from]; ok {
			if _, exists := raw[to]; !exists {
				raw[to] = v
			}
			delete(raw, from)
		}
	}
	normalized, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	type alias Outcome
	var out alias
	if err := json.Unmarshal(normalized, &out); err != nil {
		return err
	}
	*o = Outcome(out)
	return nil
}

// Result is the outcome of one agent-loop run.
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

// MessagesClient is the LLM provider component used by the loop.
type MessagesClient interface {
	// Messages performs one Messages API request.
	Messages(ctx context.Context, req llm.Request) (*llm.Response, error)
}

// ToolFilter is a restrictive check on masked call metadata, not arguments.
type ToolFilter struct {
	Name  string
	Check func(ctx context.Context, id, tool, resource string) string
}

// ApprovalDecision is the user's response to one approval request.
type ApprovalDecision string

// ApprovalRequest describes an action waiting for explicit user approval.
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

// Approver asks the user to approve an action. Frontends (TUI/CLI REPL)
// implement it; non-interactive runs pass nil (fail-closed).
type Approver interface {
	Approve(ctx context.Context, req ApprovalRequest) (ApprovalDecision, error)
}

// RedactionAction is the user's decision for redaction candidates.
type RedactionAction string

// Redaction actions.
const (
	RedactionActionMask   RedactionAction = "mask"
	RedactionActionSend   RedactionAction = "send"
	RedactionActionCancel RedactionAction = "cancel"
)

// RedactionScope selects how long a redaction decision applies.
type RedactionScope string

// Redaction decision scopes (mirroring permission scopes).
const (
	RedactionScopeOnce    RedactionScope = "once"
	RedactionScopeSession RedactionScope = "session"
	RedactionScopeProject RedactionScope = "project"
	RedactionScopeGlobal  RedactionScope = "global"
)

// RedactionReplacement pairs one candidate value with the exact substitution
// masking would use for it. It is shown only in the local interactive ask
// dialog so the user can see what would be replaced with what.
type RedactionReplacement struct {
	Value       string
	Replacement string
}

// RedactionCandidateSummary describes one kind of redaction candidate. Count
// is the number of candidate values and Replacements holds up to four distinct
// value -> substitution pairs for the local ask dialog.
type RedactionCandidateSummary struct {
	Kind         string
	Count        int
	Replacements []RedactionReplacement
}

// RedactionRequest asks the user to decide how to handle redaction candidates
// before an outbound provider request.
type RedactionRequest struct {
	Candidates []RedactionCandidateSummary
	Total      int
}

// RedactionDecision is the user's redaction menu answer.
type RedactionDecision struct {
	Action RedactionAction
	Scope  RedactionScope
}

// RedactionApprover asks the user how to handle redaction candidates.
type RedactionApprover interface {
	ApproveRedaction(ctx context.Context, req RedactionRequest) (RedactionDecision, error)
}

// RedactionApproverFunc adapts a function to RedactionApprover.
type RedactionApproverFunc func(ctx context.Context, req RedactionRequest) (RedactionDecision, error)

// ApproveRedaction implements RedactionApprover.
func (f RedactionApproverFunc) ApproveRedaction(ctx context.Context, req RedactionRequest) (RedactionDecision, error) {
	return f(ctx, req)
}

// SubagentInfo is a state snapshot of one subagent run, carried by
// subagent_start and subagent_end events (REQ-AGENT-005).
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

// SubagentRequest asks a frontend runner to execute a subagent task.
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

// SubagentRunner executes a subagent task (frontend wiring, model resolution).
type SubagentRunner func(ctx context.Context, req SubagentRequest) (string, error)

// SkillCatalogEntry describes one skill advertised to the model in the
// system prompt <available_skills> catalog.
type SkillCatalogEntry struct {
	// Name is the skill name.
	Name string

	// Description is the skill description.
	Description string

	// Location is the path to the skill file the model can read.
	Location string
}

// Options configures one agent loop run.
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

// Loop is the agent-loop component contract.
type Loop interface {
	// Run executes one user prompt and returns the final result.
	Run(ctx context.Context, opts Options, prompt string) (Result, error)
}

// Compile-time check for the loop implementation.
var _ Loop = runner{}

// EOF: "interface.go"
