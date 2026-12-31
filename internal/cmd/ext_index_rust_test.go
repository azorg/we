// File: "ext_index_rust_test.go"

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

// rustSourceA is the main Rust fixture indexed by the reference provider.
const rustSourceA = "pub fn helper(x: i32) -> i32 { x + 1 }\npub struct Probe { pub v: i32 }\nimpl Probe { pub fn run(&self) {} }\npub enum Mode { A, B }\npub trait Runner { fn run(&self); }\n"

// rustSourceB renames the struct while keeping the rest of the fixture.
const rustSourceB = "pub fn helper(x: i32) -> i32 { x + 1 }\npub struct Probe2 { pub v: i32 }\nimpl Probe2 { pub fn run(&self) {} }\npub enum Mode { A, B }\npub trait Runner { fn run(&self); }\n"

// rustPartialSource is a truncated constant the analyzer marks partial.
const rustPartialSource = "fn kept() {}\nconst VALUE: i32 ="

// indexRustDir returns the repository reference provider directory.
func indexRustDir() string {
	return filepath.Join("..", "..", "extensions", "index-rust")
}

// copyIndexRustExtension installs the reference provider into root.
func copyIndexRustExtension(t *testing.T, root string) string {
	t.Helper()
	dst := filepath.Join(root, "index-rust")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"manifest.yaml", "main.lua"} {
		data, err := os.ReadFile(filepath.Join(indexRustDir(), name))
		if err != nil {
			t.Fatalf("read extension %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// writeRustFixtureFile writes one workspace fixture file and creates parents.
func writeRustFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setupRustFixture prepares the hermetic agent dir, workspace and store.
func setupRustFixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	writeRustFixtureFile(t, ws, "src/lib.rs", rustSourceA)
	writeRustFixtureFile(t, ws, "src/more.rs", "pub mod inner { pub fn Probe() {} }\n")
	writeRustFixtureFile(t, ws, ".env", "SECRET=topsecret\n")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(ws, "src/lib.rs"), filepath.Join(ws, "link.rs")); err != nil {
			t.Fatal(err)
		}
	}
	return home, ws
}

// loadRustProvider loads one provider directory and requires registration.
func loadRustProvider(t *testing.T, ws, dir string) *extLoadResult {
	t.Helper()
	res, _ := loadIndexTestExtensions(t, ws, dir)
	var ids []string
	if res != nil && res.indexRegistry != nil {
		ids = res.indexRegistry.IDs()
	}
	if res == nil || res.indexRegistry == nil || !res.indexRegistry.HasActive() || len(ids) != 1 || ids[0] != "rust" {
		t.Fatalf("rust provider not registered: ids=%v warnings=%v", ids, res.warnings)
	}
	return res
}

// runRustIndex runs one facade action that must succeed.
func runRustIndex(t *testing.T, res *extLoadResult, req idxsvc.Request) idxsvc.Result {
	t.Helper()
	out, err := res.indexRegistry.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("idx %s %q: %v (providers=%+v)", req.Action, req.Query, err, out.Providers)
	}
	return out
}

// rustSummary decodes the build, check or stats JSON summary.
func rustSummary(t *testing.T, out idxsvc.Result) idxsvc.BuildSummary {
	t.Helper()
	var summary idxsvc.BuildSummary
	if err := json.Unmarshal(out.JSON, &summary); err != nil {
		t.Fatalf("summary json %s: %v", out.JSON, err)
	}
	return summary
}

// rustAssertNoLeak checks secret and symlink names in one result.
func rustAssertNoLeak(t *testing.T, label string, out idxsvc.Result) {
	t.Helper()
	blob := string(out.JSON) + "\n" + out.Text
	for _, rec := range out.Records {
		blob += "\n" + rec.Path + "\n" + rec.Name
	}
	for _, bad := range []string{".env", "topsecret", "link.rs"} {
		if strings.Contains(blob, bad) {
			t.Fatalf("%s leaked %q", label, bad)
		}
	}
}

// rustHasRecord reports whether one record matches path, name and kind.
func rustHasRecord(records []idxsvc.Record, path, name, kind string) bool {
	for _, rec := range records {
		if rec.Path == path && rec.Name == name && (kind == "" || rec.Kind == kind) {
			return true
		}
	}
	return false
}

