// File: "format.go"

package idxsvc

import (
	"fmt"
	"strings"
)

// recordLine renders one record in the shared compact format: "path:line"
// for refs and "path:start-end" for outline-style records.
func recordLine(action string, r Record) string {
	line := redactPath(r.Path)
	if action == "refs" {
		num := r.Line
		if num <= 0 {
			num = r.Start
		}
		if num > 0 {
			return fmt.Sprintf("%s:%d", line, num)
		}
		return line
	}
	if r.Start > 0 {
		end := r.End
		if end < r.Start {
			end = r.Start
		}
		return fmt.Sprintf("%s:%d-%d", line, r.Start, end)
	}
	if r.Line > 0 {
		return fmt.Sprintf("%s:%d", line, r.Line)
	}
	return line
}

// redactPath hides secret-like values in a display path.
func redactPath(p string) string {
	return RedactText(strings.TrimSpace(p))
}

// FormatRecords renders records as compact, redacted, deduplicated and
// deterministically ordered text lines. Empty input yields "no matches" and a
// cut result ends with the "...[truncated]" marker.
func FormatRecords(action string, recs []Record, limit int) string {
	return formatRecords(action, recs, limit, false)
}

// formatRecords optionally labels owners for MCP without changing CLI text.
func formatRecords(action string, recs []Record, limit int, showOwner bool) string {
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	merged := mergeRecords(recs)
	if len(merged) == 0 {
		return "no matches"
	}
	truncated := false
	if len(merged) > limit {
		merged = merged[:limit]
		truncated = true
	}
	lines := make([]string, 0, len(merged)+1)
	for _, r := range merged {
		line := recordLine(action, r)
		if showOwner && r.Owner != "" && (action == "search" || action == "sym" || action == "file") {
			line += fmt.Sprintf(" owner=%q", r.Owner)
		}
		lines = append(lines, line)
	}
	if truncated {
		lines = append(lines, "...[truncated]")
	}
	return strings.Join(lines, "\n")
}

// EOF: "format.go"
