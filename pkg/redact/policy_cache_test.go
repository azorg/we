// File: "policy_cache_test.go"

package redact

import (
	"strings"
	"testing"
)

// Test_ScanCacheReusesAndInvalidates verifies that detector scan results for
// repeated text are cached across ScanCandidates/MaskCandidatesWhere calls,
// survive workspace changes, and are dropped when scan options change.
func Test_ScanCacheReusesAndInvalidates(t *testing.T) {
	e := NewDefault()
	text := strings.Repeat("contact alice@example.com inn 7707083890\n", 20)
	candidates := e.ScanCandidates(text)
	if len(candidates) == 0 {
		t.Fatal("expected candidates in sample text")
	}
	e.mu.Lock()
	first := e.scanCache[text]
	e.mu.Unlock()
	if len(first) == 0 {
		t.Fatal("ScanCandidates did not populate scanCache")
	}

	if got := e.ScanCandidates(text); len(got) != len(candidates) {
		t.Fatalf("second ScanCandidates = %d candidates, want %d", len(got), len(candidates))
	}
	if masked := e.MaskCandidatesWhere(text, nil); masked == text {
		t.Fatal("MaskCandidatesWhere did not mask candidates")
	}
	e.mu.Lock()
	second := e.scanCache[text]
	e.mu.Unlock()
	if len(second) == 0 || &first[0] != &second[0] {
		t.Fatal("repeated scan did not reuse cached matches")
	}

	e.SetWorkspace("/tmp/workspace")
	e.mu.Lock()
	third := e.scanCache[text]
	e.mu.Unlock()
	if len(third) == 0 || &first[0] != &third[0] {
		t.Fatal("SetWorkspace unexpectedly dropped raw scan cache")
	}

	e.SetOptions(Options{Enabled: true})
	e.mu.Lock()
	_, cached := e.scanCache[text]
	e.mu.Unlock()
	if cached {
		t.Fatal("SetOptions did not invalidate scan cache")
	}
}

// EOF: "policy_cache_test.go"
