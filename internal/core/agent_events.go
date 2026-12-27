// File: "agent_events.go"

package core

// Additional stateful-agent event types used by interactive frontends to
// commit streamed assistant turns and queued user messages in order.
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

// EOF: "agent_events.go"
