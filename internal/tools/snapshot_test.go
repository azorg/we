// File: "snapshot_test.go"

package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func writeToolFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func checkToolFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("read %s = %q, %v; want %q", path, got, err, want)
	}
}

func TestSnapshotsRestoreWritesAndEdits(t *testing.T) {
	work, dir := t.TempDir(), t.TempDir()
	ctx := WithLimits(context.Background(), Limits{SnapshotDir: dir})
	reg := NewDefaultBuiltins()
	rel := filepath.Join("notes", "draft.txt")
	path := filepath.Join(work, rel)
	for _, tc := range []struct{ tool, input, output, content string }{
		{"write", `{"path":"notes/draft.txt","content":"original"}`, "wrote 8 bytes to notes/draft.txt", "original"},
		{"edit", `{"path":"notes/draft.txt","old":"original","new":"revised"}`, "edited notes/draft.txt (1 replacement(s))", "revised"},
	} {
		checkBuiltinResult(t, reg, ctx, work, tc.tool, tc.input, Result{Output: tc.output})
		checkToolFile(t, path, tc.content)
	}

	writeToolFixture(t, filepath.Join(dir, "unrelated.txt"), "unrelated")
	for name, content := range map[string]string{"malformed": "{", "no-id": "{}", "missing": ""} {
		subdir := filepath.Join(dir, name)
		if err := os.Mkdir(subdir, 0o700); err != nil {
			t.Fatal(err)
		}
		if content != "" {
			writeToolFixture(t, filepath.Join(subdir, "meta.json"), content)
		}
	}

	snapshots, err := ListSnapshots(dir)
	if err != nil || len(snapshots) != 2 {
		t.Fatalf("snapshots = %+v, %v; want two entries", snapshots, err)
	}
	for i, m := range snapshots {
		if m.Path != path || m.Rel != rel || m.Existed != (i == 0) || m.ID == "" {
			t.Errorf("snapshot %d has unexpected metadata: %+v", i, m)
		}
		if _, err := time.Parse(time.RFC3339Nano, m.Time); err != nil {
			t.Errorf("snapshot %q timestamp: %v", m.ID, err)
		}
	}
	if snapshots[0].ID == snapshots[1].ID || snapshots[0].Time < snapshots[1].Time {
		t.Fatalf("snapshots not unique and newest-first: %+v", snapshots)
	}
	if err := os.RemoveAll(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	for i, m := range []SnapshotMeta{snapshots[0], snapshots[1], snapshots[1]} {
		got, err := RestoreSnapshot(dir, m.ID)
		if got != m || err != nil {
			t.Fatalf("restore %q = %+v, %v; want %+v", m.ID, got, err, m)
		}
		if i == 0 {
			checkToolFile(t, path, "original")
		} else if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("new file still present after restore: %v", err)
		}
		if _, err := os.Stat(path + ".restore.tmp"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("restore temporary file left behind: %v", err)
		}
	}
	if got, err := ListSnapshots(dir); !reflect.DeepEqual(got, snapshots) || err != nil {
		t.Errorf("listing after restore = %+v, %v; want %+v", got, err, snapshots)
	}
}

func TestSnapshotErrors(t *testing.T) {
	work, dir := t.TempDir(), t.TempDir()
	target := filepath.Join(work, "notes.txt")
	writeToolFixture(t, target, "before")
	for _, tc := range []struct {
		name, dir string
		wantErr   bool
	}{
		{"unconfigured", "", false},
		{"missing", filepath.Join(dir, "missing"), false},
		{"not a directory", target, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ListSnapshots(tc.dir)
			if got != nil || (err != nil) != tc.wantErr {
				t.Errorf("list = %+v, %v; want nil, error=%v", got, err, tc.wantErr)
			}
		})
	}
	if id, err := snapshotBeforeWrite(work, work, dir); id != "" || err == nil {
		t.Errorf("snapshot directory as file = %q, %v", id, err)
	}
	for _, tc := range []struct{ name, dir, id, wantErr string }{
		{"unconfigured", "", "item", "snapshots directory is not configured"},
		{"empty ID", dir, "", "invalid snapshot id"},
		{"missing ID", dir, "missing", "snapshot missing:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RestoreSnapshot(tc.dir, tc.id)
			if got != (SnapshotMeta{}) || err == nil || !strings.HasPrefix(err.Error(), tc.wantErr) {
				t.Errorf("restore = %+v, %v; want empty metadata and %q", got, err, tc.wantErr)
			}
			if tc.name == "missing ID" && !errors.Is(err, os.ErrNotExist) {
				t.Errorf("restore did not retain missing-file cause: %v", err)
			}
		})
	}
	id, err := snapshotBeforeWrite(target, work, dir)
	if err != nil || id == "" {
		t.Fatalf("snapshot = %q, %v", id, err)
	}
	snapshots, err := ListSnapshots(dir)
	if err != nil || len(snapshots) != 1 || snapshots[0].ID != id {
		t.Fatalf("list = %+v, %v; want snapshot %q", snapshots, err, id)
	}
	sdir := filepath.Join(dir, id)
	if err := os.Remove(filepath.Join(sdir, "content")); err != nil {
		t.Fatal(err)
	}
	if got, err := RestoreSnapshot(dir, id); got != snapshots[0] || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("restore without content = %+v, %v", got, err)
	}
	writeToolFixture(t, filepath.Join(sdir, "meta.json"), "{")
	if got, err := RestoreSnapshot(dir, id); got != (SnapshotMeta{}) || err == nil || err.Error() != "unexpected end of JSON input" {
		t.Errorf("restore with malformed metadata = %+v, %v", got, err)
	}
	checkToolFile(t, target, "before")
}

// EOF: "snapshot_test.go"
