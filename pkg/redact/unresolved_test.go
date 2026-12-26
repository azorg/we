// File: "unresolved_test.go"

package redact

import (
	"strings"
	"testing"
)

// Test_UnresolvedFindsLegacyPlaceholdersInResumedHistory checks the migration
// path for sessions saved before the surrogate default: a resumed session
// keeps old placeholder tokens in its history, and Unresolved must report the
// tokens that the current in-memory vault cannot restore (a new process has an
// empty vault), while a surrogate value in a reserved zone is not a
// placeholder.
func Test_UnresolvedFindsLegacyPlaceholdersInResumedHistory(t *testing.T) {
	e := NewDefault()
	legacy := "__WE_" + "62d695_EMAIL_1__"
	invented := "__WE_" + "deadbeef_PATH_9__"
	history := strings.Join([]string{
		"old user mail " + legacy,
		"still unknown " + invented,
		"surrogate mail abc@def.invalid",
	}, "\n")
	got := e.Unresolved(history)
	if len(got) != 2 {
		t.Fatalf("Unresolved(legacy history) = %v, want 2 tokens", got)
	}
	// Unmask leaves unknown legacy tokens untouched (fail-loud at the call
	// site, never silent guessing).
	restored := e.Unmask(history)
	if !strings.Contains(restored, legacy) || !strings.Contains(restored, invented) {
		t.Errorf("Unmask must keep unknown tokens: %q", restored)
	}
	if again := e.Unresolved(restored); len(again) != 2 {
		t.Errorf("Unresolved after Unmask = %v, want 2", again)
	}
	// After switching to the placeholder style the same legacy shape is the
	// active style, and a fresh engine still cannot resolve foreign tokens.
	ep := New(Options{Enabled: true, Style: PlaceholderStyle})
	if got := ep.Unresolved(history); len(got) != 2 {
		t.Errorf("placeholder-style Unresolved = %v, want 2", got)
	}
	// A token created by this engine resolves and is not reported.
	masked := ep.Mask("alice@example.com")
	if got := ep.Unresolved(masked); len(got) != 0 {
		t.Errorf("own placeholder reported unresolved: %v (%q)", got, masked)
	}
}

// EOF: "unresolved_test.go"
