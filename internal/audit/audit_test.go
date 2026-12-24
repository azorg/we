// File: "audit_test.go"

package audit

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRecorderReadFilterAndNoRawSecrets(t *testing.T) {
	dir := t.TempDir()
	rec, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries := []Entry{
		{Kind: "tool_call", Tool: "bash", ResourceDigest: Digest("echo SECRET"), ArgsDigest: NormalizeArgs([]byte(`{"b":2,"a":1}`)), Mode: "chat", Decision: "deny", Code: "approval_required"},
		{Kind: "tool_call", Tool: "read", ResourceDigest: Digest("a.txt"), ArgsDigest: NormalizeArgs([]byte(`{"path":"a.txt"}`)), Mode: "chat", Decision: "ok"},
		{Kind: "redaction", Decision: "info", Code: "redaction_decision"},
	}
	for _, e := range entries {
		if err := rec.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := rec.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(FilePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("journal mode = %o, want 600", info.Mode().Perm())
	}
	raw, _ := os.ReadFile(FilePath(dir))
	if strings.Contains(string(raw), "SECRET") {
		t.Errorf("journal leaked raw resource: %s", raw)
	}
	got, err := Read(dir)
	if err != nil || len(got) != 3 {
		t.Fatalf("Read = %d err=%v", len(got), err)
	}
	if got[0].Time == "" {
		t.Errorf("time not filled")
	}
	if got[0].ArgsDigest != entries[0].ArgsDigest || len(got[0].ArgsDigest) != 64 {
		t.Errorf("bad args digest %q", got[0].ArgsDigest)
	}
	// Canonical JSON order must not affect the digest.
	if NormalizeArgs([]byte(`{"a":1,"b":2}`)) != got[0].ArgsDigest {
		t.Errorf("args digest not canonical")
	}
	denied := Filter(got, "tool_call", "", "deny", 0)
	if len(denied) != 1 || denied[0].Tool != "bash" {
		t.Errorf("denied filter = %+v", denied)
	}
	last := Filter(got, "", "", "", 1)
	if len(last) != 1 || last[0].Kind != "redaction" {
		t.Errorf("limit filter = %+v", last)
	}
	line := FormatEntry(got[0])
	for _, want := range []string{"tool_call", "deny", "tool=bash", "mode=chat"} {
		if !strings.Contains(line, want) {
			t.Errorf("format missing %q: %s", want, line)
		}
	}
}

func TestRecordFileAndEnvDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "audit")
	t.Setenv("WE_AUDIT_DIR", dir)
	if DefaultDir() != dir {
		t.Fatalf("DefaultDir = %q, want %q", DefaultDir(), dir)
	}
	if err := RecordFile("", Entry{Kind: "config", Decision: "info", Code: "config_changed"}); err != nil {
		t.Fatal(err)
	}
	got, err := Read("")
	if err != nil || len(got) != 1 || got[0].Kind != "config" {
		t.Fatalf("Read = %+v err=%v", got, err)
	}
}

// TestOpenRejectsSymlinkJournal is the TD-023 regression for D-001: the
// journal is opened with O_NOFOLLOW, so a symlinked journal path is refused
// instead of being followed.
func TestOpenRejectsSymlinkJournal(t *testing.T) {
	switch runtime.GOOS {
	case "windows", "plan9", "js", "wasip1":
		t.Skip("platform has no O_NOFOLLOW")
	}
	dir := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim.txt")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, FilePath(dir)); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("Open followed a symlinked journal path")
	}
	if raw, err := os.ReadFile(victim); err != nil || string(raw) != "keep" {
		t.Fatalf("symlink target modified: %q err=%v", raw, err)
	}
}

// EOF: "audit_test.go"