// TestExtIndexRustBuildQueryAndFreshness runs the reference provider end to
// end through the index facade: build, structured queries, freshness checks,
// incremental update, deletion and rename.
func TestExtIndexRustBuildQueryAndFreshness(t *testing.T) {
	home, ws := setupRustFixture(t)
	dir := copyIndexRustExtension(t, filepath.Join(home, "ext"))
	res := loadRustProvider(t, ws, dir)

	before := rustSummary(t, runRustIndex(t, res, idxsvc.Request{Action: "check"}))
	if !before.Stale || before.Files != 0 || before.Records != 0 ||
		len(before.Providers) != 1 || before.Providers[0].State != "missing" {
		t.Fatalf("check before build = %+v, want stale missing with zero counters", before)
	}

	buildOut := runRustIndex(t, res, idxsvc.Request{Action: "build"})
	build := rustSummary(t, buildOut)
	if build.Files < 2 || build.Records < 5 || build.DBBytes <= 0 {
		t.Fatalf("build summary = %+v, want files>=2 records>=5 db-bytes>0", build)
	}
	if buildOut.Partial || len(buildOut.Providers) != 1 || buildOut.Providers[0].ID != "rust" ||
		buildOut.Providers[0].Status != idxsvc.StatusComplete {
		t.Fatalf("build providers = %+v partial=%t", buildOut.Providers, buildOut.Partial)
	}
	rustAssertNoLeak(t, "build", buildOut)

	sym := runRustIndex(t, res, idxsvc.Request{Action: "sym", Query: "Probe", Limit: 50})
	rustAssertNoLeak(t, "sym", sym)
	for _, want := range []struct{ path, kind string }{
		{"src/lib.rs", "struct"},
		{"src/more.rs", "func"},
	} {
		if !rustHasRecord(sym.Records, want.path, "Probe", want.kind) {
			t.Fatalf("sym Probe missing %s %s: %+v", want.path, want.kind, sym.Records)
		}
	}
	for _, rec := range sym.Records {
		if rec.Provider != "rust" || rec.Start < 1 || rec.End < rec.Start ||
			rec.Status != idxsvc.StatusComplete || rec.Language == "" {
			t.Fatalf("sym record = %+v", rec)
		}
	}

	methods := runRustIndex(t, res, idxsvc.Request{Action: "sym", Query: "run", Limit: 50})
	rustAssertNoLeak(t, "sym run", methods)
	if !rustHasRecord(methods.Records, "src/lib.rs", "run", "method") {
		t.Fatalf("sym run = %+v", methods.Records)
	}

	search := runRustIndex(t, res, idxsvc.Request{Action: "search", Query: "helper", Limit: 50})
	rustAssertNoLeak(t, "search", search)
	if !rustHasRecord(search.Records, "src/lib.rs", "helper", "func") {
		t.Fatalf("search helper = %+v", search.Records)
	}

	fileOut := runRustIndex(t, res, idxsvc.Request{Action: "file", Path: "src/lib.rs"})
	rustAssertNoLeak(t, "file", fileOut)
	if len(fileOut.Records) < 5 {
		t.Fatalf("file src/lib.rs = %+v, want several records", fileOut.Records)
	}
	if !rustHasRecord(fileOut.Records, "src/lib.rs", "Runner", "trait") ||
		!rustHasRecord(fileOut.Records, "src/lib.rs", "Mode", "enum") {
		t.Fatalf("file src/lib.rs missing trait or enum: %+v", fileOut.Records)
	}

	refs := runRustIndex(t, res, idxsvc.Request{Action: "refs", Query: "Probe", Limit: 50})
	rustAssertNoLeak(t, "refs", refs)
	if refs.Partial || len(refs.Records) < 2 {
		t.Fatalf("refs Probe = %+v partial=%t", refs.Records, refs.Partial)
	}
	for _, rec := range refs.Records {
		if rec.Kind != "ref" || rec.Name != "Probe" || rec.Line < 1 ||
			rec.Start != rec.Line || rec.End != rec.Line {
			t.Fatalf("refs record = %+v", rec)
		}
	}

	stats := rustSummary(t, runRustIndex(t, res, idxsvc.Request{Action: "stats"}))
	if stats.Action != "stats" || stats.Files != build.Files || stats.Records != build.Records ||
		stats.DBBytes <= 0 || stats.Contract != 1 || stats.Stale {
		t.Fatalf("stats = %+v, build = %+v", stats, build)
	}

	check := rustSummary(t, runRustIndex(t, res, idxsvc.Request{Action: "check"}))
	if check.Stale || check.Files != build.Files || check.Providers[0].State != "fresh" {
		t.Fatalf("check after build = %+v", check)
	}

	// A same-size edit with a restored modification time differs only by its
	// digest: check must report staleness.
	mainFile := filepath.Join(ws, "src/lib.rs")
	info, err := os.Stat(mainFile)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(rustSourceA, "x + 1", "x + 2", 1)
	if len(edited) != len(rustSourceA) {
		t.Fatal("fixture edit must keep the byte length")
	}
	writeRustFixtureFile(t, ws, "src/lib.rs", edited)
	if err := os.Chtimes(mainFile, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	stale := rustSummary(t, runRustIndex(t, res, idxsvc.Request{Action: "check"}))
	if !stale.Stale || stale.Providers[0].State != "stale" {
		t.Fatalf("check after edit = %+v, want stale", stale)
	}

	// The next query rebuilds the changed file automatically.
	writeRustFixtureFile(t, ws, "src/lib.rs", rustSourceB)
	symOld := runRustIndex(t, res, idxsvc.Request{Action: "sym", Query: "Probe", Limit: 50})
	if rustHasRecord(symOld.Records, "src/lib.rs", "Probe", "") {
		t.Fatalf("stale src/lib.rs record returned after edit: %+v", symOld.Records)
	}
	symNew := runRustIndex(t, res, idxsvc.Request{Action: "sym", Query: "Probe2", Limit: 50})
	if !rustHasRecord(symNew.Records, "src/lib.rs", "Probe2", "struct") {
		t.Fatalf("auto rebuild missing Probe2: %+v", symNew.Records)
	}
	if fresh := rustSummary(t, runRustIndex(t, res, idxsvc.Request{Action: "check"})); fresh.Stale {
		t.Fatalf("check after auto rebuild = %+v, want fresh", fresh)
	}

	// Adding a file makes it searchable.
	writeRustFixtureFile(t, ws, "src/extra.rs", "pub fn added() {}\n")
	added := runRustIndex(t, res, idxsvc.Request{Action: "search", Query: "added", Limit: 20})
	if !rustHasRecord(added.Records, "src/extra.rs", "added", "func") {
		t.Fatalf("new file missing from search: %+v", added.Records)
	}

	// Deleting it removes every record.
	if err := os.Remove(filepath.Join(ws, "src/extra.rs")); err != nil {
		t.Fatal(err)
	}
	gone := runRustIndex(t, res, idxsvc.Request{Action: "sym", Query: "added", Limit: 20})
	if len(gone.Records) != 0 {
		t.Fatalf("deleted file still indexed: %+v", gone.Records)
	}

	// Renaming a file drops the old path and indexes the new one.
	if err := os.Rename(filepath.Join(ws, "src/more.rs"), filepath.Join(ws, "src/renamed.rs")); err != nil {
		t.Fatal(err)
	}
	symRenamed := runRustIndex(t, res, idxsvc.Request{Action: "sym", Query: "inner", Limit: 50})
	if rustHasRecord(symRenamed.Records, "src/more.rs", "inner", "") {
		t.Fatalf("renamed file old path still indexed: %+v", symRenamed.Records)
	}
	if !rustHasRecord(symRenamed.Records, "src/renamed.rs", "inner", "module") {
		t.Fatalf("renamed file new path missing: %+v", symRenamed.Records)
	}
	if final := rustSummary(t, runRustIndex(t, res, idxsvc.Request{Action: "check"})); final.Stale {
		t.Fatalf("check after rename = %+v, want fresh", final)
	}
}

// TestExtIndexRustPartial checks incomplete input is surfaced as partial:
// the build reports it, structural queries fail closed and refs stays usable.
func TestExtIndexRustPartial(t *testing.T) {
	home, ws := setupRustFixture(t)
	dir := copyIndexRustExtension(t, filepath.Join(home, "ext"))
	res := loadRustProvider(t, ws, dir)

	writeRustFixtureFile(t, ws, "src/cut.rs", rustPartialSource)
	buildOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("build err = %v, want ErrPartial", err)
	}
	summary := rustSummary(t, buildOut)
	if !buildOut.Partial || len(summary.Providers) != 1 || summary.Providers[0].Status != idxsvc.StatusPartial {
		t.Fatalf("build summary = %+v partial=%t", summary, buildOut.Partial)
	}
	if _, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "sym", Query: "kept"}); !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("sym err = %v, want ErrPartial", err)
	}
	refsOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "refs", Query: "kept", Limit: 20})
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	if !refsOut.Partial || len(refsOut.Providers) != 1 || refsOut.Providers[0].Status != idxsvc.StatusPartial {
		t.Fatalf("refs providers = %+v partial=%t", refsOut.Providers, refsOut.Partial)
	}
	if !rustHasRecord(refsOut.Records, "src/cut.rs", "kept", "ref") {
		t.Fatalf("refs records = %+v", refsOut.Records)
	}

	writeRustFixtureFile(t, ws, "src/cut.rs", "fn kept() {}\nconst VALUE: i32 = 1;\n")
	fixedOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if err != nil {
		t.Fatalf("build after fix: %v", err)
	}
	fixed := rustSummary(t, fixedOut)
	if fixedOut.Partial || fixed.Providers[0].Status != idxsvc.StatusComplete || fixed.Partial {
		t.Fatalf("fixed build = %+v partial=%t", fixed.Providers, fixedOut.Partial)
	}
	symFixed := runRustIndex(t, res, idxsvc.Request{Action: "sym", Query: "kept", Limit: 20})
	if !rustHasRecord(symFixed.Records, "src/cut.rs", "kept", "func") {
		t.Fatalf("sym after fix = %+v", symFixed.Records)
	}
	if check := rustSummary(t, runRustIndex(t, res, idxsvc.Request{Action: "check"})); check.Stale {
		t.Fatalf("check after fix = %+v, want fresh", check)
	}
}

// EOF: "ext_index_rust_test.go"
