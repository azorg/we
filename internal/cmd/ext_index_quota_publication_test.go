// File: "ext_index_quota_publication_test.go"

package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxstore"
	"github.com/azorg/we/internal/idxsvc"
)

// TestExtIndexQuotaPreservesPublishedSnapshot checks failures in the first and
// later former file batches, and a failure at commit rather than during SQL.
func TestExtIndexQuotaPreservesPublishedSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name   string
		prefix int
		commit bool
	}{
		{name: "first-batch"},
		{name: "later-batch", prefix: 40},
		{name: "commit-reservation", commit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, ws := t.TempDir(), t.TempDir()
			t.Setenv("WE_AGENT_DIR", home)
			t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
			t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
			t.Setenv("WEIDX_QUOTA_MB", "1")
			store, err := idxstore.New(idxstore.Options{})
			if err != nil {
				t.Fatal(err)
			}
			dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-go")
			original := "package fixture\nfunc OriginalProbe() {}\n"
			if tc.commit {
				original = quotaGoSource(1350, "A")
			}
			indexLangWriteFile(t, ws, "base.go", original)
			base := filepath.Join(ws, "base.go")
			info, err := os.Stat(base)
			if err != nil {
				t.Fatal(err)
			}
			res := indexLangLoad(t, ws, dir, "go")
			baseline := indexLangSummary(t, indexLangRun(t, res, idxsvc.Request{Action: "build"}))
			want := readQuotaPublicationSnapshot(t, store, ws)
			if baseline.Files != 1 || baseline.Records != len(want[2]) || baseline.Records == 0 {
				t.Fatalf("invalid baseline: %+v", baseline)
			}

			var added []string
			for i := range tc.prefix {
				name := fmt.Sprintf("a%02d.go", i)
				indexLangWriteFile(t, ws, name, fmt.Sprintf("package fixture\nfunc Added%d() {}\n", i))
				added = append(added, name)
			}
			if tc.commit {
				indexLangWriteFile(t, ws, "base.go", quotaGoSource(1350, "B"))
			} else {
				indexLangWriteFile(t, ws, "zz-overflow.go", quotaGoSource(6000, "Z"))
				added = append(added, "zz-overflow.go")
			}
			query := "OriginalProbe"
			if tc.commit {
				query = "Probe00000"
			}
			for _, action := range []string{"build", "sym"} {
				// Use separate provider runtimes as independent CLI invocations do.
				// The store tests cover recovery on the same handle after SQLITE_FULL.
				res = indexLangLoad(t, ws, dir, "go")
				out, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: action, Query: query})
				if err == nil || !strings.Contains(err.Error(), "quota") || len(out.Records) != 0 {
					t.Errorf("%s did not fail closed on quota: err=%v, records=%d", action, err, len(out.Records))
				} else if tc.commit && !strings.Contains(err.Error(), "commit: store quota exceeded: projected size") {
					t.Errorf("%s did not reach commit reservation: %v", action, err)
				}
				got := readQuotaPublicationSnapshot(t, store, ws)
				for i, table := range []string{"meta", "files", "records"} {
					if !reflect.DeepEqual(got[i], want[i]) {
						t.Errorf("%s changed published %s: got %d rows, want unchanged %d rows", action, table, len(got[i]), len(want[i]))
					}
				}
			}
			for _, name := range added {
				if err := os.Remove(filepath.Join(ws, name)); err != nil {
					t.Fatal(err)
				}
			}
			if tc.commit {
				indexLangWriteFile(t, ws, "base.go", original)
				if err := os.Chtimes(base, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			}
			for _, action := range []string{"check", "stats"} {
				got := indexLangSummary(t, indexLangRun(t, res, idxsvc.Request{Action: action}))
				if got.Files != baseline.Files || got.Records != baseline.Records || len(got.Providers) != 1 || got.Providers[0].State != "fresh" {
					t.Errorf("%s after restoring workspace without rebuild: %+v", action, got)
				}
			}
		})
	}
}

// TestExtIndexQuotaPublicationRecoversBuilding verifies legacy recovery and
// that a subsequent unchanged build leaves the published rows untouched.
func TestExtIndexQuotaPublicationRecoversBuilding(t *testing.T) {
	home, ws := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	t.Setenv("WEIDX_QUOTA_MB", "1")
	store, err := idxstore.New(idxstore.Options{})
	if err != nil {
		t.Fatal(err)
	}
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-go")
	indexLangWriteFile(t, ws, "base.go", "package fixture\nfunc OriginalProbe() {}\n")
	res := indexLangLoad(t, ws, dir, "go")
	req := idxsvc.Request{Action: "build"}
	indexLangRun(t, res, req)

	ctx := context.Background()
	db, err := store.Open(ctx, "go", ws)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, _, err := db.Exec(ctx, "UPDATE meta SET value = 'building' WHERE key = 'state'", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Exec(ctx, "UPDATE records SET name = 'InterruptedProbe'", nil); err != nil {
		t.Fatal(err)
	}
	sum := indexLangSummary(t, indexLangRun(t, res, req))
	if sum.Files != 1 || sum.Records != 1 {
		t.Fatalf("recovered summary = %+v", sum)
	}
	want := readQuotaPublicationSnapshot(t, store, ws)
	if len(want[2]) != 1 || want[2][0]["name"] != "OriginalProbe" {
		t.Fatalf("recovered records = %+v", want[2])
	}
	indexLangRun(t, res, req)
	if got := readQuotaPublicationSnapshot(t, store, ws); !reflect.DeepEqual(got, want) {
		t.Errorf("unchanged build rewrote published rows")
	}
}

// quotaGoSource makes the database grow using long, distinct symbol names.
func quotaGoSource(n int, letter string) string {
	var src strings.Builder
	src.WriteString("package fixture\n")
	pad := strings.Repeat(letter, 180)
	for i := range n {
		fmt.Fprintf(&src, "func Probe%05d_%s() {}\n", i, pad)
	}
	return src.String()
}

// readQuotaPublicationSnapshot reopens the database and reads every published row.
func readQuotaPublicationSnapshot(t *testing.T, store *idxstore.Store, root string) [3][]map[string]any {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, "go", root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	var snapshot [3][]map[string]any
	for i, query := range []string{"SELECT * FROM meta ORDER BY key", "SELECT * FROM files ORDER BY path", "SELECT * FROM records ORDER BY id"} {
		rows, err := db.Query(ctx, query, nil, 10000)
		if err != nil {
			t.Fatal(err)
		}
		snapshot[i] = rows
	}
	return snapshot
}

// EOF: "ext_index_quota_publication_test.go"
