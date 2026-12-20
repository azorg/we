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
)

// EOF: "agent_events.go"
