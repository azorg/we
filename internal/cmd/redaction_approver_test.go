// File: "redaction_approver_test.go"

package cmd

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
)

// TestRedactionCandidateSummaryReplacements is the CLI redaction dialog
// regression: the menu shows explicit value -> replacement pairs and never
// asterisk-masked previews.
func TestRedactionCandidateSummaryReplacements(t *testing.T) {
	req := core.RedactionRequest{
		Candidates: []core.RedactionCandidateSummary{
			{Kind: "PASSWORD", Count: 1, Replacements: []core.RedactionReplacement{{Value: "hunter2", Replacement: "gqzkjj8"}}},
			{Kind: "CARD", Count: 2, Replacements: []core.RedactionReplacement{
				{Value: "4111111111111111", Replacement: "4222222222222222"},
				{Value: "5500000000000004", Replacement: "5511111111111115"},
			}},
		},
		Total: 3,
	}
	summary := redactionCandidateSummary(req)
	for _, want := range []string{
		"[redaction] found 3 candidate(s):",
		"PASSWORD: \"hunter2\" -> \"gqzkjj8\"",
		"CARD x2: \"4111111111111111\" -> \"4222222222222222\"; \"5500000000000004\" -> \"5511111111111115\"",
	} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q: %q", want, summary)
		}
	}
	if strings.Contains(summary, "***") {
		t.Errorf("summary still contains masked preview: %q", summary)
	}
	// Without replacements only the kind/count line remains.
	plain := redactionCandidateSummary(core.RedactionRequest{
		Candidates: []core.RedactionCandidateSummary{{Kind: "EMAIL", Count: 2}},
		Total:      2,
	})
	if plain != "[redaction] found 2 candidate(s):\n  EMAIL x2" {
		t.Errorf("plain summary = %q", plain)
	}
}

// EOF: "redaction_approver_test.go"
