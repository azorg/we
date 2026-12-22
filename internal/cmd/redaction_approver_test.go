// File: "redaction_approver_test.go"

package cmd

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
)

// TestRedactionCandidateSummaryPreviews is the BUG 0063 regression for the CLI
// redaction prompt: masked value previews are shown, raw values are not.
func TestRedactionCandidateSummaryPreviews(t *testing.T) {
	req := core.RedactionRequest{
		Candidates: []core.RedactionCandidateSummary{
			{Kind: "PASSWORD", Count: 1, Previews: []string{"h***2"}},
			{Kind: "CARD", Count: 2, Previews: []string{"4***7", "5***6"}},
		},
		Total: 3,
	}
	summary := redactionCandidateSummary(req)
	for _, want := range []string{`PASSWORD ("h***2")`, `CARD x2 ("4***7", "5***6")`} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q: %q", want, summary)
		}
	}
	if strings.Contains(summary, "hunter2") {
		t.Errorf("summary leaked a raw value: %q", summary)
	}
	// Without previews the legacy compact form is preserved.
	plain := redactionCandidateSummary(core.RedactionRequest{
		Candidates: []core.RedactionCandidateSummary{{Kind: "EMAIL", Count: 2}},
		Total:      2,
	})
	if plain != "EMAIL x2" {
		t.Errorf("plain summary = %q, want EMAIL x2", plain)
	}
}

// EOF: "redaction_approver_test.go"
