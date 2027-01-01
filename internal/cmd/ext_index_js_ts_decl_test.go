// File: "ext_index_js_ts_decl_test.go"

package cmd

import (
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

type indexJSTSRecord struct {
	path, language, kind, name string
	start, end                 int
}

func indexJSTSAssertRecords(t *testing.T, files map[string]string, want []indexJSTSRecord) {
	t.Helper()
	home, ws := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	for path, content := range files {
		indexLangWriteFile(t, ws, path, content)
	}
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-js-ts")
	res := indexLangLoad(t, ws, dir, "js-ts")
	build := indexLangRun(t, res, idxsvc.Request{Action: "build"})
	if summary := indexLangSummary(t, build); summary.Files != len(files) {
		t.Errorf("build files = %d, want %d", summary.Files, len(files))
	}
	if build.Partial || len(build.Providers) != 1 || build.Providers[0].Status != idxsvc.StatusComplete {
		t.Fatalf("build providers = %+v, partial=%t", build.Providers, build.Partial)
	}
	out := indexLangRun(t, res, idxsvc.Request{Action: "export", Limit: 50})
	for _, rec := range out.Records {
		got := indexJSTSRecord{rec.Path, rec.Language, rec.Kind, rec.Name, rec.Start, rec.End}
		if rec.Provider != "js-ts" || rec.Status != idxsvc.StatusComplete {
			t.Errorf("unexpected record provider or status: %+v", rec)
		}
		found := false
		for _, expected := range want {
			if got == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("unexpected record: %+v", got)
		}
	}
	for _, expected := range want {
		found := false
		for _, rec := range out.Records {
			if expected == (indexJSTSRecord{rec.Path, rec.Language, rec.Kind, rec.Name, rec.Start, rec.End}) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing record: %+v", expected)
		}
	}
	if len(out.Records) != len(want) {
		t.Errorf("record count = %d, want %d", len(out.Records), len(want))
	}
}

func TestExtIndexJSTSDeclarations(t *testing.T) {
	indexJSTSAssertRecords(t, map[string]string{
		"ns.ts": `export namespace Geometry {
  export function area(r: number): number { return r * r; }
  export interface Shape { }
  export class Circle implements Shape { }
}
export function after(): void {}
`,
		"module.ts": `declare module "pkg" {
  export function load(): void;
}
namespace A.B.C {
  export namespace Nested {
    export type Value = number;
    export class Box { open() {} }
  }
}
`,
	}, []indexJSTSRecord{
		{"ns.ts", "ts", "namespace", "Geometry", 1, 5},
		{"ns.ts", "ts", "func", "area", 2, 2},
		{"ns.ts", "ts", "interface", "Shape", 3, 3},
		{"ns.ts", "ts", "class", "Circle", 4, 4},
		{"ns.ts", "ts", "func", "after", 6, 6},
		{"module.ts", "ts", "namespace", "pkg", 1, 3},
		{"module.ts", "ts", "func", "load", 2, 2},
		{"module.ts", "ts", "namespace", "A.B.C", 4, 9},
		{"module.ts", "ts", "namespace", "Nested", 5, 8},
		{"module.ts", "ts", "type", "Value", 6, 6},
		{"module.ts", "ts", "class", "Box", 7, 7},
		{"module.ts", "ts", "method", "open", 7, 7},
	})
}

func TestExtIndexJSTSExpressions(t *testing.T) {
	indexJSTSAssertRecords(t, map[string]string{
		"fexpr.js": `export const fnExpr = function innerName(x) { return x; };
module.exports = function exported(x) { return x; };
class C {
  #priv() {}
  run() {}
}
exports.x = function named(x) { return x; };
`,
	}, []indexJSTSRecord{
		{"fexpr.js", "js", "func", "fnExpr", 1, 1},
		{"fexpr.js", "js", "func", "exported", 2, 2},
		{"fexpr.js", "js", "class", "C", 3, 6},
		{"fexpr.js", "js", "method", "#priv", 4, 4},
		{"fexpr.js", "js", "method", "run", 5, 5},
		{"fexpr.js", "js", "func", "named", 7, 7},
	})
}

func TestExtIndexJSTSExtensions(t *testing.T) {
	indexJSTSAssertRecords(t, map[string]string{
		"App.tsx":      "export function App() { return null; }\n",
		"Widget.jsx":   "export function Widget() { return <div />; }\n",
		"module.mts":   "export function load(): void {}\n",
		"commonjs.cts": "export function save(): void {}\n",
	}, []indexJSTSRecord{
		{"App.tsx", "ts", "func", "App", 1, 1},
		{"Widget.jsx", "js", "func", "Widget", 1, 1},
		{"module.mts", "ts", "func", "load", 1, 1},
		{"commonjs.cts", "ts", "func", "save", 1, 1},
	})
}

func TestExtIndexJSTSImmediatelyInvokedExpressions(t *testing.T) {
	indexJSTSAssertRecords(t, map[string]string{
		"iife.js": `const count = function getCount() { return 42; }();
module.exports = function answer() { return 42; }();
const f = function g() {};
module.exports = function h() {};
`,
	}, []indexJSTSRecord{
		{"iife.js", "js", "func", "f", 3, 3},
		{"iife.js", "js", "func", "h", 4, 4},
	})
}

func TestExtIndexJSTSXTags(t *testing.T) {
	t.Run("tsx", func(t *testing.T) {
		indexJSTSAssertRecords(t, map[string]string{
			"App.tsx": `export function App() { return <div></div>; }
export class Page {
  render() { return <main title="</main>"><span>OK</span><br /></main>; }
}
`,
		}, []indexJSTSRecord{
			{"App.tsx", "ts", "func", "App", 1, 1},
			{"App.tsx", "ts", "class", "Page", 2, 4},
			{"App.tsx", "ts", "method", "render", 3, 3},
		})
	})
	t.Run("jsx", func(t *testing.T) {
		indexJSTSAssertRecords(t, map[string]string{
			"Badge.jsx": `export function Badge(){return <b>OK</b>;}
export class Panel {
  render() { return <div><a href='/docs'>Docs</a></div>; }
}
`,
		}, []indexJSTSRecord{
			{"Badge.jsx", "js", "func", "Badge", 1, 1},
			{"Badge.jsx", "js", "class", "Panel", 2, 4},
			{"Badge.jsx", "js", "method", "render", 3, 3},
		})
	})
}

// EOF: "ext_index_js_ts_decl_test.go"
