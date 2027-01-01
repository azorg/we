// File: "ext_index_languages_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// indexLangCase describes one reference language index provider and its
// hermetic workspace fixture.
type indexLangCase struct {
	name       string
	provider   string
	files      map[string]string
	sym        string
	symPath    string
	symKind    string
	symMin     int
	search     string
	searchPath string
	filePath   string
	fileSym    string
	fileKind   string
	refsQuery  string
}

// indexLangFixtures lists the Lua, Bash, Python, JS/TS, C# and Kotlin providers.
func indexLangFixtures() []indexLangCase {
	return []indexLangCase{
		{
			name:     "index-lua",
			provider: "lua",
			files: map[string]string{
				"src/app.lua": "local function helper(x) return x end\nfunction Probe() return helper(1) end\n",
			},
			sym: "Probe", symPath: "src/app.lua", symKind: "func", symMin: 1,
			search: "helper", searchPath: "src/app.lua",
			filePath: "src/app.lua", fileSym: "Probe", fileKind: "func",
			refsQuery: "Probe",
		},
		{
			name:     "index-bash",
			provider: "bash",
			files: map[string]string{
				"scripts/build.sh": "helper() { echo ok; }\nProbe() { helper; }\n",
			},
			sym: "Probe", symPath: "scripts/build.sh", symKind: "func", symMin: 1,
			search: "helper", searchPath: "scripts/build.sh",
			filePath: "scripts/build.sh", fileSym: "Probe", fileKind: "func",
			refsQuery: "Probe",
		},
		{
			name:     "index-python",
			provider: "python",
			files: map[string]string{
				"pkg/mod.py": "def helper(x):\n    return x\n\ndef Probe():\n    return helper(1)\n",
			},
			sym: "Probe", symPath: "pkg/mod.py", symKind: "func", symMin: 1,
			search: "helper", searchPath: "pkg/mod.py",
			filePath: "pkg/mod.py", fileSym: "Probe", fileKind: "func",
			refsQuery: "Probe",
		},
		{
			name:     "index-js-ts",
			provider: "js-ts",
			files: map[string]string{
				"src/app.js":   "function helper(x) { return x; }\nclass Probe { run() {} }\nfunction Probe2() {}\n",
				"src/types.ts": "interface Probe { v: number }\nclass Probe2 { run(): void {} }\nfunction helper(): void {}\n",
			},
			sym: "Probe2", symPath: "src/types.ts", symKind: "class", symMin: 2,
			search: "helper", searchPath: "src/app.js",
			filePath: "src/types.ts", fileSym: "Probe", fileKind: "interface",
			refsQuery: "Probe",
		},
		{
			name:     "index-csharp",
			provider: "csharp",
			files: map[string]string{
				"src/Program.cs": "namespace N { class Probe { public int Run() { return 1; } } }\n",
			},
			sym: "Probe", symPath: "src/Program.cs", symKind: "class", symMin: 1,
			search: "Run", searchPath: "src/Program.cs",
			filePath: "src/Program.cs", fileSym: "Probe", fileKind: "class",
			refsQuery: "Probe",
		},
		{
			name:     "index-kotlin",
			provider: "kotlin",
			files: map[string]string{
				"src/Main.kt": "data class Helper(val x: Int)\n\nclass Probe {\n  fun run(): Helper {\n    return Helper(1)\n  }\n}\n",
			},
			sym: "Probe", symPath: "src/Main.kt", symKind: "class", symMin: 1,
			search: "Helper", searchPath: "src/Main.kt",
			filePath: "src/Main.kt", fileSym: "run", fileKind: "func",
			refsQuery: "Helper",
		},
	}
}

// indexLangInstall copies one repository extension directory under root.
func indexLangInstall(t *testing.T, root, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", "extensions", name)
	dst := filepath.Join(root, name)
	copyExtensionDir(t, src, dst)
	return dst
}

// indexLangWriteFile writes one workspace fixture file and creates parents.
func indexLangWriteFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// indexLangLoad loads one provider directory and requires registration.
func indexLangLoad(t *testing.T, ws, dir, provider string) *extLoadResult {
	t.Helper()
	res, _ := loadIndexTestExtensions(t, ws, dir)
	var ids []string
	var warnings []string
	if res != nil {
		warnings = res.warnings
		if res.indexRegistry != nil {
			ids = res.indexRegistry.IDs()
		}
	}
	if res == nil || res.indexRegistry == nil || !res.indexRegistry.HasActive() ||
		len(ids) != 1 || ids[0] != provider {
		t.Fatalf("%s provider not registered: ids=%v warnings=%v", provider, ids, warnings)
	}
	return res
}

