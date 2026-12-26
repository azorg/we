// File: "surrogate_guard.go"

package core

import (
	"bytes"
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

// surrogateGuardFindings returns unresolved surrogate-shaped values in tool
// argument string values with their invention probabilities. It scans decoded
// JSON string values (not the raw JSON envelope), so escaped newlines and
// quotes cannot become part of a finding.
func surrogateGuardFindings(re *redact.Engine, tool string, input json.RawMessage) []redact.SurrogateFinding {
	if re == nil || !re.Enabled() || !surrogateGuardTool(tool) || len(input) == 0 {
		return nil
	}
	if re.SurrogateGuard() == redact.SurrogateGuardOff {
		return nil
	}
	var out []redact.SurrogateFinding
	seen := make(map[string]bool)
	walkJSONStringValues(input, func(s string) {
		for _, finding := range re.UnresolvedSurrogateFindings(s) {
			if finding.Value == "" || seen[finding.Value] {
				continue
			}
			seen[finding.Value] = true
			out = append(out, finding)
		}
	})
	return out
}

// surrogateGuardBlocked returns the values that block a mutating tool call
// under the active guard mode. In auto mode only findings whose estimated
// invention probability reaches redact.SurrogateInventionThreshold block;
// reject mode blocks every unresolved surrogate-shaped value; warn and off
// block nothing.
func surrogateGuardBlocked(re *redact.Engine, findings []redact.SurrogateFinding) []string {
	if re == nil || len(findings) == 0 {
		return nil
	}
	var values []string
	switch re.SurrogateGuard() {
	case redact.SurrogateGuardReject:
		for _, f := range findings {
			values = append(values, f.Value)
		}
	case redact.SurrogateGuardAuto:
		for _, f := range findings {
			if f.Probability >= redact.SurrogateInventionThreshold {
				values = append(values, f.Value)
			}
		}
	}
	return values
}

// surrogateFindingValues extracts finding values for warning text.
func surrogateFindingValues(findings []redact.SurrogateFinding) []string {
	if len(findings) == 0 {
		return nil
	}
	values := make([]string, len(findings))
	for i, f := range findings {
		values[i] = f.Value
	}
	return values
}

// unresolvedSurrogateResult rejects a mutating tool call in strict reject
// mode when arguments contain surrogate-shaped values missing from the vault.
func unresolvedSurrogateResult(call llm.ContentBlock, findings []string) llm.ContentBlock {
	message := fmt.Sprintf("error: unresolved redaction surrogate(s) in %s arguments: %s; tool not executed (use the literal value from the user/tool output or ask the user; do not retry with modified values)", call.Name, redact.FormatSurrogateFindings(findings))
	return llm.ContentBlock{
		Type:      "tool_result",
		ToolUseID: call.ID,
		Content:   truncateToolOutput(message),
		IsError:   true,
	}
}

// surrogateRejectionResult renders the error tool result for a blocked
// mutating call: auto mode names the invented-surrogate probability, while
// reject mode keeps the unresolved-surrogate wording.
func surrogateRejectionResult(call llm.ContentBlock, re *redact.Engine, findings []string) llm.ContentBlock {
	if re != nil && re.SurrogateGuard() == redact.SurrogateGuardAuto {
		return inventedSurrogateResult(call, findings)
	}
	return unresolvedSurrogateResult(call, findings)
}

// inventedSurrogateResult rejects a mutating tool call in auto mode when the
// estimated probability that the model invented an unresolved surrogate shape
// reaches redact.SurrogateInventionThreshold.
func inventedSurrogateResult(call llm.ContentBlock, findings []string) llm.ContentBlock {
	message := fmt.Sprintf("error: invented redaction surrogate(s) in %s arguments (estimated probability >= %d%%): %s; tool not executed (use the literal value from the user/tool output or ask the user; do not retry with modified values)", call.Name, redact.SurrogateInventionThreshold, redact.FormatSurrogateFindings(findings))
	return llm.ContentBlock{
		Type:      "tool_result",
		ToolUseID: call.ID,
		Content:   truncateToolOutput(message),
		IsError:   true,
	}
}

// appendSurrogateWarning adds a warning to the tool result when a guard mode
// keeps the call executable (warn, or auto below the invention threshold).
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

// markIssuedRequest records the surrogate-shaped values presented to the
// model by one outbound provider request. Assistant messages only contribute
// known vault substitutions, so literal surrogate shapes previously authored
// by the model itself are not mistaken for values issued to it.
func markIssuedRequest(re *redact.Engine, req llm.Request) {
	if re == nil || !re.Enabled() {
		return
	}
	markIssued := func(s string) {
		if s != "" {
			re.MarkIssuedSurrogates(s)
		}
	}
	markSubstitutions := func(s string) {
		if s != "" {
			re.MarkIssuedSubstitutions(s)
		}
	}
	markIssued(req.System)
	for _, tool := range req.Tools {
		markIssued(tool.Description)
	}
	for _, msg := range req.Messages {
		markText := markIssued
		if msg.Role == "assistant" {
			markText = markSubstitutions
		}
		switch content := msg.Content.(type) {
		case string:
			markText(content)
		case []llm.ContentBlock:
			for _, block := range content {
				markText(block.Text)
				markText(block.Thinking)
				markText(block.Content)
				if len(block.Input) > 0 {
					walkJSONStringValues(block.Input, markText)
				}
			}
		}
	}
}

// walkJSONStringValues walks decoded JSON string values in document order,
// including values nested in arrays and objects. Keys are not visited.
func walkJSONStringValues(raw json.RawMessage, visit func(string)) {
	if len(raw) == 0 {
		return
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := walkJSONValue(dec, visit); err != nil {
		// Invalid JSON still gets a text-level scan so it cannot bypass the
		// guard; valid tool arguments always take the decoded path above.
		visit(string(raw))
	}
}

// walkJSONValue reads one next JSON value from the decoder and walks it.
func walkJSONValue(dec *json.Decoder, visit func(string)) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	return walkJSONToken(dec, tok, visit)
}

// walkJSONToken walks a decoded JSON token; strings are visited and
// containers are traversed recursively.
func walkJSONToken(dec *json.Decoder, tok json.Token, visit func(string)) error {
	if s, ok := tok.(string); ok {
		visit(s)
		return nil
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		for dec.More() {
			if _, err := dec.Token(); err != nil {
				return err
			}
			if err := walkJSONValue(dec, visit); err != nil {
				return err
			}
		}
		_, err := dec.Token()
		return err
	case '[':
		for dec.More() {
			if err := walkJSONValue(dec, visit); err != nil {
				return err
			}
		}
		_, err := dec.Token()
		return err
	}
	return nil
}

// EOF: "surrogate_guard.go"
