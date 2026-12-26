// File: "progress_failure.go"

package core

import (
	"strings"

	"github.com/azorg/we/internal/llm"
)

// toolBatchFailureClass returns a stable class for a batch whose results are
// all deterministic tool failures of the same kind (guard/redaction/policy/
// validation/edit errors). It returns "" when the batch contains a successful
// result, an unrecognized failure, or mixed failure classes, so productive
// progress and unrelated failures reset the repetition streak.
func toolBatchFailureClass(results []llm.ContentBlock) string {
	if len(results) == 0 {
		return ""
	}
	class := ""
	for _, result := range results {
		if !result.IsError {
			return ""
		}
		next := toolFailureClass(result.Content)
		if next == "" {
			return ""
		}
		if class != "" && class != next {
			return ""
		}
		class = next
	}
	return class
}

// toolFailureClass maps deterministic tool failures to a class that ignores
// variable arguments (resources, paths, tokens), allowing the progress guard
// to detect alternating attempts that hit the same refusal class.
func toolFailureClass(content string) string {
	line := strings.ToLower(strings.TrimSpace(content))
	if idx := strings.IndexByte(line, '\n'); idx >= 0 {
		line = line[:idx]
	}
	switch {
	case strings.Contains(line, "secret path"), strings.Contains(line, "protected path"):
		return "guard:path"
	case strings.Contains(line, "dynamic/obfuscated"):
		return "guard:dynamic_shell"
	case strings.Contains(line, "redaction placeholder"),
		strings.Contains(line, "redaction surrogate"),
		strings.Contains(line, "invented redaction"),
		strings.Contains(line, "unresolved redaction"):
		return "guard:redaction"
	case strings.Contains(line, "plan mode is not active"):
		return "validation:plan_mode"
	case strings.Contains(line, "handbook:") &&
		(strings.Contains(line, "not found") || strings.Contains(line, "unknown topic")):
		return "validation:handbook"
	case strings.Contains(line, "todo_write:"):
		return "validation:todo_write"
	case strings.Contains(line, "command rejected:"):
		return "guard:policy"
	case strings.HasPrefix(line, "permission denied:"),
		strings.Contains(line, "rejected by user"):
		return "guard:permission"
	case strings.HasPrefix(line, "edit ") &&
		(strings.Contains(line, "old text not found") || strings.Contains(line, "old text occurs")):
		return "edit:context"
	default:
		return ""
	}
}

// EOF: "progress_failure.go"
