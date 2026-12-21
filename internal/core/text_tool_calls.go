// File: "text_tool_calls.go"

package core

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/azorg/we/internal/llm"
)

func (a *Agent) textualToolParameterType(toolName, param string) string {
	var schema map[string]any
	if toolName == "agent" && a.opts.Subagents != nil {
		schema = map[string]any{
			"properties": map[string]any{
				"prompt": map[string]any{"type": "string"},
				"role":   map[string]any{"type": "string"},
				"model":  map[string]any{"type": "string"},
			},
		}
	} else if tool, ok := a.reg.Get(toolName); ok {
		schema = tool.Schema
	}
	props, _ := schema["properties"].(map[string]any)
	prop, _ := props[param].(map[string]any)
	typ, _ := prop["type"].(string)
	return typ
}

func coerceTextualParameter(raw, typ string) (any, error) {
	trimmed := strings.TrimSpace(raw)
	switch typ {
	case "integer":
		var n int64
		if err := json.Unmarshal([]byte(trimmed), &n); err != nil {
			return nil, fmt.Errorf("expected integer, got %q", trimmed)
		}
		return n, nil
	case "number":
		var n float64
		if err := json.Unmarshal([]byte(trimmed), &n); err != nil {
			return nil, fmt.Errorf("expected number, got %q", trimmed)
		}
		return n, nil
	case "boolean":
		var b bool
		if err := json.Unmarshal([]byte(trimmed), &b); err != nil {
			return nil, fmt.Errorf("expected boolean, got %q", trimmed)
		}
		return b, nil
	case "object", "array":
		var v any
		if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
			return nil, fmt.Errorf("expected %s JSON, got %q", typ, trimmed)
		}
		return v, nil
	default:
		return raw, nil
	}
}

// coerceTextualToolCalls converts string-valued arguments of tool_use blocks
// normalized from textual envelopes into schema types and assigns unique IDs
// when a block lacks one. Structural blocks are returned unchanged.
func (a *Agent) coerceTextualToolCalls(content []llm.ContentBlock) ([]llm.ContentBlock, error) {
	needs := false
	for _, block := range content {
		if block.Type == "tool_use" && block.Textual {
			needs = true
			break
		}
	}
	if !needs {
		return content, nil
	}
	out := make([]llm.ContentBlock, len(content))
	copy(out, content)
	seen := map[string]bool{}
	for _, block := range out {
		if block.ID != "" {
			seen[block.ID] = true
		}
	}
	assigned := map[string]bool{}
	nextID := 1
	for i := range out {
		call := &out[i]
		if call.Type != "tool_use" || !call.Textual {
			continue
		}
		if strings.TrimSpace(call.Name) == "" {
			return nil, fmt.Errorf("textual tool call is missing a name")
		}
		if strings.TrimSpace(call.ID) == "" || assigned[call.ID] {
			for {
				candidate := fmt.Sprintf("call_text_0_%d", nextID)
				nextID++
				if !seen[candidate] && !assigned[candidate] {
					assigned[candidate] = true
					call.ID = candidate
					break
				}
			}
		}
		assigned[call.ID] = true
		input := strings.TrimSpace(string(call.Input))
		if input == "" {
			input = "{}"
		}
		if !json.Valid([]byte(input)) {
			return nil, fmt.Errorf("%s: invalid textual arguments JSON", call.Name)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(input), &raw); err != nil {
			return nil, fmt.Errorf("%s: invalid textual arguments: %w", call.Name, err)
		}
		args := make(map[string]any, len(raw))
		for name, rv := range raw {
			var rawString string
			if err := json.Unmarshal(rv, &rawString); err != nil {
				var value any
				if uerr := json.Unmarshal(rv, &value); uerr != nil {
					return nil, fmt.Errorf("%s parameter %q: %w", call.Name, name, uerr)
				}
				args[name] = value
				continue
			}
			value, cerr := coerceTextualParameter(rawString, a.textualToolParameterType(call.Name, name))
			if cerr != nil {
				return nil, fmt.Errorf("%s parameter %q: %w", call.Name, name, cerr)
			}
			args[name] = value
		}
		encoded, merr := json.Marshal(args)
		if merr != nil {
			return nil, fmt.Errorf("%s: encode arguments: %w", call.Name, merr)
		}
		call.Input = encoded
	}
	return out, nil
}

func textualToolCallError(err error) error {
	return fmt.Errorf("core: model returned textual tool-call markup instead of structured tool_use; not executed: %w", err)
}

// EOF: "text_tool_calls.go"
