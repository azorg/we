// File: "ext_index_c_family_test.go"

package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// cFamilySourceA is the main C fixture indexed by the reference provider.
const cFamilySourceA = "static int helper(int x) { return x + 1; }\nint Probe(void) { return helper(1); }\n#define MAX_ITEMS 10\n"

// cFamilyPartialSource is a truncated declaration the analyzer marks partial.
const cFamilyPartialSource = "int ready();\nint cut(void)"

// indexCFamilyDir returns the repository reference provider directory.
func indexCFamilyDir() string {
	return filepath.Join("..", "..", "extensions", "index-c-family")
}

// copyIndexCFamilyExtension installs the reference provider into root.
func copyIndexCFamilyExtension(t *testing.T, root string) string {
	t.Helper()
	dst := filepath.Join(root, "index-c-family")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"manifest.yaml", "main.lua"} {
		data, err := os.ReadFile(filepath.Join(indexCFamilyDir(), name))
		if err != nil {
			t.Fatalf("read extension %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// writeCFamilyFile writes one workspace fixture file and creates its parents.
func writeCFamilyFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setupCFamilyFixture prepares the hermetic agent dir, workspace and store.
func setupCFamilyFixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	writeCFamilyFile(t, ws, "a.c", cFamilySourceA)
	writeCFamilyFile(t, ws, "inc/b.h", "struct Probe { int v; };\n")
	writeCFamilyFile(t, ws, "sub/c.cpp", "namespace ns { class Probe { public: void run(); }; }\n")
	writeCFamilyFile(t, ws, ".env", "SECRET=topsecret\n")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(ws, "a.c"), filepath.Join(ws, "link.c")); err != nil {
			t.Fatal(err)
		}
	}
	return home, ws
}

// loadCFamilyProvider loads one provider directory and requires registration.
func loadCFamilyProvider(t *testing.T, ws, dir string) *extLoadResult {
	t.Helper()
	res, _ := loadIndexTestExtensions(t, ws, dir)
	var ids []string
	if res != nil && res.indexRegistry != nil {
		ids = res.indexRegistry.IDs()
	}
	if res == nil || res.indexRegistry == nil || !res.indexRegistry.HasActive() || len(ids) != 1 || ids[0] != "c-family" {
		t.Fatalf("c-family provider not registered: ids=%v warnings=%v", ids, res.warnings)
	}
	return res
}

// runCFamily runs one facade action that must succeed.
func runCFamily(t *testing.T, res *extLoadResult, req idxsvc.Request) idxsvc.Result {
	t.Helper()
	out, err := res.indexRegistry.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("idx %s %q: %v (providers=%+v)", req.Action, req.Query, err, out.Providers)
	}
	return out
}

// cFamilySummary decodes the build, check or stats JSON summary.
func cFamilySummary(t *testing.T, out idxsvc.Result) idxsvc.BuildSummary {
	t.Helper()
	var summary idxsvc.BuildSummary
	if err := json.Unmarshal(out.JSON, &summary); err != nil {
		t.Fatalf("summary json %s: %v", out.JSON, err)
	}
	return summary
}

// cFamilyStoreDigest hashes every file of the private store directory.
func cFamilyStoreDigest(t *testing.T, dir string) (int, string) {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			if os.IsNotExist(werr) {
				return nil
			}
			return werr
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil {
			return rerr
		}
		names = append(names, rel)
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("walk store: %v", err)
	}
	sort.Strings(names)
	hash := sha256.New()
	for _, name := range names {
		data, rerr := os.ReadFile(filepath.Join(dir, name))
		if rerr != nil {
			t.Fatalf("read store %s: %v", name, rerr)
		}
		hash.Write([]byte(name))
		hash.Write([]byte{0})
		hash.Write(data)
	}
	return len(names), hex.EncodeToString(hash.Sum(nil))
}

// cFamilyAssertNoLeak checks secret and symlink names in one result.
func cFamilyAssertNoLeak(t *testing.T, label string, out idxsvc.Result) {
	t.Helper()
	blob := string(out.JSON) + "\n" + out.Text
	for _, rec := range out.Records {
		blob += "\n" + rec.Path + "\n" + rec.Name
	}
	for _, bad := range []string{".env", "topsecret", "link.c"} {
		if strings.Contains(blob, bad) {
			t.Fatalf("%s leaked %q", label, bad)
		}
	}
}

// cFamilyHasRecord reports whether one record matches path, name and kind.
func cFamilyHasRecord(records []idxsvc.Record, path, name, kind string) bool {
	for _, rec := range records {
		if rec.Path == path && rec.Name == name && (kind == "" || rec.Kind == kind) {
			return true
		}
	}
	return false
}

