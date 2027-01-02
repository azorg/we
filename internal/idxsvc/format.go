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
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	merged := mergeRecords(recs)
	truncated := len(merged) > limit
	if truncated {
		merged = merged[:limit]
	}
	return renderRecords(action, merged, truncated, false)
}

// renderRecords formats the selected prefix without reordering or deduplicating it.
func renderRecords(action string, records []Record, truncated, showOwner bool) string {
	lines := recordLines(action, records, showOwner)
	if truncated {
		lines = append(lines, "...[truncated]")
	}
	return strings.Join(lines, "\n")
}

// recordLines returns one rendered line per selected record.
func recordLines(action string, records []Record, showOwner bool) []string {
	lines := make([]string, 0, len(records)+1)
	if len(records) == 0 {
		lines = append(lines, "no matches")
	}
	for _, r := range records {
		line := recordLine(action, r)
		if showOwner && r.Owner != "" && (action == "search" || action == "sym" || action == "file") {
			line += fmt.Sprintf(" owner=%q", r.Owner)
		}
		lines = append(lines, line)
	}
	return lines
}

// EOF: "format.go"
