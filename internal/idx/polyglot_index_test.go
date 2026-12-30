// File: "polyglot_index_test.go"

package idx

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/ext-idx"
)

func init() {
	SetSourceAnalyzer(idxlua.NewBuiltin())
}

func TestPolyglotSmallProbe(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	files := map[string]string{
		"a.go":  "package demo\nfunc Probe() {}\n",
		"a.c":   "int Probe(void) { return 0; }\n",
		"a.cpp": "int Probe() { return 0; }\n",
		"a.cs":  "class Example { public void Probe() {} }\n",
		"a.rs":  "pub fn Probe() {}\n",
		"a.lua": "function Probe() end\n",
		"a.py":  "def Probe():\n    pass\n",
		"a.sh":  "Probe() { :; }\n",
		"a.js":  "function Probe() {}\n",
		"a.ts":  "function Probe(): void {}\n",
		"a.md":  "# Probe\n",
		"a.xyz": "Probe\n",
	}
	for rel, content := range files {
		writeFile(t, root, rel, content)
	}
	index, err := Build(root)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, f := range index.Files {
		if f.Path == "a.xyz" {
			t.Errorf("a.xyz must stay outside the index: %+v", f)
		}
	}
	if index.SchemaVersion != SchemaVersion {
		t.Errorf("schema_version = %d, want %d", index.SchemaVersion, SchemaVersion)
	}
	sources := []string{"a.go", "a.c", "a.cpp", "a.cs", "a.rs", "a.lua", "a.py", "a.sh", "a.js", "a.ts"}
	resp, err := Run(root, "sym", "Probe", DefaultLimit)
	if err != nil {
		t.Fatalf("sym Probe: %v", err)
	}
	if resp.Count != len(sources) || len(resp.Hits) != len(sources) {
		t.Fatalf("sym Probe = %d hits, want %d: %+v", resp.Count, len(sources), resp.Hits)
	}
	seen := make(map[string]bool, len(sources))
	for _, hit := range resp.Hits {
		if hit.Name != "Probe" {
			t.Errorf("unexpected symbol name %q", hit.Name)
		}
		if hit.Path == "a.xyz" || hit.Path == "a.md" {
			t.Errorf("unexpected symbol source %q", hit.Path)
		}
		if seen[hit.Path] {
			t.Errorf("duplicate symbol path %q", hit.Path)
		}
		seen[hit.Path] = true
		wantLine := 1
		if hit.Path == "a.go" {
			wantLine = 2
		}
		if hit.Start != wantLine {
			t.Errorf("%s start = %d, want %d", hit.Path, hit.Start, wantLine)
		}
	}
	for _, path := range sources {
		if !seen[path] {
			t.Errorf("missing symbol from %s", path)
		}
	}
	refsResp, err := Run(root, "refs", "Probe", DefaultLimit)
	if err != nil {
		t.Fatalf("refs Probe: %v", err)
	}
	if refsResp.Count != 11 || len(refsResp.Hits) != 11 {
		t.Fatalf("refs Probe = %d lines, want 11: %+v", refsResp.Count, refsResp.Hits)
	}
	for _, hit := range refsResp.Hits {
		if hit.Path == "a.xyz" {
			t.Errorf("refs returned a.xyz: %+v", hit)
		}
		wantLine := 1
		if hit.Path == "a.go" {
			wantLine = 2
		}
		if hit.Line != wantLine {
			t.Errorf("%s ref line = %d, want %d", hit.Path, hit.Line, wantLine)
		}
	}
	docsResp, err := Run(root, "docs", "Probe", DefaultLimit)
	if err != nil {
		t.Fatalf("docs Probe: %v", err)
	}
	if docsResp.Count != 1 || docsResp.Hits[0].Path != "a.md" {
		t.Fatalf("docs Probe = %+v, want only a.md", docsResp.Hits)
	}
	fileResp, err := Run(root, "file", "a.py", DefaultLimit)
	if err != nil {
		t.Fatalf("file a.py: %v", err)
	}
	if fileResp.Count != 1 || fileResp.Hits[0].Path != "a.py" || fileResp.Hits[0].Kind != "func" ||
		fileResp.Hits[0].Name != "Probe" || fileResp.Hits[0].Start != 1 {
		t.Fatalf("file a.py = %+v", fileResp.Hits)
	}
	searchResp, err := Run(root, "search", "Probe", DefaultLimit)
	if err != nil {
		t.Fatalf("search Probe: %v", err)
	}
	if searchResp.Count != 11 {
		t.Fatalf("search Probe = %d hits, want 10 declarations and a.md", searchResp.Count)
	}
	for _, hit := range searchResp.Hits {
		if hit.Path == "a.xyz" {
			t.Errorf("search returned a.xyz: %+v", hit)
		}
	}
}

