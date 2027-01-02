// File: "ext_index_go_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// goIndexSourceA is the main Go fixture indexed by the reference provider.
const goIndexSourceA = "package main\n\nimport \"fmt\"\n\nconst (\n\tMax = 10\n\tMin = 1\n)\n\nvar Global = []int{1, 2}\n\ntype Config struct {\n\tName string\n}\n\ntype Runner interface {\n\tRun() error\n}\n\nfunc helper(x int) int {\n\treturn x + 1\n}\n\nfunc (c *Config) Name2() string {\n\treturn c.Name\n}\n\nfunc main() {\n\tfmt.Println(helper(1))\n}\n"

// goIndexSourceB renames the helper function across the fixture.
var goIndexSourceB = strings.ReplaceAll(goIndexSourceA, "helper", "helper2")

// indexGoDir returns the repository reference provider directory.
func indexGoDir() string {
	return filepath.Join("..", "..", "extensions", "index-go")
}

// copyIndexGoExtension installs the reference provider into root.
func copyIndexGoExtension(t *testing.T, root string) string {
	t.Helper()
	dst := filepath.Join(root, "index-go")
	copyExtensionDir(t, indexGoDir(), dst)
	return dst
}

// writeGoIndexFixtureFile writes one workspace fixture file and creates parents.
func writeGoIndexFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setupGoIndexFixture prepares the hermetic agent dir, workspace and store.
func setupGoIndexFixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	writeGoIndexFixtureFile(t, ws, "main.go", goIndexSourceA)
	writeGoIndexFixtureFile(t, ws, "pkg/util.go", "package util\n\nfunc Util() {}\n")
	writeGoIndexFixtureFile(t, ws, "pkg/util_test.go", "package util\n\nfunc TestUtil() {}\n")
	writeGoIndexFixtureFile(t, ws, ".env", "SECRET=topsecret\n")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(ws, "main.go"), filepath.Join(ws, "link.go")); err != nil {
			t.Fatal(err)
		}
	}
	return home, ws
}

// loadGoIndexProvider loads one provider directory and requires registration.
func loadGoIndexProvider(t *testing.T, ws, dir string) *extLoadResult {
	t.Helper()
	res, _ := loadIndexTestExtensions(t, ws, dir)
	var ids []string
	if res != nil && res.indexRegistry != nil {
		ids = res.indexRegistry.IDs()
	}
	if res == nil || res.indexRegistry == nil || !res.indexRegistry.HasActive() || len(ids) != 1 || ids[0] != "go" {
		t.Fatalf("go provider not registered: ids=%v warnings=%v", ids, res.warnings)
	}
	return res
}

// runGoIndex runs one facade action that must succeed.
func runGoIndex(t *testing.T, res *extLoadResult, req idxsvc.Request) idxsvc.Result {
	t.Helper()
	out, err := res.indexRegistry.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("idx %s %q: %v (providers=%+v)", req.Action, req.Query, err, out.Providers)
	}
	return out
}

// goIndexSummary decodes the build, check or stats JSON summary.
func goIndexSummary(t *testing.T, out idxsvc.Result) idxsvc.BuildSummary {
	t.Helper()
	var summary idxsvc.BuildSummary
	if err := json.Unmarshal(out.JSON, &summary); err != nil {
		t.Fatalf("summary json %s: %v", out.JSON, err)
	}
	return summary
}

// goIndexAssertNoLeak checks secret and symlink names in one result.
func goIndexAssertNoLeak(t *testing.T, label string, out idxsvc.Result) {
	t.Helper()
	blob := string(out.JSON) + "\n" + out.Text
	for _, rec := range out.Records {
		blob += "\n" + rec.Path + "\n" + rec.Name
	}
	for _, bad := range []string{".env", "topsecret", "link.go"} {
		if strings.Contains(blob, bad) {
			t.Fatalf("%s leaked %q", label, bad)
		}
	}
}