// TestExtIndexCFamilyBuildQueryAndFreshness runs the reference provider end to
// end through the index facade: build, structured queries, freshness checks,
// incremental update, deletion and rename.
func TestExtIndexCFamilyBuildQueryAndFreshness(t *testing.T) {
	home, ws := setupCFamilyFixture(t)
	dir := copyIndexCFamilyExtension(t, filepath.Join(home, "ext"))
	res := loadCFamilyProvider(t, ws, dir)
	storeDir := filepath.Join(home, "idxstore")

	before := cFamilySummary(t, runCFamily(t, res, idxsvc.Request{Action: "check"}))
	if !before.Stale || before.Files != 0 || before.Records != 0 ||
		len(before.Providers) != 1 || before.Providers[0].State != "missing" {
		t.Fatalf("check before build = %+v, want stale missing with zero counters", before)
	}

	buildOut := runCFamily(t, res, idxsvc.Request{Action: "build"})
	build := cFamilySummary(t, buildOut)
	if build.Files < 3 || build.Records < 4 || build.DBBytes <= 0 {
		t.Fatalf("build summary = %+v, want files>=3 records>=4 db-bytes>0", build)
	}
	if buildOut.Partial || len(buildOut.Providers) != 1 || buildOut.Providers[0].ID != "c-family" ||
		buildOut.Providers[0].Status != idxsvc.StatusComplete {
		t.Fatalf("build providers = %+v partial=%t", buildOut.Providers, buildOut.Partial)
	}
	cFamilyAssertNoLeak(t, "build", buildOut)

	sym := runCFamily(t, res, idxsvc.Request{Action: "sym", Query: "Probe", Limit: 50})
	cFamilyAssertNoLeak(t, "sym", sym)
	for _, path := range []string{"a.c", "inc/b.h", "sub/c.cpp"} {
		if !cFamilyHasRecord(sym.Records, path, "Probe", "") {
			t.Fatalf("sym Probe missing %s: %+v", path, sym.Records)
		}
	}
	for _, rec := range sym.Records {
		if rec.Provider != "c-family" || rec.Start < 1 || rec.End < rec.Start ||
			rec.Status != idxsvc.StatusComplete || rec.Language == "" {
			t.Fatalf("sym record = %+v", rec)
		}
	}

	search := runCFamily(t, res, idxsvc.Request{Action: "search", Query: "helper", Limit: 50})
	cFamilyAssertNoLeak(t, "search", search)
	if !cFamilyHasRecord(search.Records, "a.c", "helper", "func") {
		t.Fatalf("search helper = %+v", search.Records)
	}

	fileOut := runCFamily(t, res, idxsvc.Request{Action: "file", Path: "inc/b.h"})
	cFamilyAssertNoLeak(t, "file", fileOut)
	if !cFamilyHasRecord(fileOut.Records, "inc/b.h", "Probe", "struct") {
		t.Fatalf("file inc/b.h = %+v", fileOut.Records)
	}

	refs := runCFamily(t, res, idxsvc.Request{Action: "refs", Query: "Probe", Limit: 50})
	cFamilyAssertNoLeak(t, "refs", refs)
	if refs.Partial || len(refs.Records) < 3 {
		t.Fatalf("refs Probe = %+v partial=%t", refs.Records, refs.Partial)
	}
	for _, rec := range refs.Records {
		if rec.Kind != "ref" || rec.Name != "Probe" || rec.Line < 1 ||
			rec.Start != rec.Line || rec.End != rec.Line {
			t.Fatalf("refs record = %+v", rec)
		}
	}

	stats := cFamilySummary(t, runCFamily(t, res, idxsvc.Request{Action: "stats"}))
	if stats.Action != "stats" || stats.Files != build.Files || stats.Records != build.Records ||
		stats.DBBytes <= 0 || stats.Contract != 1 || stats.Stale {
		t.Fatalf("stats = %+v, build = %+v", stats, build)
	}

	check := cFamilySummary(t, runCFamily(t, res, idxsvc.Request{Action: "check"}))
	if check.Stale || check.Files != build.Files || check.Providers[0].State != "fresh" {
		t.Fatalf("check after build = %+v", check)
	}

	// A same-size edit with a restored modification time differs only by its
	// digest: check must report staleness and leave the private store intact.
	mainFile := filepath.Join(ws, "a.c")
	info, err := os.Stat(mainFile)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(cFamilySourceA, "helper(1)", "helper(2)", 1)
	if len(edited) != len(cFamilySourceA) {
		t.Fatal("fixture edit must keep the byte length")
	}
	writeCFamilyFile(t, ws, "a.c", edited)
	if err := os.Chtimes(mainFile, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	filesBefore, digestBefore := cFamilyStoreDigest(t, storeDir)
	stale := cFamilySummary(t, runCFamily(t, res, idxsvc.Request{Action: "check"}))
	if !stale.Stale || stale.Providers[0].State != "stale" {
		t.Fatalf("check after edit = %+v, want stale", stale)
	}
	filesAfter, digestAfter := cFamilyStoreDigest(t, storeDir)
	if filesBefore != filesAfter || digestBefore != digestAfter {
		t.Fatalf("check wrote to the private store: files %d->%d", filesBefore, filesAfter)
	}
	if again := cFamilySummary(t, runCFamily(t, res, idxsvc.Request{Action: "check"})); !again.Stale {
		t.Fatalf("second check after edit = %+v, want stale", again)
	}

	// The next query rebuilds the changed file automatically.
	writeCFamilyFile(t, ws, "a.c", "static int helper(int x) { return x + 1; }\nint Probe2(void) { return helper(1); }\n#define MAX_ITEMS 10\n")
	symOld := runCFamily(t, res, idxsvc.Request{Action: "sym", Query: "Probe", Limit: 50})
	if cFamilyHasRecord(symOld.Records, "a.c", "Probe", "") {
		t.Fatalf("stale a.c record returned after edit: %+v", symOld.Records)
	}
	symNew := runCFamily(t, res, idxsvc.Request{Action: "sym", Query: "Probe2", Limit: 50})
	if !cFamilyHasRecord(symNew.Records, "a.c", "Probe2", "func") {
		t.Fatalf("auto rebuild missing Probe2: %+v", symNew.Records)
	}
	if fresh := cFamilySummary(t, runCFamily(t, res, idxsvc.Request{Action: "check"})); fresh.Stale {
		t.Fatalf("check after auto rebuild = %+v, want fresh", fresh)
	}

	// Adding a file makes it searchable.
	writeCFamilyFile(t, ws, "extra/d.c", "int Added(void) { return 0; }\n")
	added := runCFamily(t, res, idxsvc.Request{Action: "search", Query: "Added", Limit: 20})
	if !cFamilyHasRecord(added.Records, "extra/d.c", "Added", "func") {
		t.Fatalf("new file missing from search: %+v", added.Records)
	}

	// Deleting it removes every record.
	if err := os.Remove(filepath.Join(ws, "extra/d.c")); err != nil {
		t.Fatal(err)
	}
	gone := runCFamily(t, res, idxsvc.Request{Action: "sym", Query: "Added", Limit: 20})
	if len(gone.Records) != 0 {
		t.Fatalf("deleted file still indexed: %+v", gone.Records)
	}

	// Renaming a file drops the old path and indexes the new one.
	if err := os.Rename(filepath.Join(ws, "inc/b.h"), filepath.Join(ws, "inc/renamed.h")); err != nil {
		t.Fatal(err)
	}
	symRenamed := runCFamily(t, res, idxsvc.Request{Action: "sym", Query: "Probe", Limit: 50})
	if cFamilyHasRecord(symRenamed.Records, "inc/b.h", "Probe", "") {
		t.Fatalf("renamed file old path still indexed: %+v", symRenamed.Records)
	}
	if !cFamilyHasRecord(symRenamed.Records, "inc/renamed.h", "Probe", "struct") {
		t.Fatalf("renamed file new path missing: %+v", symRenamed.Records)
	}
	if final := cFamilySummary(t, runCFamily(t, res, idxsvc.Request{Action: "check"})); final.Stale {
		t.Fatalf("check after rename = %+v, want fresh", final)
	}
}

// TestExtIndexCFamilyExport checks the export snapshot of the reference
// C-family provider: limit truncation and the complete ordered record list.
func TestExtIndexCFamilyExport(t *testing.T) {
	home, ws := setupCFamilyFixture(t)
	dir := copyIndexCFamilyExtension(t, filepath.Join(home, "ext"))
	res := loadCFamilyProvider(t, ws, dir)

	build := cFamilySummary(t, runCFamily(t, res, idxsvc.Request{Action: "build"}))

	limited := runCFamily(t, res, idxsvc.Request{Action: "export", Limit: 1})
	cFamilyAssertNoLeak(t, "export limit", limited)
	if !limited.Truncated || limited.Partial || len(limited.Records) != 1 {
		t.Fatalf("export limit=1: partial=%t truncated=%t records=%d",
			limited.Partial, limited.Truncated, len(limited.Records))
	}
	if !strings.Contains(string(limited.JSON), `"truncated":true`) ||
		!strings.Contains(string(limited.JSON), `"schema-version":1`) ||
		!strings.Contains(string(limited.JSON), `"items"`) {
		t.Fatalf("export limit=1 json = %s", limited.JSON)
	}

	full := runCFamily(t, res, idxsvc.Request{Action: "export", Limit: 100})
	cFamilyAssertNoLeak(t, "export full", full)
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
	if !cFamilyHasRecord(full.Records, "a.c", "helper", "func") {
		t.Fatalf("export missing a.c helper: %+v", full.Records)
	}
	if strings.Contains(string(full.JSON), `"truncated":true`) {
		t.Fatalf("export limit=100 unexpectedly truncated: %s", full.JSON)
	}
}

// TestExtIndexCFamilyPartial checks incomplete input is surfaced as partial:
// the build reports it, structural queries fail closed and refs stays usable.
func TestExtIndexCFamilyPartial(t *testing.T) {
	home, ws := setupCFamilyFixture(t)
	dir := copyIndexCFamilyExtension(t, filepath.Join(home, "ext"))
	res := loadCFamilyProvider(t, ws, dir)

	writeCFamilyFile(t, ws, "cut.c", cFamilyPartialSource)
	buildOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("build err = %v, want ErrPartial", err)
	}
	summary := cFamilySummary(t, buildOut)
	if !buildOut.Partial || len(summary.Providers) != 1 || summary.Providers[0].Status != idxsvc.StatusPartial {
		t.Fatalf("build summary = %+v partial=%t", summary, buildOut.Partial)
	}
	if _, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "sym", Query: "ready"}); !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("sym err = %v, want ErrPartial", err)
	}
	refsOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "refs", Query: "ready", Limit: 20})
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	if !refsOut.Partial || len(refsOut.Providers) != 1 || refsOut.Providers[0].Status != idxsvc.StatusPartial {
		t.Fatalf("refs providers = %+v partial=%t", refsOut.Providers, refsOut.Partial)
	}
	if !cFamilyHasRecord(refsOut.Records, "cut.c", "ready", "ref") {
		t.Fatalf("refs records = %+v", refsOut.Records)
	}

	writeCFamilyFile(t, ws, "cut.c", "int ready(void) { return 1; }\n")
	fixedOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if err != nil {
		t.Fatalf("build after fix: %v", err)
	}
	fixed := cFamilySummary(t, fixedOut)
	if fixedOut.Partial || fixed.Providers[0].Status != idxsvc.StatusComplete || fixed.Partial {
		t.Fatalf("fixed build = %+v partial=%t", fixed.Providers, fixedOut.Partial)
	}
	symFixed := runCFamily(t, res, idxsvc.Request{Action: "sym", Query: "ready", Limit: 20})
	if !cFamilyHasRecord(symFixed.Records, "cut.c", "ready", "func") {
		t.Fatalf("sym after fix = %+v", symFixed.Records)
	}
	if check := cFamilySummary(t, runCFamily(t, res, idxsvc.Request{Action: "check"})); check.Stale {
		t.Fatalf("check after fix = %+v, want fresh", check)
	}
}