// indexLangRun runs one facade action that must succeed.
func indexLangRun(t *testing.T, res *extLoadResult, req idxsvc.Request) idxsvc.Result {
	t.Helper()
	out, err := res.indexRegistry.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("idx %s %q: %v (providers=%+v)", req.Action, req.Query, err, out.Providers)
	}
	return out
}

// indexLangSummary decodes the build, check or stats JSON summary.
func indexLangSummary(t *testing.T, out idxsvc.Result) idxsvc.BuildSummary {
	t.Helper()
	var summary idxsvc.BuildSummary
	if err := json.Unmarshal(out.JSON, &summary); err != nil {
		t.Fatalf("summary json %s: %v", out.JSON, err)
	}
	return summary
}

// indexLangAssertNoLeak checks the secret fixture name in one result.
func indexLangAssertNoLeak(t *testing.T, label string, out idxsvc.Result) {
	t.Helper()
	blob := string(out.JSON) + "\n" + out.Text
	for _, rec := range out.Records {
		blob += "\n" + rec.Path + "\n" + rec.Name
	}
	for _, bad := range []string{".env", "topsecret"} {
		if strings.Contains(blob, bad) {
			t.Fatalf("%s leaked %q", label, bad)
		}
	}
}

// indexLangHasRecord reports whether one record matches path, name and kind.
func indexLangHasRecord(records []idxsvc.Record, path, name, kind string) bool {
	for _, rec := range records {
		if rec.Path == path && rec.Name == name && (kind == "" || rec.Kind == kind) {
			return true
		}
	}
	return false
}

// TestExtIndexLanguages drives each language reference provider through the
// index facade: build, structured queries, refs and freshness.
func TestExtIndexLanguages(t *testing.T) {
	for _, tc := range indexLangFixtures() {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			ws := t.TempDir()
			t.Setenv("WE_AGENT_DIR", home)
			t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
			t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
			for rel, content := range tc.files {
				indexLangWriteFile(t, ws, rel, content)
			}
			indexLangWriteFile(t, ws, ".env", "SECRET=topsecret\n")

			dir := indexLangInstall(t, filepath.Join(home, "ext"), tc.name)
			res := indexLangLoad(t, ws, dir, tc.provider)

			buildOut := indexLangRun(t, res, idxsvc.Request{Action: "build"})
			build := indexLangSummary(t, buildOut)
			if build.Files < len(tc.files) || build.Records < 1 || build.DBBytes <= 0 {
				t.Fatalf("build summary = %+v, want files>=%d records>=1 db-bytes>0", build, len(tc.files))
			}
			if buildOut.Partial || len(buildOut.Providers) != 1 ||
				buildOut.Providers[0].ID != tc.provider ||
				buildOut.Providers[0].Status != idxsvc.StatusComplete {
				t.Fatalf("build providers = %+v partial=%t", buildOut.Providers, buildOut.Partial)
			}
			indexLangAssertNoLeak(t, "build", buildOut)

			sym := indexLangRun(t, res, idxsvc.Request{Action: "sym", Query: tc.sym, Limit: 50})
			indexLangAssertNoLeak(t, "sym", sym)
			if len(sym.Records) < tc.symMin ||
				!indexLangHasRecord(sym.Records, tc.symPath, tc.sym, tc.symKind) {
				t.Fatalf("sym %s missing %s %s: %+v", tc.sym, tc.symPath, tc.symKind, sym.Records)
			}
			for _, rec := range sym.Records {
				if rec.Provider != tc.provider || rec.Path == "" || rec.Name != tc.sym ||
					rec.Start < 1 || rec.End < rec.Start ||
					rec.Status != idxsvc.StatusComplete || rec.Language == "" {
					t.Fatalf("sym record = %+v", rec)
				}
			}

			search := indexLangRun(t, res, idxsvc.Request{Action: "search", Query: tc.search, Limit: 50})
			indexLangAssertNoLeak(t, "search", search)
			if !indexLangHasRecord(search.Records, tc.searchPath, tc.search, "") {
				t.Fatalf("search %s = %+v", tc.search, search.Records)
			}

			fileOut := indexLangRun(t, res, idxsvc.Request{Action: "file", Path: tc.filePath})
			indexLangAssertNoLeak(t, "file", fileOut)
			if !indexLangHasRecord(fileOut.Records, tc.filePath, tc.fileSym, tc.fileKind) {
				t.Fatalf("file %s missing %s %s: %+v", tc.filePath, tc.fileSym, tc.fileKind, fileOut.Records)
			}

			refs := indexLangRun(t, res, idxsvc.Request{Action: "refs", Query: tc.refsQuery, Limit: 50})
			indexLangAssertNoLeak(t, "refs", refs)
			if refs.Partial || len(refs.Records) < 1 {
				t.Fatalf("refs %s = %+v partial=%t", tc.refsQuery, refs.Records, refs.Partial)
			}
			for _, rec := range refs.Records {
				if rec.Kind != "ref" || rec.Name != tc.refsQuery || rec.Path == "" ||
					rec.Line < 1 || rec.Start != rec.Line || rec.End != rec.Line {
					t.Fatalf("refs record = %+v", rec)
				}
			}

			stats := indexLangSummary(t, indexLangRun(t, res, idxsvc.Request{Action: "stats"}))
			if stats.Action != "stats" || stats.Files != build.Files ||
				stats.Records != build.Records || stats.DBBytes <= 0 ||
				stats.Contract != 1 || stats.Stale {
				t.Fatalf("stats = %+v, build = %+v", stats, build)
			}

			check := indexLangSummary(t, indexLangRun(t, res, idxsvc.Request{Action: "check"}))
			if check.Stale || check.Files != build.Files ||
				len(check.Providers) != 1 || check.Providers[0].State != "fresh" {
				t.Fatalf("check after build = %+v", check)
			}
		})
	}
}

