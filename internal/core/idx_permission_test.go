// File: "idx_permission_test.go"

package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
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

func TestRunIdxRefsPermission(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	if err := os.WriteFile(filepath.Join(root, "note.txt"), []byte("live needle\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc, err := perm.NewService(t.TempDir(), root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GrantDirective(perm.Project, "read-all", "", perm.Allow); err != nil {
		t.Fatal(err)
	}
	query := func() llm.ContentBlock {
		t.Helper()
		fc := &fakeClient{responses: []*llm.Response{
			{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "idx", Input: json.RawMessage(`{"action":"refs","query":"needle"}`)}}},
			{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}},
		}}
		if _, err := Run(t.Context(), Options{WorkDir: root, Model: "m1", Client: fc, Permissions: svc}, "find references"); err != nil {
			t.Fatal(err)
		}
		return fc.reqs[1].Messages[2].Content.([]llm.ContentBlock)[0]
	}
	if got := query(); got.IsError || got.Content != "note.txt:1: live needle" {
		t.Fatalf("allowed refs: %+v", got)
	}
	if _, err := svc.GrantDirective(perm.Project, "all", "", perm.Deny); err != nil {
		t.Fatal(err)
	}
	if got := query(); !got.IsError || !strings.Contains(got.Content, "denies idx") || strings.Contains(got.Content, "live needle") {
		t.Fatalf("denied refs: %+v", got)
	}
}

// EOF: "idx_permission_test.go"
