// File: "idx_permission_test.go"

package core

import (
	"testing"
)

// TestIdxReadOnlyPermissionClass verifies that the workspace index tool is
// classified as a read-only tool across permission modes and directory grants.
func TestIdxReadOnlyPermissionClass(t *testing.T) {
	for _, mode := range []PermissionMode{PermissionAsk, PermissionAcceptEdits, PermissionFullAccess} {
		if !modeAllows(mode, "idx") {
			t.Errorf("mode %s must allow idx", mode)
		}
	}
	if modeAllows(PermissionChat, "idx") {
		t.Errorf("chat mode must not auto-allow idx")
	}
	if got := DirectoryCapability("idx"); got != "read" {
		t.Errorf("DirectoryCapability(idx) = %q, want read", got)
	}
	_, allowTools, ok := DirectoryGrantPlan("/ws", "idx", "src/a.go")
	if !ok {
		t.Fatal("DirectoryGrantPlan idx failed")
	}
	found := false
	for _, name := range allowTools {
		if name == "idx" {
			found = true
		}
	}
	if !found {
		t.Errorf("idx missing from read directory grant: %v", allowTools)
	}
}

// EOF: "idx_permission_test.go"