// goIndexHasRecord reports whether one record matches path, name and kind.
func goIndexHasRecord(records []idxsvc.Record, path, name, kind string) bool {
	for _, rec := range records {
		if rec.Path == path && rec.Name == name && (kind == "" || rec.Kind == kind) {
			return true
		}
	}
	return false
}

// goIndexFindRecord returns the first record matching path, name and kind.
func goIndexFindRecord(records []idxsvc.Record, path, name, kind string) *idxsvc.Record {
	for i := range records {
		rec := records[i]
		if rec.Path == path && rec.Name == name && (kind == "" || rec.Kind == kind) {
			return &records[i]
		}
	}
	return nil
}

// TestExtIndexGoColdStatusDoesNotPublishStore checks cold status before a
// build that reuses the provider's cached Lua DB table in the same runtime.
func TestExtIndexGoColdStatusDoesNotPublishStore(t *testing.T) {
	for _, action := range []string{"check", "stats"} {
		t.Run(action, func(t *testing.T) {
			home, ws := setupGoIndexFixture(t)
			dir := copyIndexGoExtension(t, filepath.Join(home, "ext"))
			res := loadGoIndexProvider(t, ws, dir)
			before := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: action}))
			if before.Stale != (action == "check") || before.Files != 0 || before.Records != 0 || before.DBBytes != 0 ||
				len(before.Providers) != 1 || before.Providers[0].State != "missing" {
				t.Fatalf("cold %s = %+v, want missing with zero counters", action, before)
			}
			if _, err := os.Lstat(filepath.Join(home, "idxstore")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("cold %s created or could not inspect the store: %v", action, err)
			}

			build := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: "build"}))
			if build.Files == 0 || build.Records == 0 || build.DBBytes == 0 {
				t.Fatalf("build after cold %s = %+v, want published records", action, build)
			}
			fresh := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: action}))
			if fresh.Stale || fresh.Files != build.Files || fresh.Records != build.Records ||
				len(fresh.Providers) != 1 || fresh.Providers[0].State != "fresh" {
				t.Fatalf("%s after build = %+v, want fresh published records", action, fresh)
			}
		})
	}
}