// TestExtIndexCFamilyGrantDenied checks a copy outside the agent dir cannot
// reach the workspace broker or the private database.
func TestExtIndexCFamilyGrantDenied(t *testing.T) {
	home, ws := setupCFamilyFixture(t)
	other := t.TempDir()
	dir := copyIndexCFamilyExtension(t, other)
	res := loadCFamilyProvider(t, ws, dir)

	out, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if err == nil {
		t.Fatal("build from a non-installed path succeeded")
	}
	if !errors.Is(err, idxsvc.ErrPartial) || !errors.Is(err, idxsvc.ErrProviderFailed) {
		t.Fatalf("build err = %v, want ErrPartial and ErrProviderFailed", err)
	}
	if len(out.Providers) != 1 || out.Providers[0].Status != idxsvc.StatusError {
		t.Fatalf("providers = %+v", out.Providers)
	}
	if !strings.Contains(out.Providers[0].Message, "permission denied") {
		t.Fatalf("message = %q, want permission denied", out.Providers[0].Message)
	}
	for _, bad := range []string{"a.c", "inc/b.h", "topsecret", "Probe"} {
		if strings.Contains(out.Providers[0].Message, bad) || strings.Contains(string(out.JSON), bad) {
			t.Fatalf("denied provider leaked %q: %s", bad, out.JSON)
		}
	}

	statusOut := runCFamily(t, res, idxsvc.Request{Action: "check"})
	if len(statusOut.Providers) != 1 || statusOut.Providers[0].Status != idxsvc.StatusError ||
		!strings.Contains(statusOut.Providers[0].Message, "permission denied") {
		t.Fatalf("check providers = %+v", statusOut.Providers)
	}
	if count, _ := cFamilyStoreDigest(t, filepath.Join(home, "idxstore")); count != 0 {
		t.Fatalf("denied provider created %d private store files", count)
	}
}

// EOF: "ext_index_c_family_test.go"
