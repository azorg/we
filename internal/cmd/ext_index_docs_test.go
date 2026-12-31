// File: "ext_index_docs_test.go"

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

// docsReadmeSource is the Markdown fixture indexed by the docs provider.
const docsReadmeSource = "# Project\n\nintro\n\n## Install\n\nsteps\n\n```\n# not a heading\n```\n\n## Usage\n"

// docsPartialSource is a Markdown fixture with an unclosed code fence.
const docsPartialSource = "# Cut\n\n```\nkept line\n"

// docsFixedSource closes the code fence of the partial fixture.
const docsFixedSource = "# Cut\n\n```\nkept line\n```\n"

// indexDocsDir returns the repository documentation provider directory.
func indexDocsDir() string {
	return filepath.Join("..", "..", "extensions", "index-docs")
}

// copyIndexDocsExtension installs the docs provider into root.
func copyIndexDocsExtension(t *testing.T, root string) string {
	t.Helper()
	dst := filepath.Join(root, "index-docs")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"manifest.yaml", "main.lua"} {
		data, err := os.ReadFile(filepath.Join(indexDocsDir(), name))
		if err != nil {
			t.Fatalf("read extension %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// writeDocsFixtureFile writes one workspace fixture file and creates parents.
func writeDocsFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setupDocsFixture prepares the hermetic agent dir, workspace and store.
func setupDocsFixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	writeDocsFixtureFile(t, ws, "README.md", docsReadmeSource)
	writeDocsFixtureFile(t, ws, "notes.txt", "Notes title\nbody\n")
	writeDocsFixtureFile(t, ws, "doc/we.1", "WE(1)\n\nNAME\n  we - tool\n")
	writeDocsFixtureFile(t, ws, ".env", "SECRET=topsecret\n")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(ws, "README.md"), filepath.Join(ws, "link.md")); err != nil {
			t.Fatal(err)
		}
	}
	return home, ws
}

// loadDocsProvider loads one provider directory and requires registration.
func loadDocsProvider(t *testing.T, ws, dir string) *extLoadResult {
	t.Helper()
	res, _ := loadIndexTestExtensions(t, ws, dir)
	var ids []string
	if res != nil && res.indexRegistry != nil {
		ids = res.indexRegistry.IDs()
	}
	if res == nil || res.indexRegistry == nil || !res.indexRegistry.HasActive() || len(ids) != 1 || ids[0] != "docs" {
		t.Fatalf("docs provider not registered: ids=%v warnings=%v", ids, res.warnings)
	}
	return res
}

// runDocsIndex runs one facade action that must succeed.
func runDocsIndex(t *testing.T, res *extLoadResult, req idxsvc.Request) idxsvc.Result {
	t.Helper()
	out, err := res.indexRegistry.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("idx %s %q: %v (providers=%+v)", req.Action, req.Query, err, out.Providers)
	}
	return out
}

// docsSummary decodes the build, check or stats JSON summary.
func docsSummary(t *testing.T, out idxsvc.Result) idxsvc.BuildSummary {
	t.Helper()
	var summary idxsvc.BuildSummary
	if err := json.Unmarshal(out.JSON, &summary); err != nil {
		t.Fatalf("summary json %s: %v", out.JSON, err)
	}
	return summary
}

// docsAssertNoLeak checks secret and symlink names in one result.
func docsAssertNoLeak(t *testing.T, label string, out idxsvc.Result) {
	t.Helper()
	blob := string(out.JSON) + "\n" + out.Text
	for _, rec := range out.Records {
		blob += "\n" + rec.Path + "\n" + rec.Name
	}
	for _, bad := range []string{".env", "topsecret", "link.md"} {
		if strings.Contains(blob, bad) {
			t.Fatalf("%s leaked %q", label, bad)
		}
	}
}

// docsHasRecord reports whether one record matches path, name and kind.
func docsHasRecord(records []idxsvc.Record, path, name, kind string) bool {
	for _, rec := range records {
		if rec.Path == path && rec.Name == name && (kind == "" || rec.Kind == kind) {
			return true
		}
	}
	return false
}

