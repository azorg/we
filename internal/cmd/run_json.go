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
		j.emit("tool_call", rec)
	case core.EventToolEnd:
		j.emit("tool_result", map[string]any{
			"tool": ev.Tool, "output": ev.Output, "is_error": ev.IsError,
		})
	case core.EventError:
		j.emit("error", map[string]any{
			"source": "tool", "tool": ev.Tool, "message": ev.Output,
		})
	}
}

// EOF: "run_json.go"
