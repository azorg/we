// File: "boundary_test.go"

package audit

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDefaultJournalPathPrecedence(t *testing.T) {
	home := t.TempDir()
	agent := filepath.Join(home, "agent")
	override := filepath.Join(home, "journal")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, tc := range []struct {
		name, auditDir, agentDir, want string
	}{
		{"explicit audit directory", " " + override + " ", agent, override},
		{"agent directory", "\t", " " + agent + " ", filepath.Join(agent, "audit")},
		{"home directory", "", "\t", filepath.Join(home, ".we", "audit")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WE_AUDIT_DIR", tc.auditDir)
			t.Setenv("WE_AGENT_DIR", tc.agentDir)
			if got := DefaultDir(); got != tc.want {
				t.Errorf("DefaultDir = %q, want %q", got, tc.want)
			}
			if got, want := FilePath(" \t"), filepath.Join(tc.want, "audit.jsonl"); got != want {
				t.Errorf("FilePath = %q, want %q", got, want)
			}
		})
	}
}

func TestRecorderLifecycleAndMissingJournal(t *testing.T) {
	dir := t.TempDir()
	if got, err := Read(dir); got != nil || err != nil {
		t.Fatalf("Read before Open = (%+v, %v), want (nil, nil)", got, err)
	}
	var absent *Recorder
	if path := absent.Path(); path != "" {
		t.Errorf("nil Recorder.Path = %q, want empty", path)
	}
	if err := absent.Record(Entry{}); err != nil {
		t.Errorf("nil Recorder.Record = %v, want nil", err)
	}
	if err := absent.Close(); err != nil {
		t.Errorf("nil Recorder.Close = %v, want nil", err)
	}

	rec, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rec.Close(); err != nil {
			t.Errorf("cleanup Close = %v", err)
		}
	})
	if got, want := rec.Path(), filepath.Join(dir, "audit.jsonl"); got != want {
		t.Errorf("Recorder.Path = %q, want %q", got, want)
	}
	entry := Entry{Time: "2026-01-01T00:00:00Z", Kind: "tool_call", Tool: "read", Decision: "ok"}
	if err := rec.Record(entry); err != nil {
		t.Fatal(err)
	}
	if err := rec.Close(); err != nil {
		t.Fatal(err)
	}
	if err := rec.Close(); err != nil {
		t.Errorf("repeated Close = %v, want nil", err)
	}
	if err := rec.Record(Entry{Kind: "config", Decision: "info"}); err == nil || err.Error() != "audit: recorder is closed" {
		t.Errorf("Record after Close = %v, want closed recorder error", err)
	}
	if got, err := Read(dir); err != nil || !slices.Equal(got, []Entry{entry}) {
		t.Errorf("Read after Close = (%+v, %v), want ([%+v], nil)", got, err, entry)
	}
}

func TestReadJournalSkipsMalformedLinesAndReturnsPartialResults(t *testing.T) {
	dir := t.TempDir()
	const data = "  \nnot JSON\n{\"time\":\"2026-01-01T00:00:00Z\",\"kind\":\"tool_call\",\"decision\":\"deny\"}\n"
	want := []Entry{{Time: "2026-01-01T00:00:00Z", Kind: "tool_call", Decision: "deny"}}
	path := filepath.Join(dir, "audit.jsonl")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Read(dir); err != nil || !slices.Equal(got, want) {
		t.Errorf("Read with malformed lines = (%+v, %v), want (%+v, nil)", got, err, want)
	}
	if err := os.WriteFile(path, []byte(data+strings.Repeat("x", scanMaxBuffer+1)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Read(dir); !errors.Is(err, bufio.ErrTooLong) || !slices.Equal(got, want) {
		t.Errorf("Read with oversized line = (%+v, %v), want (%+v, token too long error)", got, err, want)
	}
}

// EOF: "boundary_test.go"