// TestExtIndexGoBuildQueryAndFreshness runs the reference provider end to end
// through the index facade: build, structured queries, freshness checks,
// incremental update, deletion and rename.
func TestExtIndexGoBuildQueryAndFreshness(t *testing.T) {
	home, ws := setupGoIndexFixture(t)
	dir := copyIndexGoExtension(t, filepath.Join(home, "ext"))
	res := loadGoIndexProvider(t, ws, dir)

	before := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: "check"}))
	if !before.Stale || before.Files != 0 || before.Records != 0 ||
		len(before.Providers) != 1 || before.Providers[0].State != "missing" {
		t.Fatalf("check before build = %+v, want stale missing with zero counters", before)
	}

	buildOut := runGoIndex(t, res, idxsvc.Request{Action: "build"})
	build := goIndexSummary(t, buildOut)
	if build.Files < 3 || build.Records < 8 || build.DBBytes <= 0 {
		t.Fatalf("build summary = %+v, want files>=3 records>=8 db-bytes>0", build)
	}
	if buildOut.Partial || len(buildOut.Providers) != 1 || buildOut.Providers[0].ID != "go" ||
		buildOut.Providers[0].Status != idxsvc.StatusComplete {
		t.Fatalf("build providers = %+v partial=%t", buildOut.Providers, buildOut.Partial)
	}
	goIndexAssertNoLeak(t, "build", buildOut)

	sym := runGoIndex(t, res, idxsvc.Request{Action: "sym", Query: "Config", Limit: 50})
	goIndexAssertNoLeak(t, "sym Config", sym)
	config := goIndexFindRecord(sym.Records, "main.go", "Config", "type")
	if config == nil || config.Start != 12 || config.End != 14 {
		t.Fatalf("sym Config = %+v, want main.go:12-14 type record", sym.Records)
	}
	for _, rec := range sym.Records {
		if rec.Provider != "go" || rec.Start < 1 || rec.End < rec.Start ||
			rec.Status != idxsvc.StatusComplete || rec.Language != "go" {
			t.Fatalf("sym record = %+v", rec)
		}
	}

	helper := runGoIndex(t, res, idxsvc.Request{Action: "sym", Query: "helper", Limit: 50})
	goIndexAssertNoLeak(t, "sym helper", helper)
	helperRec := goIndexFindRecord(helper.Records, "main.go", "helper", "func")
	if helperRec == nil || helperRec.Start != 20 || helperRec.End != 22 {
		t.Fatalf("sym helper = %+v, want main.go:20-22 func", helper.Records)
	}

	name2 := runGoIndex(t, res, idxsvc.Request{Action: "sym", Query: "Name2", Limit: 50})
	goIndexAssertNoLeak(t, "sym Name2", name2)
	if rec := goIndexFindRecord(name2.Records, "main.go", "Name2", "method"); rec == nil || rec.Start != 24 || rec.End != 26 {
		t.Fatalf("sym Name2 = %+v, want main.go:24-26 method", name2.Records)
	}

	search := runGoIndex(t, res, idxsvc.Request{Action: "search", Query: "Util", Limit: 50})
	goIndexAssertNoLeak(t, "search", search)
	if !goIndexHasRecord(search.Records, "pkg/util.go", "Util", "func") {
		t.Fatalf("search Util = %+v", search.Records)
	}

	fileOut := runGoIndex(t, res, idxsvc.Request{Action: "file", Path: "pkg/util.go"})
	goIndexAssertNoLeak(t, "file", fileOut)
	if !goIndexHasRecord(fileOut.Records, "pkg/util.go", "Util", "func") {
		t.Fatalf("file pkg/util.go = %+v", fileOut.Records)
	}
	for _, rec := range fileOut.Records {
		if rec.Path != "pkg/util.go" {
			t.Fatalf("file pkg/util.go returned foreign path: %+v", rec)
		}
	}

	mapOut := runGoIndex(t, res, idxsvc.Request{Action: "map", Limit: 50})
	goIndexAssertNoLeak(t, "map", mapOut)
	root := goIndexFindRecord(mapOut.Records, ".", "main", "package")
	if root == nil || root.Start != 0 || root.End != 0 {
		t.Fatalf("map root package = %+v, want . main package record", mapOut.Records)
	}
	sub := goIndexFindRecord(mapOut.Records, "pkg", "util", "package")
	if sub == nil || sub.Start != 0 || sub.End != 0 {
		t.Fatalf("map sub package = %+v, want pkg util package record", mapOut.Records)
	}

	refs := runGoIndex(t, res, idxsvc.Request{Action: "refs", Query: "helper", Limit: 50})
	goIndexAssertNoLeak(t, "refs", refs)
	if refs.Partial {
		t.Fatalf("refs helper partial: %+v", refs.Providers)
	}
	foundRef := false
	for _, rec := range refs.Records {
		if rec.Kind != "ref" || rec.Name != "helper" || rec.Line < 1 ||
			rec.Start != rec.Line || rec.End != rec.Line {
			t.Fatalf("refs record = %+v", rec)
		}
		if rec.Path == "main.go" && rec.Line == 29 {
			foundRef = true
		}
	}
	if !foundRef {
		t.Fatalf("refs helper missing main.go:29: %+v", refs.Records)
	}

	stats := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: "stats"}))
	if stats.Action != "stats" || stats.Files != build.Files || stats.Records != build.Records ||
		stats.DBBytes <= 0 || stats.Contract != 1 || stats.Stale {
		t.Fatalf("stats = %+v, build = %+v", stats, build)
	}

	check := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: "check"}))
	if check.Stale || check.Files != build.Files || check.Providers[0].State != "fresh" {
		t.Fatalf("check after build = %+v", check)
	}

	// A same-size edit with a restored modification time differs only by its
	// digest: check must report staleness.
	mainFile := filepath.Join(ws, "main.go")
	info, err := os.Stat(mainFile)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(goIndexSourceA, "x + 1", "x + 2", 1)
	if len(edited) != len(goIndexSourceA) {
		t.Fatal("fixture edit must keep the byte length")
	}
	writeGoIndexFixtureFile(t, ws, "main.go", edited)
	if err := os.Chtimes(mainFile, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	stale := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: "check"}))
	if !stale.Stale || stale.Providers[0].State != "stale" {
		t.Fatalf("check after edit = %+v, want stale", stale)
	}

	// The next query rebuilds the changed file automatically.
	writeGoIndexFixtureFile(t, ws, "main.go", goIndexSourceB)
	symNew := runGoIndex(t, res, idxsvc.Request{Action: "sym", Query: "helper2", Limit: 50})
	if !goIndexHasRecord(symNew.Records, "main.go", "helper2", "func") {
		t.Fatalf("auto rebuild missing helper2: %+v", symNew.Records)
	}
	for _, rec := range symNew.Records {
		if rec.Name == "helper" {
			t.Fatalf("stale helper record returned after edit: %+v", symNew.Records)
		}
	}
	if fresh := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: "check"})); fresh.Stale {
		t.Fatalf("check after auto rebuild = %+v, want fresh", fresh)
	}

	// Adding a file makes it searchable.
	writeGoIndexFixtureFile(t, ws, "pkg/extra.go", "package util\n\nfunc Added() {}\n")
	added := runGoIndex(t, res, idxsvc.Request{Action: "search", Query: "Added", Limit: 20})
	if !goIndexHasRecord(added.Records, "pkg/extra.go", "Added", "func") {
		t.Fatalf("new file missing from search: %+v", added.Records)
	}

	// Deleting it removes every record.
	if err := os.Remove(filepath.Join(ws, "pkg/extra.go")); err != nil {
		t.Fatal(err)
	}
	gone := runGoIndex(t, res, idxsvc.Request{Action: "sym", Query: "Added", Limit: 20})
	if len(gone.Records) != 0 {
		t.Fatalf("deleted file still indexed: %+v", gone.Records)
	}

	// Renaming a file drops the old path and indexes the new one.
	if err := os.Rename(filepath.Join(ws, "pkg/util_test.go"), filepath.Join(ws, "pkg/util_more_test.go")); err != nil {
		t.Fatal(err)
	}
	symRenamed := runGoIndex(t, res, idxsvc.Request{Action: "sym", Query: "TestUtil", Limit: 50})
	if goIndexHasRecord(symRenamed.Records, "pkg/util_test.go", "TestUtil", "") {
		t.Fatalf("renamed file old path still indexed: %+v", symRenamed.Records)
	}
	if !goIndexHasRecord(symRenamed.Records, "pkg/util_more_test.go", "TestUtil", "func") {
		t.Fatalf("renamed file new path missing: %+v", symRenamed.Records)
	}
	if final := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: "check"})); final.Stale {
		t.Fatalf("check after rename = %+v, want fresh", final)
	}
}

