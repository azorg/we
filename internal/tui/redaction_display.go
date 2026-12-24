// File: "redaction_display.go"

package tui

import (
	"bytes"
	"encoding/json"
	"strings"
)

// unmaskForDisplay restores known redaction substitutions in text shown in
// the local TUI (user prompts, subagent task prompts, tool commands and
// outputs). The redaction vault lives in process memory only (REQ-SEC-045),
// so placeholders unknown to this process (for example a session resumed in
// a new process) stay masked as stored; model thinking is not required to be
// decoded (D-172).
func (s *session) unmaskForDisplay(text string) string {
	if s == nil || s.redaction == nil || text == "" {
		return text
	}
	return s.redaction.Unmask(text)
}

// decodeToolInputForDisplay restores known redaction substitutions inside the
// JSON string values of a tool call's arguments so the TUI shows the actual
// command and arguments. Values are decoded after parsing, so a restored
// quote, backslash or newline never breaks the JSON; when nothing changes the
// original argument text is kept as is.
func (s *session) decodeToolInputForDisplay(raw string) string {
	if s == nil || s.redaction == nil || strings.TrimSpace(raw) == "" {
		return raw
	}
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return s.redaction.Unmask(raw)
	}
	changed := false
	decoded := unmaskJSONStrings(value, func(text string) string {
		out := s.redaction.Unmask(text)
		if out != text {
			changed = true
		}
		return out
	})
	if !changed {
		return raw
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(decoded); err != nil {
		return raw
	}
	return strings.TrimRight(buf.String(), "\n")
}

// unmaskJSONStrings applies f to every string value of a decoded JSON value,
// keeping object keys and non-string scalars intact.
func unmaskJSONStrings(v any, f func(string) string) any {
	switch x := v.(type) {
	case string:
		return f(x)
	case []any:
		for i := range x {
			x[i] = unmaskJSONStrings(x[i], f)
		}
		return x
	case map[string]any:
		for k, item := range x {
			x[k] = unmaskJSONStrings(item, f)
		}
		return x
	default:
		return v
	}
}

// EOF: "redaction_display.go"
