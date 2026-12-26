// File: "run_json.go"

package cmd

import (
	"encoding/json"
	"io"
	"sync"
	"time"

	"github.com/azorg/we/internal/core"
)

// jsonEventWriter writes stable JSONL output events for --mode json/rpc.
type jsonEventWriter struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func newJSONEventWriter(w io.Writer) *jsonEventWriter {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return &jsonEventWriter{enc: enc}
}

func (j *jsonEventWriter) emit(eventType string, fields map[string]any) {
	rec := map[string]any{
		"type": eventType,
		"ts":   time.Now().UTC().Format(time.RFC3339Nano),
	}
	for k, v := range fields {
		rec[k] = v
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	_ = j.enc.Encode(rec)
}

// event converts a core loop event into a JSONL record.
func (j *jsonEventWriter) event(ev core.Event) {
	j.eventFor(ev, nil)
}

// addAgentFields attaches subagent identity fields when an event belongs to a
// subagent run (REQ-AGENT-005).
func addAgentFields(rec map[string]any, ev core.Event) map[string]any {
	if ev.AgentID != "" {
		rec["agent_id"] = ev.AgentID
	}
	if ev.AgentRole != "" {
		rec["agent_role"] = ev.AgentRole
	}
	return rec
}

func subagentJSON(info *core.SubagentInfo) map[string]any {
	if info == nil {
		return map[string]any{}
	}
	return map[string]any{
		"id":        info.ID,
		"parent_id": info.ParentID,
		"role":      info.Role,
		"prompt":    info.Prompt,
		"model":     info.Model,
		"depth":     info.Depth,
		"status":    info.Status,
		"step":      info.Step,
		"max_steps": info.MaxSteps,
		"usage":     usageJSON(info.Usage),
	}
}

// eventFor converts a core loop event into a JSONL record, adding an optional
// JSON-RPC request correlation id.
func (j *jsonEventWriter) eventFor(ev core.Event, requestID any) {
	switch ev.Type {
	case core.EventToolStart:
		rec := map[string]any{"tool": ev.Tool}
		if ev.Input != "" {
			raw := json.RawMessage(ev.Input)
			if json.Valid(raw) {
				rec["input"] = raw
			} else {
				rec["input"] = ev.Input
			}
		}
		j.emitFor("tool_call", addAgentFields(rec, ev), requestID)
	case core.EventToolEnd:
		j.emitFor("tool_result", addAgentFields(map[string]any{
			"tool": ev.Tool, "output": ev.Output, "is_error": ev.IsError, "duration_ms": ev.DurationMs,
		}, ev), requestID)
	case core.EventError:
		j.emitFor("error", addAgentFields(map[string]any{
			"source": "tool", "tool": ev.Tool, "message": ev.Output, "duration_ms": ev.DurationMs,
		}, ev), requestID)
	case core.EventTextDelta:
		j.emitFor("message_update", addAgentFields(map[string]any{
			"role": "assistant", "kind": "text", "delta": ev.Delta,
		}, ev), requestID)
	case core.EventThinkingDelta:
		j.emitFor("message_update", addAgentFields(map[string]any{
			"role": "assistant", "kind": "thinking", "delta": ev.Delta,
		}, ev), requestID)
	case core.EventRetry:
		record := map[string]any{"attempt": ev.RetryAttempt, "total": ev.RetryTotal, "delay_ms": ev.DelayMs}
		if ev.RetryPhase == core.ProviderResumePhase {
			record["phase"] = ev.RetryPhase
			addAgentFields(record, ev)
		}
		j.emitFor("retry", record, requestID)
	case core.EventStepCheckpoint:
		j.emitFor("step_checkpoint", addAgentFields(map[string]any{
			"text": ev.Delta, "step": ev.Step, "window": ev.Window, "max_steps": ev.MaxSteps,
		}, ev), requestID)
	case core.EventSubagentStart:
		j.emitFor("subagent_start", addAgentFields(map[string]any{
			"subagent": subagentJSON(ev.Subagent),
		}, ev), requestID)
	case core.EventSubagentEnd:
		j.emitFor("subagent_end", addAgentFields(map[string]any{
			"subagent": subagentJSON(ev.Subagent),
		}, ev), requestID)
	}
}

func (j *jsonEventWriter) emitFor(eventType string, fields map[string]any, requestID any) {
	if requestID == nil {
		j.emit(eventType, fields)
		return
	}
	rec := make(map[string]any, len(fields)+1)
	for k, v := range fields {
		rec[k] = v
	}
	rec["requestId"] = requestID
	j.emit(eventType, rec)
}

// EOF: "run_json.go"
