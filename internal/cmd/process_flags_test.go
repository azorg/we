// File: "process_flags_test.go"

package cmd

import (
	"os"
	"testing"
)

// TestApplyProcessFlagsRestoresEnv checks that --offline/--verbose exported to
// the process environment by run/tui are restored after the command
// (BUG-0147). The global -offline flag remains process-wide by contract and
// is covered by TestGlobalSingleDashFlags.
func TestApplyProcessFlagsRestoresEnv(t *testing.T) {
	t.Setenv("WE_OFFLINE", "")
	t.Setenv("WE_VERBOSE", "")
	if err := os.Unsetenv("WE_OFFLINE"); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("WE_VERBOSE"); err != nil {
		t.Fatal(err)
	}

	r := resourceFlags{offline: true, verbose: true}
	restore := r.applyProcessFlags()
	if got := os.Getenv("WE_OFFLINE"); got != "1" {
		t.Fatalf("WE_OFFLINE during command = %q, want 1", got)
	}
	if got := os.Getenv("WE_VERBOSE"); got != "1" {
		t.Fatalf("WE_VERBOSE during command = %q, want 1", got)
	}
	restore()
	if got := os.Getenv("WE_OFFLINE"); got != "" {
		t.Fatalf("WE_OFFLINE after restore = %q, want empty", got)
	}
	if got := os.Getenv("WE_VERBOSE"); got != "" {
		t.Fatalf("WE_VERBOSE after restore = %q, want empty", got)
	}

	// A pre-existing value is preserved, not overwritten.
	if err := os.Setenv("WE_OFFLINE", "keep"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Setenv("WE_OFFLINE", "") })
	r = resourceFlags{offline: true}
	restore = r.applyProcessFlags()
	if got := os.Getenv("WE_OFFLINE"); got != "1" {
		t.Fatalf("WE_OFFLINE override during command = %q, want 1", got)
	}
	restore()
	if got := os.Getenv("WE_OFFLINE"); got != "keep" {
		t.Fatalf("WE_OFFLINE after restore = %q, want keep", got)
	}
}

// EOF: "process_flags_test.go"
