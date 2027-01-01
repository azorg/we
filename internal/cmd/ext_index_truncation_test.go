// File: "ext_index_truncation_test.go"

package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// TestExtIndexQueryCapSignalsTruncation exercises the reference providers through the facade.
func TestExtIndexQueryCapSignalsTruncation(t *testing.T) {
	for _, tc := range []struct{ provider, suffix, source string }{
		{"bash", ".sh", "Probe() { :; }\n"},
		{"c-family", ".c", "int Probe(void) { return 0; }\n"},
		{"csharp", ".cs", "class Probe {}\n"},
		{"docs", ".txt", "Probe\n"},
		{"go", ".go", "package caps\nfunc Probe() {}\n"},
		{"js-ts", ".js", "function Probe() {}\n"},
		{"kotlin", ".kt", "fun Probe() {}\n"},
		{"lua", ".lua", "function Probe() end\n"},
		{"python", ".py", "def Probe():\n    pass\n"},
		{"rust", ".rs", "fn Probe() {}\n"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			home, ws := setupIndexCapTest(t)
			for _, dir := range []string{"c", "b", "a"} {
				indexLangWriteFile(t, ws, dir+"/caps-probe"+tc.suffix, tc.source)
			}
			dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-"+tc.provider)
			res := indexLangLoad(t, ws, dir, tc.provider)
			checkIndexCap(t, res, idxsvc.Request{Action: "refs", Query: "Probe"}, 3)
			checkIndexCap(t, res, idxsvc.Request{Action: "search", Query: "probe"}, 3)
			checkIndexCap(t, res, idxsvc.Request{Action: "file", Query: "caps-probe"}, 3)
			if tc.provider == "docs" {
				checkIndexCap(t, res, idxsvc.Request{Action: "docs", Query: "probe"}, 3)
				return
			}
			checkIndexCap(t, res, idxsvc.Request{Action: "sym", Query: "Probe"}, 3)
			checkIndexCap(t, res, idxsvc.Request{Action: "sym", Query: "rob"}, 3)
			if tc.provider == "go" {
				indexLangWriteFile(t, ws, "a/other.go", "package caps\n")
				checkIndexCap(t, res, idxsvc.Request{Action: "map", Query: "caps"}, 3)
			}
		})
	}
}

// TestExtIndexQueryMaxCap checks exactly 500 and overflow at the public maximum.
func TestExtIndexQueryMaxCap(t *testing.T) {
	home, ws := setupIndexCapTest(t)
	var src strings.Builder
	for i := range idxsvc.MaxLimit {
		fmt.Fprintf(&src, "#define Probe%03d %d\n", i, i)
	}
	indexLangWriteFile(t, ws, "a.h", src.String())
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-c-family")
	res := indexLangLoad(t, ws, dir, "c-family")
	for _, action := range []string{"refs", "search", "sym", "file"} {
		t.Run(action, func(t *testing.T) {
			query := "Probe"
			if action == "file" {
				query = ".h"
			}
			req := idxsvc.Request{Action: action, Query: query, Limit: idxsvc.MaxLimit}
			exact := indexLangRun(t, res, req)
			if exact.Partial || exact.Truncated || len(exact.Records) != idxsvc.MaxLimit {
				t.Errorf("exact cap: records=%d partial=%t truncated=%t", len(exact.Records), exact.Partial, exact.Truncated)
			}
			indexLangWriteFile(t, ws, "z.h", "#define ProbeOverflow 1\n")
			over := indexLangRun(t, res, req)
			if over.Partial || !over.Truncated || !reflect.DeepEqual(over.Records, exact.Records) {
				t.Errorf("cap with overflow: records=%d partial=%t truncated=%t", len(over.Records), over.Partial, over.Truncated)
			}
			if err := os.Remove(filepath.Join(ws, "z.h")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestExtIndexQueryCapDedup checks that duplicate and same-line declarations do not displace a distinct hit.
func TestExtIndexQueryCapDedup(t *testing.T) {
	home, ws := setupIndexCapTest(t)
	indexLangWriteFile(t, ws, "a.go", "package caps\nvar ProbeZ, ProbeZ, ProbeA = 1, 2, 3\nvar ProbeB = 4\n")
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-go")
	res := indexLangLoad(t, ws, dir, "go")
	for _, action := range []string{"search", "sym"} {
		checkIndexCap(t, res, idxsvc.Request{Action: action, Query: "Probe"}, 3)
	}
	checkIndexCap(t, res, idxsvc.Request{Action: "file", Query: "a.go"}, 3)
}

// TestExtIndexQueryCapMixed verifies overflow from one provider survives a merged query.
func TestExtIndexQueryCapMixed(t *testing.T) {
	home, ws := setupIndexCapTest(t)
	indexLangWriteFile(t, ws, "a.go", "package caps\nfunc ProbeA() {}\nfunc ProbeB() {}\n")
	indexLangWriteFile(t, ws, "z.rs", "fn Different() {}\n")
	extRoot := filepath.Join(home, "ext")
	goDir := indexLangInstall(t, extRoot, "index-go")
	rustDir := indexLangInstall(t, extRoot, "index-rust")
	res, _ := loadIndexTestExtensions(t, ws, goDir, rustDir)
	if ids := res.indexRegistry.IDs(); !reflect.DeepEqual(ids, []string{"go", "rust"}) {
		t.Fatalf("registered providers = %v", ids)
	}
	checkIndexCap(t, res, idxsvc.Request{Action: "search", Query: "Probe"}, 2)
	checkIndexCap(t, res, idxsvc.Request{Action: "refs", Query: "Probe"}, 2)
}

// setupIndexCapTest isolates the provider install, workspace and store.
func setupIndexCapTest(t *testing.T) (string, string) {
	t.Helper()
	home, ws := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	return home, ws
}

// checkIndexCap compares each bounded result to the prefix of the complete result.
func checkIndexCap(t *testing.T, res *extLoadResult, req idxsvc.Request, count int) {
	t.Helper()
	t.Run(req.Action+"/"+req.Query, func(t *testing.T) {
		req.Limit = count + 1
		all := indexLangRun(t, res, req)
		if all.Partial || all.Truncated || len(all.Records) != count {
			t.Fatalf("complete result = %+v, want %d records", all, count)
		}
		for _, limit := range []int{count, count - 1} {
			req.Limit = limit
			got := indexLangRun(t, res, req)
			if got.Partial || got.Truncated != (limit < count) || !reflect.DeepEqual(got.Records, all.Records[:limit]) {
				t.Errorf("limit=%d: records=%+v partial=%t truncated=%t, want prefix of %d (truncated=%t)",
					limit, got.Records, got.Partial, got.Truncated, count, limit < count)
			}
		}
	})
}

// EOF: "ext_index_truncation_test.go"