func TestTargetDirectorySources(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	t.Setenv("WE_IDX_ANALYZERS_DIR", t.TempDir())
	const src = "int indexed_probe(void) { return 0; }\n"
	for _, path := range []string{"source/probe.c", "drivers/target/probe.c", "target/probe.c",
		"target/build/generated.c", "target/vendor/dependency.c", "target/probe.o"} {
		writeFile(t, root, path, src)
	}
	writeFile(t, root, "target/binary.c", "\x00"+src)
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"refs", "sym"} {
		resp, err := Run(root, action, "indexed_probe", DefaultLimit)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"drivers/target/probe.c", "source/probe.c", "target/probe.c"}
		if resp.Count != len(want) || len(resp.Hits) != len(want) {
			t.Fatalf("%s: got %+v, want %v", action, resp.Hits, want)
		}
		for i, hit := range resp.Hits {
			if hit.Path != want[i] || hit.Start != 1 || hit.End != 1 {
				t.Errorf("%s hit %d: got %+v, want %s:1", action, i, hit, want[i])
			}
		}
	}
	writeFile(t, root, "drivers/target/probe.c", "int updated_probe(void) { return 1; }\n")
	if fresh, _, err := Check(root); err != nil || fresh {
		t.Fatalf("check after target edit: fresh=%v err=%v", fresh, err)
	}
	resp, err := Run(root, "sym", "updated_probe", DefaultLimit)
	if err != nil || len(resp.Hits) != 1 || resp.Hits[0].Path != "drivers/target/probe.c" {
		t.Fatalf("target refresh: hits=%+v err=%v", resp.Hits, err)
	}
}

func TestPolyglotBashShebangIndexed(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "tool", "#!/usr/bin/env bash\nProbe() { :; }\n")
	writeFile(t, root, "tool.xyz", "#!/usr/bin/env bash\nProbe() { :; }\n")
	if _, err := Build(root); err != nil {
		t.Fatalf("Build: %v", err)
	}
	resp, err := Run(root, "sym", "Probe", DefaultLimit)
	if err != nil || resp.Count != 1 || resp.Hits[0].Path != "tool" || resp.Hits[0].Start != 2 {
		t.Fatalf("sym Probe shebang: resp=%+v err=%v", resp, err)
	}
	refsResp, err := Run(root, "refs", "Probe", DefaultLimit)
	if err != nil || refsResp.Count != 1 || refsResp.Hits[0].Path != "tool" || refsResp.Hits[0].Line != 2 {
		t.Fatalf("refs Probe shebang: resp=%+v err=%v", refsResp, err)
	}
	writeFile(t, root, "tool", "#!/bin/sh\nProbe() { :; }\n")
	if fresh, _, err := Check(root); err != nil || fresh {
		t.Fatalf("Check after losing shebang = %v, %v; want stale", fresh, err)
	}
	resp, err = Run(root, "sym", "Probe", DefaultLimit)
	if err != nil || resp.Count != 0 {
		t.Fatalf("sym Probe after shebang removal: resp=%+v err=%v", resp, err)
	}
}

