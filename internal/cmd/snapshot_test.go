// File: "snapshot_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/tools"
)

func TestSnapshotCLIListAndRestore(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	target := filepath.Join(ws, "note.txt")
	if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewBuiltins()
	ctx := tools.WithLimits(context.Background(), tools.Limits{SnapshotDir: filepath.Join(agent, "snapshots")})
	res, err := reg.ExecuteWithPolicy(ctx, ws, "write", json.RawMessage(`{"path":"note.txt","content":"changed"}`), tools.AllowAllPolicy())
	if err != nil || res.IsError {
		t.Fatalf("write: %+v err=%v", res, err)
	}
	if data, _ := os.ReadFile(target); string(data) != "changed" {
		t.Fatalf("target after write = %q", data)
	}
	code, out, errOut := runMainWithIO(t, "", "snapshot", "list", "--json")
	if code != 0 || !strings.Contains(out, `"existed": true`) {
		t.Fatalf("snapshot list: code=%d out=%q err=%q", code, out, errOut)
	}
	entries, err := tools.ListSnapshots(filepath.Join(agent, "snapshots"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %+v err=%v", entries, err)
	}
	code, out, errOut = runMainWithIO(t, "", "snapshot", "restore", entries[0].ID)
	if code != 0 || !strings.Contains(out, "restored:") {
		t.Fatalf("snapshot restore: code=%d out=%q err=%q", code, out, errOut)
	}
	if data, _ := os.ReadFile(target); string(data) != "original" {
		t.Fatalf("target after restore = %q", data)
	}
	// Creating a new file records an empty snapshot; restore removes it.
	res, err = reg.ExecuteWithPolicy(ctx, ws, "write", json.RawMessage(`{"path":"new.txt","content":"new"}`), tools.AllowAllPolicy())
	if err != nil || res.IsError {
		t.Fatalf("write new: %+v err=%v", res, err)
	}
	entries, _ = tools.ListSnapshots(filepath.Join(agent, "snapshots"))
	if len(entries) < 2 {
		t.Fatalf("new-file snapshot missing: %+v", entries)
	}
	var created tools.SnapshotMeta
	for _, e := range entries {
		if !e.Existed {
			created = e
		}
	}
	if created.ID == "" {
		t.Fatalf("no created snapshot: %+v", entries)
	}
	if code, _, errOut := runMainWithIO(t, "", "snapshot", "restore", created.ID); code != 0 {
		t.Fatalf("restore created: %s", errOut)
	}
	if _, err := os.Stat(filepath.Join(ws, "new.txt")); !os.IsNotExist(err) {
		t.Errorf("created file still exists after restore: %v", err)
	}
}

// EOF: "snapshot_test.go"
