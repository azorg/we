// File: "surrogate_guard_test.go"

package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

func Test_SurrogateGuardToolScope(t *testing.T) {
	e := redact.New(redact.Options{Enabled: true, SurrogateGuard: redact.SurrogateGuardWarn})
	input := json.RawMessage(`{"path":"/redacted-1-abcd/note.txt"}`)
	if got := surrogateGuardFindings(e, "read", input); len(got) != 0 {
		t.Errorf("read tool must not be guarded: %v", got)
	}
	if got := surrogateGuardFindings(e, "write", input); len(got) != 1 {
		t.Errorf("write tool guard = %v, want 1 finding", got)
	}
	off := redact.New(redact.Options{Enabled: true, SurrogateGuard: redact.SurrogateGuardOff})
	if got := surrogateGuardFindings(off, "write", input); len(got) != 0 {
		t.Errorf("off guard = %v", got)
	}
}

func Test_SurrogateGuardRejectsInventedWrite(t *testing.T) {
	dir := t.TempDir()
	e := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask, SurrogateGuard: redact.SurrogateGuardReject})
	e.SetWorkspace(dir)
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		if n == 1 {
			return &llm.Response{Content: []llm.ContentBlock{{
				Type: "tool_use", ID: "c1", Name: "write",
				Input: json.RawMessage(`{"path":"redacted-1-abcd/note.txt","content":"ok"}`),
			}}}
		}
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}}
	}
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess,
		Client: &capture, Redaction: e,
	}, "write note"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(capture.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(capture.reqs))
	}
	raw, _ := json.Marshal(capture.reqs[1].Messages)
	if !strings.Contains(string(raw), "unresolved redaction surrogate") {
		t.Errorf("second request lacks surrogate rejection: %s", raw)
	}
	if _, err := os.Stat(filepath.Join(dir, "redacted-1-abcd", "note.txt")); !os.IsNotExist(err) {
		t.Errorf("rejected write created a file (err=%v)", err)
	}
}

func Test_SurrogateGuardWarnsAndExecutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "redacted-1-abcd"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask, SurrogateGuard: redact.SurrogateGuardWarn})
	e.SetWorkspace(dir)
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		if n == 1 {
			return &llm.Response{Content: []llm.ContentBlock{{
				Type: "tool_use", ID: "c1", Name: "write",
				Input: json.RawMessage(`{"path":"redacted-1-abcd/note.txt","content":"ok"}`),
			}}}
		}
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}}
	}
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess,
		Client: &capture, Redaction: e,
	}, "write note"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(capture.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(capture.reqs))
	}
	raw, _ := json.Marshal(capture.reqs[1].Messages)
	if !strings.Contains(string(raw), "warning: redaction surrogate(s) not found in the vault") {
		t.Errorf("second request lacks surrogate warning: %s", raw)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "redacted-1-abcd", "note.txt")); err != nil || string(b) != "ok" {
		t.Errorf("warn guard must execute write: %q err=%v", b, err)
	}
}

// EOF: "surrogate_guard_test.go"