// TestExtIndexDocsBuildQueryAndFreshness runs the docs provider end to end
// through the index facade: build, document, section, file and refs queries,
// freshness checks and an incremental heading edit.
func TestExtIndexDocsBuildQueryAndFreshness(t *testing.T) {
	home, ws := setupDocsFixture(t)
	dir := copyIndexDocsExtension(t, filepath.Join(home, "ext"))
	res := loadDocsProvider(t, ws, dir)

	buildOut := runDocsIndex(t, res, idxsvc.Request{Action: "build"})
	build := docsSummary(t, buildOut)
	if build.Files < 3 || build.Records < 4 || build.DBBytes <= 0 {
		t.Fatalf("build summary = %+v, want files>=3 records>=4 db-bytes>0", build)
	}
	if buildOut.Partial || len(buildOut.Providers) != 1 || buildOut.Providers[0].ID != "docs" ||
		buildOut.Providers[0].Status != idxsvc.StatusComplete {
		t.Fatalf("build providers = %+v partial=%t", buildOut.Providers, buildOut.Partial)
	}
	docsAssertNoLeak(t, "build", buildOut)

	docs := runDocsIndex(t, res, idxsvc.Request{Action: "docs", Limit: 50})
	docsAssertNoLeak(t, "docs", docs)
	if len(docs.Records) != 3 {
		t.Fatalf("docs = %+v, want 3 documents", docs.Records)
	}
	for _, rec := range docs.Records {
		if rec.Kind != "doc" || rec.Start != 1 || rec.End < 1 || rec.Provider != "docs" || rec.Language == "" {
			t.Fatalf("docs record = %+v", rec)
		}
	}
	if !docsHasRecord(docs.Records, "README.md", "Project", "doc") ||
		!docsHasRecord(docs.Records, "notes.txt", "Notes title", "doc") ||
		!docsHasRecord(docs.Records, "doc/we.1", "WE(1)", "doc") {
		t.Fatalf("docs records = %+v", docs.Records)
	}

	docsFilter := runDocsIndex(t, res, idxsvc.Request{Action: "docs", Query: "readme", Limit: 50})
	docsAssertNoLeak(t, "docs readme", docsFilter)
	if len(docsFilter.Records) != 1 || docsFilter.Records[0].Path != "README.md" {
		t.Fatalf("docs readme = %+v", docsFilter.Records)
	}

	search := runDocsIndex(t, res, idxsvc.Request{Action: "search", Query: "Install", Limit: 50})
	docsAssertNoLeak(t, "search", search)
	if !docsHasRecord(search.Records, "README.md", "Install", "section") {
		t.Fatalf("search Install = %+v", search.Records)
	}

	fileOut := runDocsIndex(t, res, idxsvc.Request{Action: "file", Path: "notes.txt"})
	docsAssertNoLeak(t, "file", fileOut)
	if len(fileOut.Records) != 1 || !docsHasRecord(fileOut.Records, "notes.txt", "Notes title", "doc") {
		t.Fatalf("file notes.txt = %+v", fileOut.Records)
	}

	readmeFile := runDocsIndex(t, res, idxsvc.Request{Action: "file", Path: "README.md"})
	docsAssertNoLeak(t, "file readme", readmeFile)
	if len(readmeFile.Records) != 4 || !docsHasRecord(readmeFile.Records, "README.md", "Usage", "section") {
		t.Fatalf("file README.md = %+v", readmeFile.Records)
	}

	refs := runDocsIndex(t, res, idxsvc.Request{Action: "refs", Query: "steps", Limit: 20})
	docsAssertNoLeak(t, "refs", refs)
	if refs.Partial || len(refs.Records) != 1 {
		t.Fatalf("refs steps = %+v partial=%t", refs.Records, refs.Partial)
	}
	if rec := refs.Records[0]; rec.Path != "README.md" || rec.Kind != "ref" || rec.Name != "steps" || rec.Line != 7 || rec.Start != 7 || rec.End != 7 {
		t.Fatalf("refs record = %+v", rec)
	}

	sym := runDocsIndex(t, res, idxsvc.Request{Action: "sym", Query: "Project", Limit: 20})
	docsAssertNoLeak(t, "sym", sym)
	if len(sym.Records) != 0 || !strings.Contains(sym.Text, "no matches") || sym.Partial {
		t.Fatalf("sym = %+v text=%q partial=%t", sym.Records, sym.Text, sym.Partial)
	}

	stats := docsSummary(t, runDocsIndex(t, res, idxsvc.Request{Action: "stats"}))
	if stats.Action != "stats" || stats.Files != build.Files || stats.Records != build.Records ||
		stats.DBBytes <= 0 || stats.Contract != 1 || stats.Stale {
		t.Fatalf("stats = %+v, build = %+v", stats, build)
	}
	check := docsSummary(t, runDocsIndex(t, res, idxsvc.Request{Action: "check"}))
	if check.Stale || check.Files != build.Files || check.Providers[0].State != "fresh" {
		t.Fatalf("check after build = %+v", check)
	}

	// A same-size heading edit with a restored modification time differs only
	// by its digest: check must report staleness and the query auto rebuilds.
	readmePath := filepath.Join(ws, "README.md")
	info, err := os.Stat(readmePath)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(docsReadmeSource, "## Install", "## InstalX", 1)
	if len(edited) != len(docsReadmeSource) {
		t.Fatal("fixture edit must keep the byte length")
	}
	writeDocsFixtureFile(t, ws, "README.md", edited)
	if err := os.Chtimes(readmePath, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	stale := docsSummary(t, runDocsIndex(t, res, idxsvc.Request{Action: "check"}))
	if !stale.Stale || stale.Providers[0].State != "stale" {
		t.Fatalf("check after edit = %+v, want stale", stale)
	}
	updated := runDocsIndex(t, res, idxsvc.Request{Action: "search", Query: "InstalX", Limit: 20})
	if !docsHasRecord(updated.Records, "README.md", "InstalX", "section") {
		t.Fatalf("auto rebuild missing InstalX: %+v", updated.Records)
	}
	if old := runDocsIndex(t, res, idxsvc.Request{Action: "search", Query: "Install", Limit: 20}); docsHasRecord(old.Records, "README.md", "Install", "section") {
		t.Fatalf("stale heading still indexed: %+v", old.Records)
	}
	if fresh := docsSummary(t, runDocsIndex(t, res, idxsvc.Request{Action: "check"})); fresh.Stale {
		t.Fatalf("check after auto rebuild = %+v, want fresh", fresh)
	}
}

// TestExtIndexDocsExport checks the export snapshot of the reference docs
// provider: limit truncation and the complete ordered record list.
func TestExtIndexDocsExport(t *testing.T) {
	home, ws := setupDocsFixture(t)
	dir := copyIndexDocsExtension(t, filepath.Join(home, "ext"))
	res := loadDocsProvider(t, ws, dir)

	build := docsSummary(t, runDocsIndex(t, res, idxsvc.Request{Action: "build"}))

	limited := runDocsIndex(t, res, idxsvc.Request{Action: "export", Limit: 1})
	docsAssertNoLeak(t, "export limit", limited)
	if !limited.Truncated || limited.Partial || len(limited.Records) != 1 {
		t.Fatalf("export limit=1: partial=%t truncated=%t records=%d",
			limited.Partial, limited.Truncated, len(limited.Records))
	}
	if !strings.Contains(string(limited.JSON), `"truncated":true`) ||
		!strings.Contains(string(limited.JSON), `"schema-version":1`) ||
		!strings.Contains(string(limited.JSON), `"items"`) {
		t.Fatalf("export limit=1 json = %s", limited.JSON)
	}

	full := runDocsIndex(t, res, idxsvc.Request{Action: "export", Limit: 100})
	docsAssertNoLeak(t, "export full", full)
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
	if !docsHasRecord(full.Records, "README.md", "Project", "doc") {
		t.Fatalf("export missing README.md Project doc: %+v", full.Records)
	}
	if strings.Contains(string(full.JSON), `"truncated":true`) {
		t.Fatalf("export limit=100 unexpectedly truncated: %s", full.JSON)
	}
}

// TestExtIndexDocsPartial checks an unclosed code fence is surfaced as
// partial: structural queries fail closed and refs stays usable.
func TestExtIndexDocsPartial(t *testing.T) {
	home, ws := setupDocsFixture(t)
	dir := copyIndexDocsExtension(t, filepath.Join(home, "ext"))
	res := loadDocsProvider(t, ws, dir)

	if _, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"}); err != nil {
		t.Fatalf("initial build: %v", err)
	}
	writeDocsFixtureFile(t, ws, "cut.md", docsPartialSource)
	if _, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "docs"}); !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("docs err = %v, want ErrPartial", err)
	}
	if _, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "file", Path: "cut.md"}); !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("file err = %v, want ErrPartial", err)
	}
	refsOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "refs", Query: "kept", Limit: 20})
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	if !refsOut.Partial || len(refsOut.Providers) != 1 || refsOut.Providers[0].Status != idxsvc.StatusPartial {
		t.Fatalf("refs providers = %+v partial=%t", refsOut.Providers, refsOut.Partial)
	}
	if !docsHasRecord(refsOut.Records, "cut.md", "kept", "ref") {
		t.Fatalf("refs records = %+v", refsOut.Records)
	}

	writeDocsFixtureFile(t, ws, "cut.md", docsFixedSource)
	fixedOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if err != nil {
		t.Fatalf("build after fix: %v", err)
	}
	fixed := docsSummary(t, fixedOut)
	if fixedOut.Partial || fixed.Providers[0].Status != idxsvc.StatusComplete || fixed.Partial {
		t.Fatalf("fixed build = %+v partial=%t", fixed.Providers, fixedOut.Partial)
	}
	if check := docsSummary(t, runDocsIndex(t, res, idxsvc.Request{Action: "check"})); check.Stale {
		t.Fatalf("check after fix = %+v, want fresh", check)
	}
}

// TestExtIndexDocsInlineBacktickFence checks a CommonMark detail: a backtick
// run with a backtick in its info string is inline text, not a fence opener,
// so the following document stays complete.
func TestExtIndexDocsInlineBacktickFence(t *testing.T) {
	home, ws := setupDocsFixture(t)
	writeDocsFixtureFile(t, ws, "inline.md",
		"# Inline\n\n```` ```mermaid ```` and more\n\n```bash\necho ok\n```\n\n## Next\n")
	dir := copyIndexDocsExtension(t, filepath.Join(home, "ext"))
	res := loadDocsProvider(t, ws, dir)
	buildOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if buildOut.Partial || buildOut.Providers[0].Status != idxsvc.StatusComplete {
		t.Fatalf("build = %+v partial=%t, want complete", buildOut.Providers, buildOut.Partial)
	}
	sections := runDocsIndex(t, res, idxsvc.Request{Action: "file", Path: "inline.md", Limit: 50})
	if !docsHasRecord(sections.Records, "inline.md", "Next", "section") {
		t.Fatalf("sections = %+v, want Next heading after balanced fences", sections.Records)
	}
}

// EOF: "ext_index_docs_test.go"
