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

// surrogateTrimCutset removes prose/markdown punctuation that can follow an
// extracted surrogate-shaped token without being part of the generated value.
const surrogateTrimCutset = ".,;:!?\x60)]}"

// surrogateFinding is an extracted surrogate-shaped span in text.
type surrogateFinding struct {
	start int
	end   int
	value string
}

// trimSurrogateValue removes leading markdown wrappers and trailing
// sentence/markdown punctuation from an extracted surrogate-shaped token.
func trimSurrogateValue(value string) string {
	value = strings.TrimLeft(value, "\x60([{")
	return strings.TrimRight(value, surrogateTrimCutset)
}

// surrogateShapeMatches extracts surrogate-shaped values in document order.
// It is shared by unresolved-surrogate reporting and by issued surrogate
// correlation so both use exactly the same candidate shape.
func surrogateShapeMatches(text string) []surrogateFinding {
	if text == "" {
		return nil
	}
	var found []surrogateFinding
	collect := func(re *regexp.Regexp) {
		for _, loc := range re.FindAllStringSubmatchIndex(text, -1) {
			if len(loc) < 4 || loc[2] < 0 || loc[3] < 0 || loc[2] >= loc[3] {
				continue
			}
			found = append(found, surrogateFinding{start: loc[2], end: loc[3], value: text[loc[2]:loc[3]]})
		}
	}
	collect(surrogatePathRE)
	collect(surrogateInvalidRE)
	sort.SliceStable(found, func(i, j int) bool { return found[i].start < found[j].start })
	return found
}

// UnresolvedSurrogateFindings returns high-confidence surrogate-shaped values
// in text that are not present in the vault, together with their estimated
// invention probability in percent. Values already issued to the model as
// literal text, known substitutions, allowlisted values and placeholder
// tokens are not reported. The result preserves document order and contains
// unique values.
func (e *Engine) UnresolvedSurrogateFindings(text string) []SurrogateFinding {
	if e == nil || text == "" {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return nil
	}
	protected := e.protectedIntervals(text)
	found := surrogateShapeMatches(text)
	if len(found) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(found))
	out := make([]SurrogateFinding, 0, len(found))
	for _, f := range found {
		value := trimSurrogateValue(f.value)
		if value == "" || seen[value] {
			continue
		}
		if e.allowlist[value] || e.issued[value] || overlapsAny(f.start, f.end, protected) {
			continue
		}
		seen[value] = true
		out = append(out, SurrogateFinding{Value: value, Probability: e.surrogateInventionProbabilityLocked(value)})
	}
	return out
}

// UnresolvedSurrogates returns the values of UnresolvedSurrogateFindings in
// document order.
func (e *Engine) UnresolvedSurrogates(text string) []string {
	findings := e.UnresolvedSurrogateFindings(text)
	if len(findings) == 0 {
		return nil
	}
	out := make([]string, len(findings))
	for i, f := range findings {
		out[i] = f.Value
	}
	return out
}

// InventedSurrogates returns unresolved surrogate-shaped values in text whose
// estimated invention probability reaches SurrogateInventionThreshold percent.
func (e *Engine) InventedSurrogates(text string) []string {
	findings := e.UnresolvedSurrogateFindings(text)
	var out []string
	for _, f := range findings {
		if f.Probability >= SurrogateInventionThreshold {
			out = append(out, f.Value)
		}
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
