// File: "builtins_test.go"

package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func Test_Builtins_WriteReadEdit(t *testing.T) {
	dir := t.TempDir()
	reg := NewBuiltins()
	ctx := context.Background()

	res, err := reg.Execute(ctx, dir, "write", json.RawMessage(`{"path":"sub/a.txt","content":"hello world"}`))
	if err != nil || res.IsError {
		t.Fatalf("write: %+v err=%v", res, err)
	}
	res, err = reg.Execute(ctx, dir, "read", json.RawMessage(`{"path":"sub/a.txt"}`))
	if err != nil || res.IsError || res.Output != "hello world" {
		t.Fatalf("read: %+v err=%v", res, err)
	}
	res, err = reg.Execute(ctx, dir, "edit", json.RawMessage(`{"path":"sub/a.txt","old":"world","new":"we"}`))
	if err != nil || res.IsError {
		t.Fatalf("edit: %+v err=%v", res, err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "sub", "a.txt"))
	if string(got) != "hello we" {
		t.Errorf("file = %q, want hello we", got)
	}
}

func Test_Builtins_EscapeRejected(t *testing.T) {
	dir := t.TempDir()
	reg := NewBuiltins()
	res, _ := reg.Execute(context.Background(), dir, "read", json.RawMessage(`{"path":"../escape.txt"}`))
	if !res.IsError || !strings.Contains(res.Output, "escapes") {
		t.Errorf("path escape result = %+v", res)
	}
}

func Test_Builtins_GrepFindLS(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "one.txt"), []byte("alpha\nbeta\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "sub", "two.go"), []byte("package sub\n"), 0o644)
	reg := NewBuiltins()
	ctx := context.Background()

	res, _ := reg.Execute(ctx, dir, "grep", json.RawMessage(`{"pattern":"beta"}`))
	if res.IsError || !strings.Contains(res.Output, "one.txt:2:beta") {
		t.Errorf("grep: %+v", res)
	}
	res, _ = reg.Execute(ctx, dir, "find", json.RawMessage(`{"pattern":"*.go"}`))
	if res.IsError || !strings.Contains(res.Output, "sub/two.go") {
		t.Errorf("find: %+v", res)
	}
	res, _ = reg.Execute(ctx, dir, "ls", json.RawMessage(`{}`))
	if res.IsError || !strings.Contains(res.Output, "sub/") {
		t.Errorf("ls: %+v", res)
	}
}

func Test_Builtins_Bash(t *testing.T) {
	dir := t.TempDir()
	reg := NewBuiltins()
	res, err := reg.Execute(context.Background(), dir, "bash", json.RawMessage(`{"command":"echo hi"}`))
	if err != nil || res.IsError || strings.TrimSpace(res.Output) != "hi" {
		t.Fatalf("bash: %+v err=%v", res, err)
	}
	res, _ = reg.Execute(context.Background(), dir, "bash", json.RawMessage(`{"command":"exit 3"}`))
	if !res.IsError || !strings.Contains(res.Output, "exit code 3") {
		t.Errorf("bash exit error: %+v", res)
	}
}

func TestBashCancelResultIncludesCauseAndDuration(t *testing.T) {
	dir := t.TempDir()
	reg := NewBuiltins()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := reg.ExecuteWithPolicy(ctx, dir, "bash", json.RawMessage(`{"command":"sleep 5"}`), StrictPolicy())
	if err != nil {
		t.Fatalf("bash canceled err = %v", err)
	}
	if !res.IsError || !strings.Contains(res.Output, "command canceled after") || !strings.Contains(res.Output, "cause: context canceled") {
		t.Fatalf("canceled output = %q", res.Output)
	}
	if !strings.Contains(res.Output, "elapsed") && !strings.Contains(res.Output, "after ") {
		t.Errorf("canceled output missing elapsed duration: %q", res.Output)
	}
	// Timeout path also reports cause and duration.
	res, err = reg.ExecuteWithPolicy(WithLimits(context.Background(), Limits{BashTimeout: 50 * time.Millisecond}), dir, "bash", json.RawMessage(`{"command":"sleep 5"}`), StrictPolicy())
	if err != nil {
		t.Fatalf("bash timeout err = %v", err)
	}
	if !res.IsError || !strings.Contains(res.Output, "command timed out after") || !strings.Contains(res.Output, "elapsed") || !strings.Contains(res.Output, "cause: context deadline exceeded") || !strings.Contains(res.Output, "timeout_ms") {
		t.Fatalf("timeout output = %q", res.Output)
	}
}

func TestBashRedirectedEmptyOutputHint(t *testing.T) {
	dir := t.TempDir()
	reg := NewBuiltins()
	res, err := reg.Execute(context.Background(), dir, "bash", json.RawMessage(`{"command":"echo hidden > out.log 2>&1; exit 3"}`))
	if err != nil {
		t.Fatalf("bash error: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Output, "exit code 3") || !strings.Contains(res.Output, "read that log") {
		t.Errorf("redirected empty exit output = %+v", res)
	}
	// Empty non-redirected output stays unadorned.
	res, _ = reg.Execute(context.Background(), dir, "bash", json.RawMessage(`{"command":"exit 4"}`))
	if !res.IsError || strings.Contains(res.Output, "read that log") {
		t.Errorf("plain exit output = %+v", res)
	}
}

func TestEditOldTextNotFoundHint(t *testing.T) {
	dir := t.TempDir()
	reg := NewBuiltins()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := reg.Execute(context.Background(), dir, "edit", json.RawMessage(`{"path":"notes.txt","old":"missing","new":"x"}`))
	if err != nil || !res.IsError {
		t.Fatalf("edit missing old text: %+v err=%v", res, err)
	}
	if !strings.Contains(res.Output, "old text not found") || !strings.Contains(res.Output, "retry once with the exact text") {
		t.Errorf("edit error = %q", res.Output)
	}
}

// EOF: "builtins_test.go"