// kotlinPartialSource is a truncated class the Kotlin analyzer marks partial.
const kotlinPartialSource = "class Probe {\n  fun kept() {}\n"

// TestExtIndexKotlinPartial checks incomplete Kotlin input is surfaced as
// partial: the build reports it, structural queries fail closed and refs stays
// usable until the file is fixed.
func TestExtIndexKotlinPartial(t *testing.T) {
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	indexLangWriteFile(t, ws, "src/Cut.kt", kotlinPartialSource)
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-kotlin")
	res := indexLangLoad(t, ws, dir, "kotlin")

	buildOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("build err = %v, want ErrPartial", err)
	}
	summary := indexLangSummary(t, buildOut)
	if !buildOut.Partial || len(summary.Providers) != 1 ||
		summary.Providers[0].Status != idxsvc.StatusPartial {
		t.Fatalf("build summary = %+v partial=%t", summary, buildOut.Partial)
	}
	if _, err := res.indexRegistry.Run(context.Background(),
		idxsvc.Request{Action: "sym", Query: "kept"}); !errors.Is(err, idxsvc.ErrPartial) {
		t.Fatalf("sym err = %v, want ErrPartial", err)
	}
	refsOut, err := res.indexRegistry.Run(context.Background(),
		idxsvc.Request{Action: "refs", Query: "kept", Limit: 20})
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	if !refsOut.Partial || len(refsOut.Providers) != 1 ||
		refsOut.Providers[0].Status != idxsvc.StatusPartial {
		t.Fatalf("refs providers = %+v partial=%t", refsOut.Providers, refsOut.Partial)
	}
	if !indexLangHasRecord(refsOut.Records, "src/Cut.kt", "kept", "ref") {
		t.Fatalf("refs records = %+v", refsOut.Records)
	}

	indexLangWriteFile(t, ws, "src/Cut.kt", "class Probe {\n  fun kept() {}\n}\n")
	fixedOut, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "build"})
	if err != nil {
		t.Fatalf("build after fix: %v", err)
	}
	fixed := indexLangSummary(t, fixedOut)
	if fixedOut.Partial || fixed.Providers[0].Status != idxsvc.StatusComplete || fixed.Partial {
		t.Fatalf("fixed build = %+v partial=%t", fixed.Providers, fixedOut.Partial)
	}
	symFixed := indexLangRun(t, res, idxsvc.Request{Action: "sym", Query: "kept", Limit: 20})
	if !indexLangHasRecord(symFixed.Records, "src/Cut.kt", "kept", "func") {
		t.Fatalf("sym after fix = %+v", symFixed.Records)
	}
	if check := indexLangSummary(t, indexLangRun(t, res, idxsvc.Request{Action: "check"})); check.Stale {
		t.Fatalf("check after fix = %+v, want fresh", check)
	}
}

// EOF: "ext_index_languages_test.go"
