// File: "text_tool_calls.go"

package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/azorg/we/internal/llm"
)

// Bounds for textual tool-call envelopes to keep parsing linear and safe
// against pathological model output.
const (
	maxTextualToolCallBytes      = 1 << 20
	maxTextualToolCalls          = 64
	maxTextualToolCallParameters = 128
)

var (
	xmlNameAttrRE = regexp.MustCompile(`(?:^|\s)name\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

type rawTextualToolCall struct {
	Name   string
	Params map[string]string
}

// looksLikeTextualToolCall reports whether trimmed assistant text begins with
// a recognizable textual tool-call envelope. The check is intentionally
// narrow: prose mentioning these tags keeps working as normal final text.
func looksLikeTextualToolCall(text string) bool {
	trimmed := strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	for _, prefix := range []string{"<tool_calls", "<tool_call", "<function_call"} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	// DeepSeek-style DSML envelopes use fullwidth bars (U+FF5C); accept the
	// ASCII variant as well because some model templates normalize it.
	for _, prefix := range []string{"<｜DSML｜", "<|DSML|"} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

func decodeXMLText(s string) string {
	// Decode the five XML predefined entities in one pass so "&amp;lt;" does
	// not double-decode to "<".
	r := strings.NewReplacer(
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", "\"",
		"&apos;", "'",
		"&amp;", "&",
	)
	return r.Replace(s)
}

func findTagEnd(s string) int {
	var quote byte
	for i := 1; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '>' {
			return i
		}
		if c == '<' {
			return -1
		}
	}
	return -1
}

func tagNameAttr(tag string) (string, bool) {
	matches := xmlNameAttrRE.FindStringSubmatch(tag)
	if len(matches) < 3 {
		return "", false
	}
	if matches[1] != "" {
		return decodeXMLText(matches[1]), true
	}
	return decodeXMLText(matches[2]), true
}

func validTagPrefix(tag, name string) bool {
	if !strings.HasPrefix(tag, "<"+name) {
		return false
	}
	rest := tag[len(name)+1:]
	return rest == ">" || strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "\t") ||
		strings.HasPrefix(rest, "\r") || strings.HasPrefix(rest, "\n")
}

func parseTextualParameters(inner string) (map[string]string, error) {
	params := make(map[string]string)
	for {
		inner = strings.TrimLeft(inner, " \t\r\n")
		if inner == "" {
			return params, nil
		}
		if len(params) >= maxTextualToolCallParameters {
			return nil, fmt.Errorf("too many parameters (limit %d)", maxTextualToolCallParameters)
		}
		if !strings.HasPrefix(inner, "<parameter") {
			return nil, fmt.Errorf("unexpected content inside <tool_invoke>: %.40q", inner)
		}
		end := findTagEnd(inner)
		if end < 0 {
			return nil, fmt.Errorf("unterminated <parameter> tag")
		}
		tag := inner[:end+1]
		rest := inner[end+1:]
		if !validTagPrefix(tag, "parameter") {
			return nil, fmt.Errorf("malformed <parameter> tag: %.60q", tag)
		}
		name, ok := tagNameAttr(tag)
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("<parameter> is missing a name attribute")
		}
		if _, exists := params[name]; exists {
			return nil, fmt.Errorf("duplicate parameter %q", name)
		}
		closing := "</parameter>"
		closeIdx := strings.Index(rest, closing)
		if closeIdx < 0 {
			return nil, fmt.Errorf("unterminated parameter %q", name)
		}
		params[name] = decodeXMLText(rest[:closeIdx])
		inner = rest[closeIdx+len(closing):]
	}
}

const (
	dsmlOpenPrefix  = "<｜DSML｜"
	dsmlClosePrefix = "</｜DSML｜"
	dsmlCallsOpen   = dsmlOpenPrefix + " calls>"
	dsmlCallsClose  = dsmlClosePrefix + " calls>"
	dsmlInvokeOpen  = "<｜DSML｜ invoke"
	dsmlInvokeClose = "</｜DSML｜ invoke>"
	dsmlParamOpen   = "<｜DSML｜ parameter"
	dsmlParamClose  = "</｜DSML｜ parameter>"
)

func normalizeDSML(text string) string {
	// Replace both <|DSML| and </|DSML| prefixes with the fullwidth form.
	return strings.ReplaceAll(text, "|DSML|", "｜DSML｜")
}

func isDSMLTag(tag, name string) bool {
	prefix := dsmlOpenPrefix + " " + name
	if !strings.HasPrefix(tag, prefix) {
		return false
	}
	rest := tag[len(prefix):]
	if rest == ">" || rest == "/>" {
		return true
	}
	return strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "\t") ||
		strings.HasPrefix(rest, "\r") || strings.HasPrefix(rest, "\n")
}

func parseDSMLParameters(inner string) (map[string]string, error) {
	params := make(map[string]string)
	for {
		inner = strings.TrimLeft(inner, " \t\r\n")
		if inner == "" {
			return params, nil
		}
		if len(params) >= maxTextualToolCallParameters {
			return nil, fmt.Errorf("too many parameters (limit %d)", maxTextualToolCallParameters)
		}
		if !strings.HasPrefix(inner, dsmlParamOpen) {
			return nil, fmt.Errorf("unexpected content inside <｜DSML｜ invoke>: %.40q", inner)
		}
		end := findTagEnd(inner)
		if end < 0 {
			return nil, fmt.Errorf("unterminated <｜DSML｜ parameter> tag")
		}
		tag := inner[:end+1]
		rest := inner[end+1:]
		if !isDSMLTag(tag, "parameter") {
			return nil, fmt.Errorf("malformed <｜DSML｜ parameter> tag: %.60q", tag)
		}
		name, ok := tagNameAttr(tag)
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("<｜DSML｜ parameter> is missing a name attribute")
		}
		if _, exists := params[name]; exists {
			return nil, fmt.Errorf("duplicate parameter %q", name)
		}
		if strings.HasSuffix(strings.TrimSpace(strings.TrimSuffix(tag, ">")), "/") {
			params[name] = ""
			inner = rest
			continue
		}
		closeIdx := strings.Index(rest, dsmlParamClose)
		if closeIdx < 0 {
			return nil, fmt.Errorf("unterminated parameter %q", name)
		}
		// DSML parameter bodies carry raw text (not XML entities), so code
		// containing <, > or & is preserved verbatim.
		params[name] = rest[:closeIdx]
		inner = rest[closeIdx+len(dsmlParamClose):]
	}
}

// parseDSMLTextualToolCallEnvelope parses a complete DSML tool-call envelope:
//
//	<｜DSML｜ calls>
//	<｜DSML｜ invoke name="...">
//	<｜DSML｜ parameter name="..." string="true">value</｜DSML｜ parameter>
//	</｜DSML｜ invoke>
//	</｜DSML｜ calls>
func parseDSMLTextualToolCallEnvelope(text string) ([]rawTextualToolCall, bool, error) {
	trimmed := normalizeDSML(strings.TrimSpace(strings.TrimPrefix(text, "\ufeff")))
	if !strings.HasPrefix(trimmed, dsmlCallsOpen) || !strings.HasSuffix(trimmed, dsmlCallsClose) {
		return nil, true, fmt.Errorf("expected a single <｜DSML｜ calls>...</｜DSML｜ calls> envelope")
	}
	body := trimmed[len(dsmlCallsOpen) : len(trimmed)-len(dsmlCallsClose)]
	var calls []rawTextualToolCall
	for {
		body = strings.TrimLeft(body, " \t\r\n")
		if body == "" {
			break
		}
		if len(calls) >= maxTextualToolCalls {
			return nil, true, fmt.Errorf("too many tool calls (limit %d)", maxTextualToolCalls)
		}
		if !strings.HasPrefix(body, dsmlInvokeOpen) {
			return nil, true, fmt.Errorf("unexpected content before <｜DSML｜ invoke>: %.40q", body)
		}
		end := findTagEnd(body)
		if end < 0 {
			return nil, true, fmt.Errorf("unterminated <｜DSML｜ invoke> tag")
		}
		tag := body[:end+1]
		rest := body[end+1:]
		if !isDSMLTag(tag, "invoke") {
			return nil, true, fmt.Errorf("malformed <｜DSML｜ invoke> tag: %.60q", tag)
		}
		name, ok := tagNameAttr(tag)
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, true, fmt.Errorf("<｜DSML｜ invoke> is missing a name attribute")
		}
		closeIdx := strings.Index(rest, dsmlInvokeClose)
		if closeIdx < 0 {
			return nil, true, fmt.Errorf("unterminated <｜DSML｜ invoke name=%q>", name)
		}
		params, perr := parseDSMLParameters(rest[:closeIdx])
		if perr != nil {
			return nil, true, fmt.Errorf("%s: %w", name, perr)
		}
		calls = append(calls, rawTextualToolCall{Name: name, Params: params})
		body = rest[closeIdx+len(dsmlInvokeClose):]
	}
	if len(calls) == 0 {
		return nil, true, fmt.Errorf("envelope contains no <｜DSML｜ invoke> calls")
	}
	return calls, true, nil
}

// parseTextualToolCallEnvelope parses the complete assistant text as one
// textual tool-call envelope (<tool_calls> with <tool_invoke> entries, or a
// DSML <｜DSML｜ calls> envelope).
// It returns detected=false when the text does not start with a recognized
// envelope; detected=true with err != nil means the envelope is malformed or
// unsupported and MUST surface as an explicit error rather than a final answer.
func parseTextualToolCallEnvelope(text string) (calls []rawTextualToolCall, detected bool, err error) {
	if !looksLikeTextualToolCall(text) {
		return nil, false, nil
	}
	if len(text) > maxTextualToolCallBytes {
		return nil, true, fmt.Errorf("envelope exceeds %d bytes", maxTextualToolCallBytes)
	}
	trimmed := strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if strings.HasPrefix(trimmed, dsmlOpenPrefix) || strings.HasPrefix(trimmed, "<|DSML|") {
		return parseDSMLTextualToolCallEnvelope(trimmed)
	}
	const openTag = "<tool_calls>"
	const closeTag = "</tool_calls>"
	if !strings.HasPrefix(trimmed, openTag) || !strings.HasSuffix(trimmed, closeTag) {
		return nil, true, fmt.Errorf("expected a single <tool_calls>...</tool_calls> envelope")
	}
	body := trimmed[len(openTag) : len(trimmed)-len(closeTag)]
	for {
		body = strings.TrimLeft(body, " \t\r\n")
		if body == "" {
			break
		}
		if len(calls) >= maxTextualToolCalls {
			return nil, true, fmt.Errorf("too many tool calls (limit %d)", maxTextualToolCalls)
		}
		if !strings.HasPrefix(body, "<tool_invoke") {
			return nil, true, fmt.Errorf("unexpected content before <tool_invoke>: %.40q", body)
		}
		end := findTagEnd(body)
		if end < 0 {
			return nil, true, fmt.Errorf("unterminated <tool_invoke> tag")
		}
		tag := body[:end+1]
		rest := body[end+1:]
		if !validTagPrefix(tag, "tool_invoke") {
			return nil, true, fmt.Errorf("malformed <tool_invoke> tag: %.60q", tag)
		}
		name, ok := tagNameAttr(tag)
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, true, fmt.Errorf("<tool_invoke> is missing a name attribute")
		}
		closing := "</tool_invoke>"
		closeIdx := strings.Index(rest, closing)
		if closeIdx < 0 {
			return nil, true, fmt.Errorf("unterminated <tool_invoke name=%q>", name)
		}
		params, perr := parseTextualParameters(rest[:closeIdx])
		if perr != nil {
			return nil, true, fmt.Errorf("%s: %w", name, perr)
		}
		calls = append(calls, rawTextualToolCall{Name: name, Params: params})
		body = rest[closeIdx+len(closing):]
	}
	if len(calls) == 0 {
		return nil, true, fmt.Errorf("envelope contains no <tool_invoke> calls")
	}
	return calls, true, nil
}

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

// parseRecoveredTextualToolCalls converts a textual envelope into structured
// tool_use blocks. Marker bytes are not preserved as assistant text.
func (a *Agent) parseRecoveredTextualToolCalls(text string) ([]llm.ContentBlock, bool, error) {
	rawCalls, detected, err := parseTextualToolCallEnvelope(text)
	if !detected || err != nil {
		return nil, detected, err
	}
	calls := make([]llm.ContentBlock, 0, len(rawCalls))
	for i, raw := range rawCalls {
		args := make(map[string]any, len(raw.Params))
		for name, value := range raw.Params {
			decoded, perr := coerceTextualParameter(value, a.textualToolParameterType(raw.Name, name))
			if perr != nil {
				return nil, true, fmt.Errorf("%s parameter %q: %w", raw.Name, name, perr)
			}
			args[name] = decoded
		}
		input, merr := json.Marshal(args)
		if merr != nil {
			return nil, true, fmt.Errorf("%s: encode arguments: %w", raw.Name, merr)
		}
		calls = append(calls, llm.ContentBlock{
			Type:  "tool_use",
			ID:    fmt.Sprintf("call_text_%d_%d", len(a.messages), i+1),
			Name:  raw.Name,
			Input: input,
		})
	}
	return calls, true, nil
}

// assistantMessageWithTextualToolCalls builds the masked assistant history
// message for recovered tool calls, dropping the raw textual envelope.
func (a *Agent) assistantMessageWithTextualToolCalls(original []llm.ContentBlock, calls []llm.ContentBlock) llm.Message {
	blocks := make([]llm.ContentBlock, 0, len(original)+len(calls))
	for _, b := range original {
		if b.Type == "text" {
			continue
		}
		blocks = append(blocks, b)
	}
	blocks = append(blocks, calls...)
	return maskMessage(a.re, llm.Message{Role: "assistant", Content: blocks})
}

// EOF: "text_tool_calls.go"
