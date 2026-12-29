// File: "approval_dir_test.go"

package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
)

type dirApprover struct{ d ApprovalDecision }

func (a dirApprover) Approve(context.Context, ApprovalRequest) (ApprovalDecision, error) {
	return a.d, nil
}

func TestDirectoryGrantReadAndWrite(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "src", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "src", "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := perm.NewSessionService(ws)
	opts := Options{WorkDir: ws, Mode: PermissionChat, Permissions: svc, Approver: dirApprover{ApprovalDirSession}}
	call := llmContentBlock("read", `{"path":"src/a.txt"}`)
	allow, _, denial, err := authorizeTool(context.Background(), opts, call, "src/a.txt")
	if err != nil || !allow {
		t.Fatalf("read dir approval: allow=%v err=%v denial=%q", allow, err, denial)
	}
	for _, res := range []string{"src/a.txt", "src/nested/b.txt", "src"} {
		if eff, _, matched := svc.Decide("read", res); !matched || eff != perm.Allow {
			t.Errorf("read rule %q: eff=%q matched=%v", res, eff, matched)
		}
		if eff, _, matched := svc.Decide("grep", res); !matched || eff != perm.Allow {
			t.Errorf("grep rule %q: eff=%q matched=%v", res, eff, matched)
		}
	}
	if _, _, matched := svc.Decide("read", "src2/x"); matched {
		t.Errorf("directory rule leaked to sibling prefix")
	}
	// Write grants only apply to write-edit capability, not read tools.
	writeCall := llmContentBlock("write", `{"path":"src/nested/out.txt"}`)
	settled := Options{WorkDir: ws, Mode: PermissionChat, Permissions: svc, Approver: dirApprover{ApprovalDirProject}}
	allow, _, denial, err = authorizeTool(context.Background(), settled, writeCall, "src/nested/out.txt")
	if err != nil || !allow {
		t.Fatalf("write dir approval: allow=%v err=%v denial=%q", allow, err, denial)
	}
	if eff, _, matched := svc.Decide("edit", "src/nested/out.txt"); !matched || eff != perm.Allow {
		t.Errorf("edit directory rule: eff=%q matched=%v", eff, matched)
	}
	if eff, _, matched := svc.Decide("write", "src/nested"); !matched || eff != perm.Allow {
		t.Errorf("write directory self rule: eff=%q matched=%v", eff, matched)
	}
	if _, _, matched := svc.Decide("write", "src/other.txt"); matched {
		t.Errorf("write directory grant must stay under src/nested")
	}
	if _, _, matched := svc.Decide("read", "other/a.txt"); matched {
		t.Errorf("read rule should not match unrelated write grant")
	}
	// Directory plan helpers.
	pat, toolsOut, ok := DirectoryGrantPlan(ws, "ls", "src")
	if !ok || pat != "src/**" || len(toolsOut) != 6 {
		t.Fatalf("DirectoryGrantPlan ls = %q %v %v", pat, toolsOut, ok)
	}
	pat, _, ok = DirectoryGrantPlan(ws, "write", "top.txt")
	if !ok || pat != "**" && pat != "*" {
		t.Fatalf("DirectoryGrantPlan root write = %q %v", pat, ok)
	}
	if _, _, ok := DirectoryGrantPlan(ws, "bash", "ls"); ok {
		t.Errorf("bash must not support directory grant")
	}
}

func TestDirectoryProjectGrantDoesNotTouchUserStore(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "src", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	svc := perm.NewSessionService(ws)
	opts := Options{WorkDir: ws, Mode: PermissionChat, Permissions: svc, Approver: dirApprover{ApprovalDirProject}}
	call := llmContentBlock("write", `{"path":"src/nested/out.txt"}`)
	allow, _, denial, err := authorizeTool(context.Background(), opts, call, "src/nested/out.txt")
	if err != nil || !allow {
		t.Fatalf("write dir approval: allow=%v err=%v denial=%q", allow, err, denial)
	}
	if _, err := os.Stat(filepath.Join(agentDir, "permissions.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("user permission store touched: err=%v", err)
	}
	if eff, _, matched := svc.Decide("write", "src/nested/out.txt"); !matched || eff != perm.Allow {
		t.Errorf("write rule: eff=%q matched=%v", eff, matched)
	}
}

func llmContentBlock(name, input string) llm.ContentBlock {
	return llm.ContentBlock{Type: "tool_use", ID: "call_1", Name: name, Input: []byte(input)}
}

// EOF: "approval_dir_test.go"
