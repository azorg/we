// File: "surrogate_guard.go"

package core

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

// surrogateGuardTool reports whether the tool can mutate state and therefore
// deserves the surrogate-shaped argument guard (write/edit/bash only; read-only
// tools fail naturally on a nonexistent value).
func surrogateGuardTool(tool string) bool {
	switch tool {
	case "write", "edit", "bash":
		return true
	default:
		return false
	}
}

// surrogateGuardFindings returns surrogate-shaped values in tool arguments
// that are not present in the engine vault. An empty result means the guard is
// off, disabled, not applicable to the tool, or nothing suspicious was found.
func surrogateGuardFindings(re *redact.Engine, tool string, input json.RawMessage) []string {
	if re == nil || !re.Enabled() || !surrogateGuardTool(tool) || len(input) == 0 {
		return nil
	}
	if re.SurrogateGuard() == redact.SurrogateGuardOff {
		return nil
	}
	return re.UnresolvedSurrogates(string(input))
}

// unresolvedSurrogateResult rejects a mutating tool call whose arguments
// contain surrogate-shaped values missing from the vault (guard mode reject).
func unresolvedSurrogateResult(call llm.ContentBlock, findings []string) llm.ContentBlock {
	message := fmt.Sprintf("error: unresolved redaction surrogate(s) in %s arguments: %s; tool not executed (ask the user to repeat the value)", call.Name, redact.FormatSurrogateFindings(findings))
	return llm.ContentBlock{
		Type:      "tool_result",
		ToolUseID: call.ID,
		Content:   truncateToolOutput(message),
		IsError:   true,
	}
}

// appendSurrogateWarning adds a warning to the tool result when the guard is
// in warn mode; the tool still executes.
func appendSurrogateWarning(result llm.ContentBlock, findings []string, tool string) llm.ContentBlock {
	if len(findings) == 0 {
		return result
	}
	warning := fmt.Sprintf("warning: redaction surrogate(s) not found in the vault in %s arguments: %s; verify with the user before using these values.", tool, redact.FormatSurrogateFindings(findings))
	if strings.TrimSpace(result.Content) == "" {
		result.Content = warning
		return result
	}
	result.Content = truncateToolOutput(result.Content + "\n" + warning)
	return result
}

// EOF: "surrogate_guard.go"