// TestExtIndexGoExport checks the export snapshot of the reference Go
// provider: limit truncation and the complete ordered record list.
func TestExtIndexGoExport(t *testing.T) {
	home, ws := setupGoIndexFixture(t)
	dir := copyIndexGoExtension(t, filepath.Join(home, "ext"))
	res := loadGoIndexProvider(t, ws, dir)

	build := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: "build"}))

	limited := runGoIndex(t, res, idxsvc.Request{Action: "export", Limit: 1})
	goIndexAssertNoLeak(t, "export limit", limited)
	if !limited.Truncated || limited.Partial || len(limited.Records) != 1 {
		t.Fatalf("export limit=1: partial=%t truncated=%t records=%d",
			limited.Partial, limited.Truncated, len(limited.Records))
	}
	if !strings.Contains(string(limited.JSON), `"truncated":true`) ||
		!strings.Contains(string(limited.JSON), `"schema-version":1`) ||
		!strings.Contains(string(limited.JSON), `"items"`) {
		t.Fatalf("export limit=1 json = %s", limited.JSON)
	}

	full := runGoIndex(t, res, idxsvc.Request{Action: "export", Limit: 100})
	goIndexAssertNoLeak(t, "export full", full)
	if full.Truncated || full.Partial || len(full.Records) != build.Records {
		t.Fatalf("export limit=100: partial=%t truncated=%t records=%d build=%d",
			full.Partial, full.Truncated, len(full.Records), build.Records)
	}
	for i := 1; i < len(full.Records); i++ {
		prev, cur := full.Records[i-1], full.Records[i]
		if prev.Path > cur.Path || (prev.Path == cur.Path && prev.Start > cur.Start) {
			t.Fatalf("export records not ordered at %d: %+v then %+v", i, prev, cur)
		}
	}
	if !goIndexHasRecord(full.Records, "main.go", "helper", "func") {
		t.Fatalf("export missing main.go helper: %+v", full.Records)
	}
	if strings.Contains(string(full.JSON), `"truncated":true`) {
		t.Fatalf("export limit=100 unexpectedly truncated: %s", full.JSON)
	}
}

