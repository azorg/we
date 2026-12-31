// File: "const.go"

package core

import "time"

// Permission modes and zero-config defaults.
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

// Agent-loop event types.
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

// Approval decisions and scopes.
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

// TurnDecision values returned by FinishTurn hooks.
const (
	// TurnEnd stops the current Run after the completed turn.
	TurnEnd TurnDecision = "end"

	// TurnContinue asks the loop to make another model call even without a
	// tool call or queued message.
	TurnContinue TurnDecision = "continue"
)

// Agent-loop resource limits and finalization text.
const (
	// maxContextBytes bounds loadable context files.
	maxContextBytes = 32 * 1024

	// maxToolOutput bounds tool output kept in the transcript.
	maxToolOutput = 16 * 1024

	// stepCheckpointText is the normal status message emitted when a
	// productive window reaches MaxSteps and the run continues automatically.
	stepCheckpointText = "Step checkpoint (%d steps): continuing automatically (window %d)."

	// progressStallRepeatLimit is the number of consecutive identical tool
	// batches (same tool calls with canonical arguments and the same results)
	// treated as a non-progressing loop; the loop stops early instead of
	// spending the whole max-steps budget (BUG 0045).
	progressStallRepeatLimit = 3

	// progressStallText is a normal assistant status message used when the
	// loop stops early because identical tool calls repeat with unchanged
	// results; it is not an execution error (D-90 style status).
	progressStallText = "Stopped early: progress stall, the same tool call(s) repeated %d times in a row with identical results (%s). Partial work is preserved in the transcript; send another message (for example \"continue\") to continue."

	// progressStallFailureText is a normal assistant status message used when
	// the same deterministic failure class repeats across tool batches without
	// a successful result (including alternating commands/resources).
	progressStallFailureText = "Stopped early: progress stall, the same failure class (%s) repeated %d times in a row without a successful tool result (%s). Partial work is preserved in the transcript; change the approach or ask the user, then send another message (for example \"continue\") to continue."

	// finalizationReason* label why the step budget was finalized in
	// message_end/turn_end/finalization_fallback event payloads.
	finalizationReasonStepLimit     = "step_limit"
	finalizationReasonProgressStall = "progress_stall"

	// finalizationCause* explain why the step-limit finalization produced a
	// fallback status instead of a model answer.
	finalizationCauseEmptyResponse = "empty_response"
	finalizationCauseProviderError = "provider_error"

	// maxUsageLimitWaits bounds automatic waits for provider usage-limit resets
	// per request so a stale or repeated reset hint cannot loop forever.
	maxUsageLimitWaits = 3

	// maxUsageLimitWait is the longest single automatic usage-limit wait.
	maxUsageLimitWait = 24 * time.Hour

	// maxTruncatedContinuations bounds automatic continuation requests after
	// provider responses truncated by max-tokens (text or truncated tool_use).
	maxTruncatedContinuations = 8

	// truncatedToolRetryResult tells the model to re-issue a truncated tool
	// call with complete arguments instead of executing partial JSON.
	truncatedToolRetryResult = "Tool call %q was not executed: the response hit the output token limit, so its arguments may be truncated. Re-issue the tool call with complete arguments, splitting large input into smaller calls if needed."

	// truncatedTextContinuePrompt asks the model to continue a response cut off
	// by the output token limit without repeating already written text.
	truncatedTextContinuePrompt = "Your previous response was truncated by the provider output token limit. Continue from the exact point where it stopped; do not repeat already written text and do not call tools."

	// maxThinkingOnlyRetries bounds automatic retries when a provider returns
	// only thinking/reasoning content without visible text or tool calls
	// (BUG-0191).
	maxThinkingOnlyRetries = 2

	// thinkingOnlyRetryPrompt asks the model to put its final answer in the
	// visible response text instead of hidden reasoning.
	thinkingOnlyRetryPrompt = "Your previous response contained only hidden reasoning and no visible text or tool calls. Provide the final answer directly in the normal response text; do not put it in reasoning or thinking."
)

// Recovery proposal bounds and closed decision vocabulary (SPEC-D §5.6/5.9).
const (
	maxRecoveryProposalParticipants = 8
	maxRecoveryProposalEvaluations  = 16
	maxRecoveryProposalCallback     = 100 * time.Millisecond
	maxRecoveryProposalTraversal    = 500 * time.Millisecond
	minRecoveryProposalDelayMS      = 1
	maxRecoveryProposalDelayMS      = 300_000
	maxRecoveryProposalAttempt      = 1<<53 - 1 // Exactly representable in Lua numbers.

	recoveryProposalNetwork             recoveryProposalReason = "network"
	recoveryProposalHeaderTimeout       recoveryProposalReason = "header_timeout"
	recoveryProposalProviderUnavailable recoveryProposalReason = "provider_unavailable"
)

const (
	recoveryProposalAbstain recoveryProposalKind = iota
	recoveryProposalDeny
	recoveryProposalDelay
)

// EOF: "const.go"
