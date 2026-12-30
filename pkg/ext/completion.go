// File: "completion.go"

package ext

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// CommandCompletionInvokePrefix identifies the reserved runtime invocation
	// name used to ask an extension for dynamic command argument completions.
	CommandCompletionInvokePrefix = "command-completion:"

	// DefaultCommandCompletionTimeout bounds one dynamic completion call.
	DefaultCommandCompletionTimeout = 500 * time.Millisecond

	// commandCompletionLimit bounds dynamic argument completion candidates.
	commandCompletionLimit = 32

	// commandCompletionNameBytes bounds one completion candidate value.
	commandCompletionNameBytes = 256

	// commandCompletionDescRunes bounds one completion candidate description.
	commandCompletionDescRunes = 160
)

// CommandCompletion is one dynamic argument completion candidate returned by
// an extension command.
type CommandCompletion struct {
	Name        string
	Description string
}

// CommandCompletionInvokeName returns the reserved runtime invocation name for
// one extension command.
func CommandCompletionInvokeName(name string) string {
	name = strings.TrimPrefix(strings.TrimSpace(name), "/")
	return CommandCompletionInvokePrefix + name
}

// ParseCommandCompletions normalizes a raw dynamic completion result from a
// Lua or process runtime: an array of strings or objects with name/value and
// an optional description. Malformed entries are skipped and the result is
// bounded to at most 32 unique candidates.
func ParseCommandCompletions(raw any) []CommandCompletion {
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil
	}
	out := make([]CommandCompletion, 0, min(len(items), commandCompletionLimit))
	seen := make(map[string]bool, len(out))
	for _, item := range items {
		if len(out) >= commandCompletionLimit {
			break
		}
		var name, desc string
		switch v := item.(type) {
		case string:
			name = v
		case map[string]any:
			if s, ok := v["name"].(string); ok {
				name = s
			} else if s, ok := v["value"].(string); ok {
				name = s
			}
			if s, ok := v["description"].(string); ok {
				desc = s
			} else if s, ok := v["desc"].(string); ok {
				desc = s
			}
		default:
			continue
		}
		name = strings.TrimSpace(name)
		if name == "" || len(name) > commandCompletionNameBytes || !utf8.ValidString(name) || !printableCompletionText(name) || strings.ContainsFunc(name, unicode.IsSpace) {
			continue
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		desc = strings.TrimSpace(desc)
		if desc != "" && (!utf8.ValidString(desc) || utf8.RuneCountInString(desc) > commandCompletionDescRunes || !printableCompletionText(desc)) {
			desc = ""
		}
		out = append(out, CommandCompletion{Name: name, Description: desc})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func printableCompletionText(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f || !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// EOF: "completion.go"
