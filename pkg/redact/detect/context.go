// File: "context.go"

package detect

import (
	"strings"
	"unicode/utf8"
)

// windowBefore returns up to window runes before byte offset pos.
func windowBefore(text string, pos, window int) string {
	if pos <= 0 || window <= 0 {
		return ""
	}
	if pos > len(text) {
		pos = len(text)
	}
	start := pos
	n := 0
	for start > 0 && n < window {
		_, size := utf8.DecodeLastRuneInString(text[:start])
		if size == 0 {
			break
		}
		start -= size
		n++
	}
	return text[start:pos]
}

// windowAfter returns up to window runes after byte offset pos.
func windowAfter(text string, pos, window int) string {
	if pos < 0 || pos >= len(text) || window <= 0 {
		return ""
	}
	end := pos
	n := 0
	for end < len(text) && n < window {
		_, size := utf8.DecodeRuneInString(text[end:])
		if size == 0 {
			break
		}
		end += size
		n++
	}
	return text[pos:end]
}

// contextAllowed evaluates declarative context keyword checks.
func contextAllowed(spec *ContextSpec, text string, start, end int) bool {
	if spec == nil {
		return true
	}
	window := spec.Window
	if window <= 0 {
		window = DefaultContextWindow
	}
	before := strings.ToLower(windowBefore(text, start, window))
	after := strings.ToLower(windowAfter(text, end, window))
	if len(spec.BeforeAny) > 0 && !containsAnyWord(before, spec.BeforeAny) {
		return false
	}
	if len(spec.AfterAny) > 0 && !containsAnyWord(after, spec.AfterAny) {
		return false
	}
	if len(spec.RejectBefore) > 0 && containsAnyWord(before, spec.RejectBefore) {
		return false
	}
	if len(spec.RejectAfter) > 0 && containsAnyWord(after, spec.RejectAfter) {
		return false
	}
	return true
}

func containsAnyWord(haystack string, words []string) bool {
	for _, w := range words {
		w = strings.ToLower(w)
		if w != "" && strings.Contains(haystack, w) {
			return true
		}
	}
	return false
}

// EOF: "context.go"
