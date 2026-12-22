// File: "surrogate_guard.go"

package redact

import (
	"regexp"
	"sort"
	"strings"
)

// Surrogate-shaped values that are high-confidence outputs of the embedded
// surrogate generators. Documentation IPv4/IPv6 ranges are intentionally not
// matched: they are common in documentation and tests and would cause too
// many false positives for a reject-capable guard.
var (
	// surrogatePathRE matches a path-like token containing a generated
	// segment redacted-<index>-<hex>.
	surrogatePathRE = regexp.MustCompile(`(?:^|[\s"'(\[=,:;])([^\s"'<>]*redacted-[0-9]+-[0-9a-fA-F]{4,}[^\s"'<>]*)`)
	// surrogateInvalidRE matches an email or domain in the reserved .invalid
	// zone (RFC 2606), used by the embedded email/domain/URL surrogates.
	surrogateInvalidRE = regexp.MustCompile(`(?:^|[^\w.-])((?:[A-Za-z0-9._%+\-]+@)?(?:[A-Za-z0-9-]+\.)+invalid\b)`)
)

type surrogateFinding struct {
	start int
	end   int
	value string
}

// UnresolvedSurrogates returns high-confidence surrogate-shaped values in
// text that are not present in the vault (for example an invented
// /redacted-1-abcd/file path or an address in the reserved .invalid zone).
// Known substitutions produced by this engine, allowlisted values and
// placeholder tokens are not reported. The result preserves document order
// and contains unique values.
func (e *Engine) UnresolvedSurrogates(text string) []string {
	if e == nil || text == "" {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return nil
	}
	protected := e.protectedIntervals(text)
	var found []surrogateFinding
	collect := func(re *regexp.Regexp) {
		for _, loc := range re.FindAllStringSubmatchIndex(text, -1) {
			if len(loc) < 4 || loc[2] < 0 || loc[3] < 0 || loc[2] >= loc[3] {
				continue
			}
			start, end := loc[2], loc[3]
			value := text[start:end]
			if e.allowlist[value] || overlapsAny(start, end, protected) {
				continue
			}
			found = append(found, surrogateFinding{start: start, end: end, value: value})
		}
	}
	collect(surrogatePathRE)
	collect(surrogateInvalidRE)
	if len(found) == 0 {
		return nil
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].start < found[j].start })
	seen := make(map[string]bool, len(found))
	out := make([]string, 0, len(found))
	for _, f := range found {
		if seen[f.value] {
			continue
		}
		seen[f.value] = true
		out = append(out, f.value)
	}
	return out
}

// FormatSurrogateFindings renders surrogate findings for a tool result
// warning or error: bounded count and per-value length, so a long invented
// path cannot bloat the transcript.
func FormatSurrogateFindings(findings []string) string {
	const maxItems = 4
	const maxValueLen = 120
	if len(findings) == 0 {
		return ""
	}
	shown := findings
	suffix := ""
	if len(shown) > maxItems {
		shown = shown[:maxItems]
		suffix = ", ..."
	}
	parts := make([]string, 0, len(shown))
	for _, f := range shown {
		if len(f) > maxValueLen {
			f = f[:maxValueLen] + "..."
		}
		parts = append(parts, f)
	}
	return strings.Join(parts, ", ") + suffix
}

// EOF: "surrogate_guard.go"