// TestExtIndexGoPartial checks incomplete input is surfaced as partial: the
// build reports it, structural queries fail closed and refs stays usable.
func TestExtIndexGoPartial(t *testing.T) {
	home, ws := setupGoIndexFixture(t)
	dir := copyIndexGoExtension(t, filepath.Join(home, "ext"))
	res := loadGoIndexProvider(t, ws, dir)

	writeGoIndexFixtureFile(t, ws, "broken.go", "package main\n\nfunc broken() {\n")
	buildOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("build err = %v, want ErrPartial", err)
	}
	summary := goIndexSummary(t, buildOut)
	if !buildOut.Partial || len(summary.Providers) != 1 || summary.Providers[0].Status != idxsvc.StatusPartial {
		t.Fatalf("build summary = %+v partial=%t", summary, buildOut.Partial)
	}
	if _, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "sym", Query: "broken"}); !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("sym err = %v, want ErrPartial", err)
	}
	refsOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "refs", Query: "broken", Limit: 20})
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	if !refsOut.Partial || len(refsOut.Providers) != 1 || refsOut.Providers[0].Status != idxsvc.StatusPartial {
		t.Fatalf("refs providers = %+v partial=%t", refsOut.Providers, refsOut.Partial)
	}
	if !goIndexHasRecord(refsOut.Records, "broken.go", "broken", "ref") {
		t.Fatalf("refs records = %+v", refsOut.Records)
	}
	for _, rec := range refsOut.Records {
		if rec.Path == "broken.go" && rec.Line != 3 {
			t.Fatalf("broken ref line = %+v, want 3", rec)
		}
	}

	writeGoIndexFixtureFile(t, ws, "broken.go", "package main\n\nfunc broken() {}\n")
	fixedOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if err != nil {
		t.Fatalf("build after fix: %v", err)
	}
	fixed := goIndexSummary(t, fixedOut)
	if fixedOut.Partial || fixed.Providers[0].Status != idxsvc.StatusComplete || fixed.Partial {
		t.Fatalf("fixed build = %+v partial=%t", fixed.Providers, fixedOut.Partial)
	}
	symFixed := runGoIndex(t, res, idxsvc.Request{Action: "sym", Query: "broken", Limit: 20})
	if !goIndexHasRecord(symFixed.Records, "broken.go", "broken", "func") {
		t.Fatalf("sym after fix = %+v", symFixed.Records)
	}
	if check := goIndexSummary(t, runGoIndex(t, res, idxsvc.Request{Action: "check"})); check.Stale {
		t.Fatalf("check after fix = %+v, want fresh", check)
	}
}

// EOF: "ext_index_go_test.go"
