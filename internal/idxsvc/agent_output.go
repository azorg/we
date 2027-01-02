// File: "agent_output.go"

package idxsvc

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// AgentOutputBytes is the hard limit for an idx result sent to the model.
const AgentOutputBytes = 16 * 1024

const (
	agentCutMarker     = "...[truncated]"
	agentPartialPrefix = "partial: "
	agentOmitted       = "partial: provider details omitted"
	agentOmittedMany   = "partial: multiple providers incomplete; details omitted"
)

var agentLineEscapes = strings.NewReplacer("\n", `\n`, "\r", `\r`, "\u0085", `\u0085`, "\u2028", `\u2028`, "\u2029", `\u2029`)

// RunAgentText bounds the actual tool result before it enters the transcript.
// The configured tool budget cannot enlarge the transcript or model limit.
// CLI, MCP and JSON callers use the unchanged facade result. Errors stay errors.
func (r *Registry) RunAgentText(ctx context.Context, req Request, budget int) (string, error) {
	budget = min(budget, AgentOutputBytes)
	res, err := r.runFormatted(ctx, req, false, budget)
	if err != nil {
		var partial *actionError
		if errors.As(err, &partial) {
			header := fmt.Sprintf("idx: idx %s: incomplete result", partial.Action)
			return formatAgentOutput([]string{header}, partial.Reasons, false, budget), err
		}
		return AgentErrorText("idx: "+err.Error(), budget), err
	}
	return res.Text, nil
}

// AgentErrorText bounds a non-provider error without cutting its message.
func AgentErrorText(text string, budget int) string {
	return boundAgentLines([]string{agentLine(text)}, nil, "", false, min(budget, AgentOutputBytes))
}

// agentLine keeps a provider-supplied message in a single display record.
func agentLine(text string) string {
	return agentLineEscapes.Replace(strings.ToValidUTF8(text, "\uFFFD"))
}

// formatAgentOutput keeps diagnostics distinct from data until both have been
// rendered. The order of the uncut facade text is preserved.
func formatAgentOutput(data, reasons []string, truncated bool, budget int) string {
	diagnostics := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		line := agentPartialPrefix + agentLine(RedactText(reason))
		// An unmarked footer must not look like a legal data coordinate
		// when the outbound budget is reapplied after masking.
		if hasAgentCoordinate(line) {
			line += "."
		}
		diagnostics = append(diagnostics, line)
	}
	return boundAgentLines(data, diagnostics, agentOmission(diagnostics), truncated, budget)
}

// agentOmission reports whether the complete set of diagnostics identifies
// multiple providers, regardless of how many diagnostic lines fit.
func agentOmission(diagnostics []string) string {
	var first string
	for _, line := range diagnostics {
		if line == agentOmittedMany {
			return agentOmittedMany
		}
		id, _, ok := strings.Cut(strings.TrimPrefix(line, agentPartialPrefix), ": ")
		if !ok {
			continue
		}
		if first != "" && first != id {
			return agentOmittedMany
		}
		first = id
	}
	if len(diagnostics) != 0 {
		return agentOmitted
	}
	return ""
}

// boundAgentLines allocates a slot for separators with each line; the extra
// slot in the budget accounts for the absence of a leading separator.
func boundAgentLines(data, diagnostics []string, omission string, truncated bool, budget int) string {
	markerCost := len(agentCutMarker) + 1
	diagnosticCost := agentLinesCost(diagnostics)
	if !truncated && agentLinesCost(data)+diagnosticCost <= budget+1 {
		return strings.Join(append(append([]string(nil), data...), diagnostics...), "\n")
	}

	available := max(budget, len(agentCutMarker)) + 1 - markerCost
	if diagnosticCost > available {
		// Even an unusually small configured tool limit cannot hide the
		// fact of provider incompleteness or split its mandatory summary.
		omissionCost := len(omission) + 1
		n, cost := agentLinePrefix(diagnostics, available-omissionCost)
		diagnostics = append(append([]string(nil), diagnostics[:n]...), omission)
		diagnosticCost = cost + omissionCost
	}
	n, _ := agentLinePrefix(data, available-diagnosticCost)
	lines := append(append([]string(nil), data[:n]...), agentCutMarker)
	return strings.Join(append(lines, diagnostics...), "\n")
}

func agentLinesCost(lines []string) int {
	var cost int
	for _, line := range lines {
		cost += len(line) + 1
	}
	return cost
}

func agentLinePrefix(lines []string, available int) (int, int) {
	var cost int
	for i, line := range lines {
		next := cost + len(line) + 1
		if next > available {
			return i, cost
		}
		cost = next
	}
	return len(lines), cost
}

// ReboundAgentOutput enforces the model budget on the result already kept in
// the transcript. Shorter masks cannot recover rows the tool stage dropped.
func ReboundAgentOutput(original, masked string, budget int) string {
	if len(masked) <= budget && strings.Count(original, "\n") == strings.Count(masked, "\n") {
		return masked
	}
	lines := strings.Split(original, "\n")
	maskedLines := strings.Split(masked, "\n")
	aligned := len(lines) == len(maskedLines)
	footer := len(lines)
	for footer > 0 && isAgentDiagnostic(lines[footer-1]) {
		footer--
	}
	endData := footer
	if footer > 0 && lines[footer-1] == agentCutMarker {
		// The formatter puts its marker between the data and the footer.
		endData--
	} else {
		// Until the footer is established, a legal coordinate takes
		// precedence over diagnostic syntax. A path may contain ": ".
		for footer < len(lines) && hasAgentCoordinate(lines[footer]) {
			footer++
		}
		endData = footer
	}
	omission := agentOmission(lines[footer:])
	if !aligned {
		// Masking changed row boundaries. Do not guess at the alignment
		// or copy any of the original text to the model.
		var diagnostics []string
		if omission != "" {
			diagnostics = []string{omission}
		}
		return boundAgentLines(nil, diagnostics, omission, true, budget)
	}
	return boundAgentLines(maskedLines[:endData], maskedLines[footer:], omission, true, budget)
}

func isAgentDiagnostic(line string) bool {
	if line == agentOmitted || line == agentOmittedMany {
		return true
	}
	rest, prefixed := strings.CutPrefix(line, agentPartialPrefix)
	id, _, separated := strings.Cut(rest, ": ")
	return prefixed && separated && declIDRe.MatchString(id)
}

func hasAgentCoordinate(line string) bool {
	i := strings.LastIndexByte(line, ':')
	if i <= 0 || (line[:i] != "." && validateRecordPath(line[:i]) != nil) {
		return false
	}
	start, end, ranged := strings.Cut(line[i+1:], "-")
	a, ok := agentLineNumber(start)
	if !ranged {
		return ok
	}
	b, endOK := agentLineNumber(end)
	return ok && endOK && a <= b
}

func agentLineNumber(s string) (int, bool) {
	if s == "" || s[0] == '0' {
		return 0, false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// EOF: "agent_output.go"
