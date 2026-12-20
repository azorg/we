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
		j.emitFor("tool_call", rec, requestID)
	case core.EventToolEnd:
		j.emitFor("tool_result", map[string]any{
			"tool": ev.Tool, "output": ev.Output, "is_error": ev.IsError, "duration_ms": ev.DurationMs,
		}, requestID)
	case core.EventError:
		j.emitFor("error", map[string]any{
			"source": "tool", "tool": ev.Tool, "message": ev.Output, "duration_ms": ev.DurationMs,
		}, requestID)
	case core.EventTextDelta:
		j.emitFor("message_update", map[string]any{
			"role": "assistant", "kind": "text", "delta": ev.Delta,
		}, requestID)
	case core.EventThinkingDelta:
		j.emitFor("message_update", map[string]any{
			"role": "assistant", "kind": "thinking", "delta": ev.Delta,
		}, requestID)
	case core.EventRetry:
		j.emitFor("retry", map[string]any{
			"attempt": ev.RetryAttempt, "total": ev.RetryTotal, "delay_ms": ev.DelayMs,
		}, requestID)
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
