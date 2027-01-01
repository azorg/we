// File: "ext_index_more_decl_test.go"

package cmd

import (
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

func indexMoreDeclRecords(t *testing.T, provider string, files map[string]string) []idxsvc.Record {
	t.Helper()
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	for path, source := range files {
		indexLangWriteFile(t, ws, path, source)
	}
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-"+provider)
	res := indexLangLoad(t, ws, dir, provider)
	out := indexLangRun(t, res, idxsvc.Request{Action: "build"})
	summary := indexLangSummary(t, out)
	if summary.Files != len(files) || out.Partial || len(out.Providers) != 1 ||
		out.Providers[0].Status != idxsvc.StatusComplete {
		t.Errorf("%s build = %+v, partial=%t; want %d complete files", provider, summary, out.Partial, len(files))
	}
	return indexLangRun(t, res, idxsvc.Request{Action: "export", Limit: 50}).Records
}

func indexMoreDeclRecord(t *testing.T, records []idxsvc.Record, path, name, kind, language string, line int) {
	t.Helper()
	count := 0
	for _, rec := range records {
		if rec.Path == path && rec.Name == name && rec.Kind == kind {
			count++
			if rec.Language != language || rec.Status != idxsvc.StatusComplete ||
				(line > 0 && (rec.Start != line || rec.End != line)) {
				t.Errorf("unexpected record: %+v (want language %s, complete, line %d if nonzero)", rec, language, line)
			}
		}
	}
	if count != 1 {
		t.Errorf("%s: found %d %s records for %q, want one", path, count, kind, name)
	}
}

func TestExtIndexRustItemKinds(t *testing.T) {
	const path = "rs_items.rs"
	records := indexMoreDeclRecords(t, "rust", map[string]string{path: `pub type Alias = Vec<i32>;
pub const COUNT: usize = 1;
static GLOBAL: i32 = 2;
pub union Bits { a: u32, b: f32 }
macro_rules! my_macro { () => {} }
pub struct Kept;
pub fn kept() {}
`})
	for i, item := range [][2]string{
		{"Alias", "type"}, {"COUNT", "const"}, {"GLOBAL", "var"}, {"Bits", "union"},
		{"my_macro", "macro"}, {"Kept", "struct"}, {"kept", "func"},
	} {
		indexMoreDeclRecord(t, records, path, item[0], item[1], "rust", i+1)
	}
}

func TestExtIndexDocsExtensions(t *testing.T) {
	const man = ".TH TOOL 2 \"2026-01-01\"\n.SH NAME\ntool \\- demo\n"
	records := indexMoreDeclRecords(t, "docs", map[string]string{
		"GUIDE.markdown": "# Guide\n\n## Install\n",
		"components.mdx": "# Components\n\n<Note tone={\"info\"}>\n  <Badge />\n</Note>\n\n## Usage\n",
		"tool.2":         man,
		"tool.4":         ".TH TOOL 4\n.SH NAME\n",
		"tool.6":         ".TH TOOL 6\n.SH NAME\n",
		"tool.9":         ".TH TOOL 9\n.SH NAME\n",
	})
	indexMoreDeclRecord(t, records, "GUIDE.markdown", "Guide", "doc", "markdown", 0)
	indexMoreDeclRecord(t, records, "GUIDE.markdown", "Install", "section", "markdown", 0)
	indexMoreDeclRecord(t, records, "components.mdx", "Components", "doc", "markdown", 0)
	indexMoreDeclRecord(t, records, "components.mdx", "Usage", "section", "markdown", 0)
	indexMoreDeclRecord(t, records, "tool.2", `.TH TOOL 2 "2026-01-01"`, "doc", "man", 0)
	for _, section := range []string{"4", "6", "9"} {
		indexMoreDeclRecord(t, records, "tool."+section, ".TH TOOL "+section, "doc", "man", 0)
	}
}

func TestExtIndexPythonStubs(t *testing.T) {
	const path = "stub.pyi"
	records := indexMoreDeclRecords(t, "python", map[string]string{
		path: "def helper(x: int) -> int: ...\nclass Shape: ...\n",
	})
	indexMoreDeclRecord(t, records, path, "helper", "func", "python", 1)
	indexMoreDeclRecord(t, records, path, "Shape", "class", "python", 2)
}

func TestExtIndexCFamilyHeaders(t *testing.T) {
	records := indexMoreDeclRecords(t, "c-family", map[string]string{
		"geom.hh":  "struct Point { int x; };\nint helper(int a);\n",
		"util.hxx": "int utility(int a);\n",
		"shared.h": "int shared(int a);\n",
		"api.h++":  "struct Five {};\n",
		"impl.c++": "int impl() { return 0; }\n",
	})
	indexMoreDeclRecord(t, records, "geom.hh", "Point", "struct", "cpp", 1)
	indexMoreDeclRecord(t, records, "geom.hh", "helper", "prototype", "cpp", 2)
	indexMoreDeclRecord(t, records, "util.hxx", "utility", "prototype", "cpp", 1)
	indexMoreDeclRecord(t, records, "shared.h", "shared", "prototype", "c-family", 1)
	indexMoreDeclRecord(t, records, "api.h++", "Five", "struct", "cpp", 1)
	indexMoreDeclRecord(t, records, "impl.c++", "impl", "func", "cpp", 1)
}

// EOF: "ext_index_more_decl_test.go"