func TestPartialStructuralRefusal(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/partial\n\ngo 1.27.0\n")
	writeFile(t, root, "pkg/clean/clean.go", "package clean\nfunc Clean() {}\n")
	writeFile(t, root, "notes.md", "# Notes\n")
	broken := "def kept(): pass\n@tag\nclass Broken:\n    # waiting"
	writeFile(t, root, "broken.py", broken)
	if _, err := Build(root); err != nil {
		t.Fatalf("Build: %v", err)
	}
	index, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var brokenMeta *FileMeta
	for i := range index.Files {
		if index.Files[i].Path == "broken.py" {
			brokenMeta = &index.Files[i]
		}
	}
	if brokenMeta == nil || !brokenMeta.Partial || brokenMeta.Kind != "python" {
		t.Fatalf("broken.py metadata = %+v, want partial python", brokenMeta)
	}
	var rows []Decl
	for _, d := range index.Decls {
		if d.File == "broken.py" {
			rows = append(rows, d)
		}
	}
	if len(rows) != 1 || rows[0].Name != "kept" || rows[0].Line != 1 || rows[0].End != 1 {
		t.Fatalf("broken.py stored rows = %+v, want only confirmed kept:1-1", rows)
	}
	for _, tc := range []struct{ action, query string }{
		{"sym", "kept"}, {"search", "kept"}, {"file", "broken.py"}, {"stats", ""},
	} {
		resp, err := Run(root, tc.action, tc.query, DefaultLimit)
		if !errors.Is(err, ErrPartial) || resp.Count != 0 || len(resp.Hits) != 0 || resp.Stats != nil {
			t.Errorf("%s %q: resp=%+v err=%v, want partial refusal", tc.action, tc.query, resp, err)
			continue
		}
		if strings.Contains(err.Error(), "broken.py") {
			t.Errorf("%s error revealed partial file path: %v", tc.action, err)
		}
	}
	if resp, err := Run(root, "sym", "Missing", DefaultLimit); !errors.Is(err, ErrPartial) || len(resp.Hits) != 0 {
		t.Errorf("sym Missing on partial workspace: resp=%+v err=%v, want partial refusal", resp, err)
	}
	if resp, err := Run(root, "file", "pkg/clean/clean.go", DefaultLimit); err != nil || resp.Count == 0 {
		t.Errorf("file clean.go: resp=%+v err=%v", resp, err)
	}
	if resp, err := Run(root, "docs", "Notes", DefaultLimit); err != nil || resp.Count != 1 || resp.Hits[0].Path != "notes.md" {
		t.Errorf("docs Notes: resp=%+v err=%v", resp, err)
	}
	if resp, err := Run(root, "map", "pkg/clean", DefaultLimit); err != nil || resp.Count != 1 {
		t.Errorf("map pkg/clean: resp=%+v err=%v", resp, err)
	}
	for _, tc := range []struct {
		query string
		line  int
	}{{"kept", 1}, {"Broken", 3}} {
		resp, err := Run(root, "refs", tc.query, DefaultLimit)
		if err != nil || resp.Count != 1 || resp.Hits[0].Path != "broken.py" || resp.Hits[0].Line != tc.line {
			t.Errorf("refs %s: resp=%+v err=%v", tc.query, resp, err)
		}
	}
	var mcpOut strings.Builder
	mcpIn := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"symbol","arguments":{"name":"kept"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"refs","arguments":{"name":"kept"}}}`,
	}, "\n") + "\n"
	if err := ServeMCP(t.Context(), root, "test", strings.NewReader(mcpIn), &mcpOut); err != nil {
		t.Fatalf("ServeMCP: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(mcpOut.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("MCP responses = %d, want 2: %q", len(lines), mcpOut.String())
	}
	var symbolResp struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &symbolResp); err != nil {
		t.Fatalf("decode MCP symbol response: %v", err)
	}
	if !symbolResp.Result.IsError || len(symbolResp.Result.Content) != 1 ||
		!strings.Contains(symbolResp.Result.Content[0].Text, "partial") ||
		strings.Contains(symbolResp.Result.Content[0].Text, "broken.py") {
		t.Errorf("MCP symbol partial refusal = %+v", symbolResp.Result)
	}
	var refsMCP struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &refsMCP); err != nil {
		t.Fatalf("decode MCP refs response: %v", err)
	}
	if refsMCP.Result.IsError || len(refsMCP.Result.Content) != 1 ||
		!strings.Contains(refsMCP.Result.Content[0].Text, "broken.py:1:") {
		t.Errorf("MCP refs on partial file = %+v", refsMCP.Result)
	}
	writeFile(t, root, "broken.py", "def kept(): pass\nclass Broken: pass\n")
	resp, err := Run(root, "sym", "Broken", DefaultLimit)
	if err != nil || resp.Count != 1 || resp.Hits[0].Path != "broken.py" || resp.Hits[0].Start != 2 {
		t.Fatalf("sym after repair: resp=%+v err=%v", resp, err)
	}
	repaired, err := Load(root)
	if err != nil {
		t.Fatalf("Load repaired: %v", err)
	}
	for _, f := range repaired.Files {
		if f.Path == "broken.py" && f.Partial {
			t.Errorf("broken.py stayed partial after repair")
		}
	}
}

func TestAnalyzerFailurePreservesSnapshot(t *testing.T) {
	root := t.TempDir()
	cacheDir := t.TempDir()
	t.Setenv("WEIDX_CACHE", cacheDir)
	writeFile(t, root, "app.py", "def kept(): pass\n")
	if _, err := Build(root); err != nil {
		t.Fatalf("Build: %v", err)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise a real analyzer refusal without generating a file at the row ceiling.
	overLimit := "def " + strings.Repeat("x", 4097) + "(): pass\n"
	writeFile(t, root, "app.py", overLimit)
	if _, err := Build(root); err == nil || !strings.Contains(err.Error(), "field size limit") {
		t.Fatalf("Build: got %v, want analyzer field size refusal", err)
	}
	after, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("cache changed after failed analyzer build")
	}
	if _, err := Run(root, "sym", "kept", DefaultLimit); err == nil {
		t.Fatal("Run succeeded on changed unparseable file")
	}
	afterRun, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	if string(afterRun) != string(before) {
		t.Errorf("cache changed after failed query refresh")
	}
	if fresh, _, err := Check(root); err != nil || fresh {
		t.Errorf("Check = %v, %v; want stale after changed unparseable file", fresh, err)
	}
}

type blockingAnalyzer struct {
	started chan struct{}
}

func (a blockingAnalyzer) Analyze(ctx context.Context, _ string, _ string) ([]byte, error) {
	close(a.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestIndexAnalyzerCancellation(t *testing.T) {
	root := t.TempDir()
	cacheDir := t.TempDir()
	t.Setenv("WEIDX_CACHE", cacheDir)
	writeFile(t, root, "a.py", "def kept(): pass\n")
	fake := blockingAnalyzer{started: make(chan struct{})}
	SetSourceAnalyzer(fake)
	defer SetSourceAnalyzer(idxlua.NewBuiltin())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := RunContext(ctx, root, "map", "", 1)
		result <- err
	}()
	select {
	case <-fake.started:
	case err := <-result:
		t.Fatalf("query returned before analysis: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("analyzer was not called")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("RunContext error = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("query did not stop after cancellation")
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("canceled build published cache files: %v", entries)
	}
}

func TestPolyglotFreshnessLifecycle(t *testing.T) {
	type fixture struct {
		name, ext, oldTemplate, newTemplate, createdTemplate, action string
	}
	fixtures := []fixture{
		{"go", ".go", "package demo\nfunc %s() {}\n", "package demo\nfunc %s() {}\n", "package demo\nfunc %s() {}\n", "sym"},
		{"c", ".c", "int %s(void) { return 0; }\n", "int %s(void) { return 0; }\n", "int %s(void) { return 0; }\n", "sym"},
		{"cpp", ".cpp", "int %s() { return 0; }\n", "int %s() { return 0; }\n", "int %s() { return 0; }\n", "sym"},
		{"csharp", ".cs", "class C { void %s() {} }\n", "class C { void %s() {} }\n", "class C { void %s() {} }\n", "sym"},
		{"rust", ".rs", "pub fn %s() {}\n", "pub fn %s() {}\n", "pub fn %s() {}\n", "sym"},
		{"lua", ".lua", "function %s() end\n", "function %s() end\n", "function %s() end\n", "sym"},
		{"python", ".py", "def %s(): pass\n", "def %s(): pass\n", "def %s(): pass\n", "sym"},
		{"bash", ".sh", "%s() { :; }\n", "%s() { :; }\n", "%s() { :; }\n", "sym"},
		{"js", ".js", "function %s() {}\n", "function %s() {}\n", "function %s() {}\n", "sym"},
		{"ts", ".ts", "function %s(): void {}\n", "function %s(): void {}\n", "function %s(): void {}\n", "sym"},
		{"md", ".md", "# %s\n", "# %s\n", "# %s\n", "docs"},
	}
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "go.mod", "module example.com/fresh\n\ngo 1.27.0\n")
	paths := make(map[string]string, len(fixtures))
	for _, fx := range fixtures {
		path := "src/old" + fx.ext
		paths[fx.name] = path
		oldName := "Freshen" + fx.name + "Old"
		writeFile(t, root, path, strings.Replace(fx.oldTemplate, "%s", oldName, 1))
	}
	if _, err := Build(root); err != nil {
		t.Fatalf("Build: %v", err)
	}
	if fresh, msg, err := Check(root); err != nil || !fresh {
		t.Fatalf("Check after build = %v, %q, %v", fresh, msg, err)
	}
	query := func(t *testing.T, action, name string) (Response, error) {
		t.Helper()
		return Run(root, action, name, DefaultLimit)
	}
	for _, fx := range fixtures {
		t.Run(fx.name, func(t *testing.T) {
			oldName := "Freshen" + fx.name + "Old"
			newName := "Freshen" + fx.name + "Replacement"
			createdName := "Freshen" + fx.name + "Created"
			oldPath := paths[fx.name]
			newPath := "src/moved" + fx.ext
			createdPath := "src/created" + fx.ext
			// Modify.
			writeFile(t, root, oldPath, strings.Replace(fx.newTemplate, "%s", newName, 1))
			if fresh, _, err := Check(root); err != nil || fresh {
				t.Fatalf("Check after modify = %v, %v; want stale", fresh, err)
			}
			resp, err := query(t, fx.action, newName)
			if err != nil || resp.Count != 1 || resp.Hits[0].Path != oldPath {
				t.Fatalf("after modify: resp=%+v err=%v, want %s", resp, err, oldPath)
			}
			if resp, err := query(t, fx.action, oldName); err != nil || resp.Count != 0 {
				t.Fatalf("old name after modify: resp=%+v err=%v", resp, err)
			}
			if fresh, _, err := Check(root); err != nil || !fresh {
				t.Fatalf("Check after refresh = %v, %v; want fresh", fresh, err)
			}
			// Rename.
			fullOld := filepath.Join(root, filepath.FromSlash(oldPath))
			fullNew := filepath.Join(root, filepath.FromSlash(newPath))
			if err := os.Rename(fullOld, fullNew); err != nil {
				t.Fatal(err)
			}
			if fresh, _, err := Check(root); err != nil || fresh {
				t.Fatalf("Check after rename = %v, %v; want stale", fresh, err)
			}
			resp, err = query(t, fx.action, newName)
			if err != nil || resp.Count != 1 || resp.Hits[0].Path != newPath {
				t.Fatalf("after rename: resp=%+v err=%v, want %s", resp, err, newPath)
			}
			if fresh, _, err := Check(root); err != nil || !fresh {
				t.Fatalf("Check after rename refresh = %v, %v; want fresh", fresh, err)
			}
			// Delete.
			if err := os.Remove(fullNew); err != nil {
				t.Fatal(err)
			}
			if fresh, _, err := Check(root); err != nil || fresh {
				t.Fatalf("Check after delete = %v, %v; want stale", fresh, err)
			}
			resp, err = query(t, fx.action, newName)
			if err != nil || resp.Count != 0 {
				t.Fatalf("after delete: resp=%+v err=%v", resp, err)
			}
			if fresh, _, err := Check(root); err != nil || !fresh {
				t.Fatalf("Check after delete refresh = %v, %v; want fresh", fresh, err)
			}
			// Create.
			writeFile(t, root, createdPath, strings.Replace(fx.createdTemplate, "%s", createdName, 1))
			if fresh, _, err := Check(root); err != nil || fresh {
				t.Fatalf("Check after create = %v, %v; want stale", fresh, err)
			}
			resp, err = query(t, fx.action, createdName)
			if err != nil || resp.Count != 1 || resp.Hits[0].Path != createdPath {
				t.Fatalf("after create: resp=%+v err=%v, want %s", resp, err, createdPath)
			}
		})
	}
	loaded, err := Load(root)
	if err != nil || loaded.SchemaVersion != SchemaVersion {
		t.Fatalf("Load final: %+v err=%v", loaded, err)
	}
}

// EOF: "polyglot_index_test.go"
