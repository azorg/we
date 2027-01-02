// File: "agent_output_test.go"

package idxsvc

import (
	"strings"
	"testing"
)

func TestReboundAgentOutputDiagnosticBoundary(t *testing.T) {
	const notes = "partial: notes.md:1"
	const collision = "partial: docs: notes.md:1-2"
	const diag = "partial: docs: incomplete"
	const countLikeDiag = "partial: other-docs: missing notes.md:3"
	for _, tc := range []struct {
		name, lastRow, footer, want string
	}{
		{"legal prefix and exact coordinates", collision, "\n" + diag, notes + "\n" + agentCutMarker + "\n" + diag},
		{"marker disambiguates footer", "last.md:1", "\n" + agentCutMarker + "\n" + countLikeDiag,
			notes + "\n" + agentCutMarker + "\n" + countLikeDiag},
		{"unambiguous footer anchor", "last.md:1", "\n" + diag + "\n" + countLikeDiag,
			notes + "\n" + agentCutMarker + "\n" + diag + "\n" + countLikeDiag},
		{"ambiguous coordinate alone is data", collision, "", notes + "\n" + agentCutMarker},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := notes + "\n" + tc.lastRow + tc.footer
			masked := notes + "\n" + strings.Repeat("x", 100) + tc.footer
			if got := ReboundAgentOutput(original, masked, len(tc.want)); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReboundAgentOutputChangedBoundaries(t *testing.T) {
	original := "partial: notes.md:1\n" + agentCutMarker + "\npartial: docs: incomplete\npartial: other-docs: incomplete"
	masked := "masked-across-line-boundaries"
	want := agentCutMarker + "\n" + agentOmittedMany
	if got := ReboundAgentOutput(original, masked, AgentOutputBytes); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// EOF: "agent_output_test.go"
