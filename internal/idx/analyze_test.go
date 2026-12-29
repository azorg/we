// File: "analyze_test.go"

package idx

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/azorg/we/internal/ext-idx"
)

func TestClassifySource(t *testing.T) {
	for _, tc := range []struct{ path, prefix, want string }{
		{"a.go", "", "go"}, {"a.md", "", "doc"}, {"a.5", "", "doc"},
		{"a.c", "", "c"}, {"a.H", "namespace a {}", "c-family"}, {"a.hpp", "", "cpp"},
		{"a.cc", "", "cpp"}, {"a.cxx", "", "cpp"}, {"a.cpp", "", "cpp"},
		{"a.cs", "", "csharp"}, {"a.rs", "", "rust"}, {"a.lua", "", "lua"},
		{"a.py", "#!/bin/bash", "python"}, {"a.d.ts", "", "ts"},
		{"a.js", "", "js"}, {"a.mjs", "", "js"}, {"a.cjs", "", "js"},
		{"a.sh", "#!/bin/sh", "bash"}, {"a.bash", "", "bash"},
		{"tool", "#!/bin/bash\n", "bash"}, {"tool", "#!/usr/bin/env bash\r\n", "bash"},
		{"tool", "#!/usr/bin/env -S bash -e", "bash"},
		{"tool", "#!/usr/bin/env bash -e", ""},
		{"tool", "#!/bin/sh", ""}, {"tool", "#!/usr/bin/env bashful", ""},
		{"tool", "#!/bin/bash " + strings.Repeat("x", 256), ""},
		{"tool.xyz", "#!/bin/bash", ""}, {"tool", "#!", ""},
	} {
		if got := classifySource(tc.path, tc.prefix); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestDecodeAnalysis(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		partial   bool
		rows      int
	}{
		{"empty", `{"version":1,"status":"complete","rows":[]}`, false, 0},
		{"partial", `{"version":1,"status":"partial","rows":[["func","Café","",1,2]]}`, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeAnalysis([]byte(tc.raw), "python", 2, 1024, 1)
			if err != nil || got.partial != tc.partial || len(got.rows) != tc.rows {
				t.Fatalf("got %+v, error %v", got, err)
			}
			if tc.rows > 0 && got.rows[0] != (analysisRow{kind: "func", name: "Café", start: 1, end: 2}) {
				t.Fatalf("unexpected row: %+v", got.rows[0])
			}
		})
	}
}

func TestAnalysisReplyLimits(t *testing.T) {
	if maxAnalysisRows != 100000 || idxlua.MaxRows != 100000 ||
		maxAnalysisReplyBytes != 64<<20 || idxlua.MaxReplyBytes != 64<<20 {
		t.Fatal("host and analyzer reply budgets must agree")
	}
	const prefix = `{"version":1,"status":"complete","rows":[`
	const row = `["func","f","",1,1]`
	const suffix = `]}`
	for _, n := range []int{maxAnalysisRows - 1, maxAnalysisRows, maxAnalysisRows + 1} {
		raw := []byte(prefix + strings.Repeat(row+",", n-1) + row + suffix)
		got, err := decodeAnalysis(raw, "python", 1, maxAnalysisReplyBytes, maxAnalysisRows)
		if n <= maxAnalysisRows {
			if err != nil || got.partial || len(got.rows) != n {
				t.Fatalf("%d rows: decoded %d, partial=%v, error %v", n, len(got.rows), got.partial, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "row count limit") || len(got.rows) != 0 {
			t.Fatalf("%d rows: decoded %d, error %v", n, len(got.rows), err)
		}
	}
	const empty = prefix + suffix
	if _, err := decodeAnalysis([]byte(empty), "python", 1, len(empty), maxAnalysisRows); err != nil {
		t.Fatalf("reply at byte limit: %v", err)
	}
	if _, err := decodeAnalysis([]byte(empty+" "), "python", 1, len(empty), maxAnalysisRows); err == nil || !strings.Contains(err.Error(), "reply size limit") {
		t.Fatalf("reply over byte limit: %v", err)
	}
}

func TestBuildLargeSourceAndSizeLimit(t *testing.T) {
	if MaxStoreBytes != 1024*1024*1024 || MaxSourceBytes != 32<<20 || MaxDocBytes != 32<<20 {
		t.Fatal("unexpected Linux index budgets")
	}
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	const file = "large.h"
	writeFile(t, root, file, "/*"+strings.Repeat("x", 4<<20)+"*/\n#define Probe 1\n")
	idx, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Files) != 1 || idx.Files[0].Partial || len(idx.Decls) != 1 || idx.Decls[0].Name != "Probe" {
		t.Fatalf("large header was not indexed completely: files=%+v decls=%+v", idx.Files, idx.Decls)
	}
	// Truncate past the limit without allocating or writing another large buffer.
	// #nosec G304 -- test fixture under t.TempDir.
	if err := os.Truncate(filepath.Join(root, file), MaxSourceBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(root); err == nil || !strings.Contains(err.Error(), `"large.h" (c-family)`) ||
		!strings.Contains(err.Error(), "file size limit") || !strings.Contains(err.Error(), strconv.Itoa(MaxSourceBytes)) {
		t.Fatalf("Build over file size limit: %v", err)
	}
	if saved, err := Load(root); err != nil || len(saved.Decls) != 1 || saved.Decls[0].Name != "Probe" {
		t.Fatalf("previous snapshot lost after size refusal: %v", err)
	}
}

func TestBuildAnalyzerLimitDiagnostic(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "deep.c", strings.Repeat("(", 4096+1))
	idx, err := Build(root)
	if idx != nil || err == nil || !strings.Contains(err.Error(), `"deep.c" (c)`) ||
		!strings.Contains(err.Error(), "delimiter nesting limit") {
		t.Fatalf("expected C lexer limit refusal and no snapshot, got %v, %v", idx, err)
	}
}

func TestRejectAnalysis(t *testing.T) {
	const good = `{"version":1,"status":"complete","rows":[]}`
	const prefix = `{"version":1,"status":"complete","rows":[`
	const row = `["func","example","",1,2]`
	for _, tc := range []struct{ name, raw string }{
		{"missing", `{}`}, {"null", `null`}, {"trailing", good + `[]`},
		{"version", `{"version":2,"status":"complete","rows":[]}`},
		{"status", `{"version":1,"status":"unknown","rows":[]}`},
		{"duplicate", `{"version":1,"status":"partial","status":"complete","rows":[]}`},
		{"extra", `{"version":1,"status":"complete","rows":[],"path":"x"}`},
		{"null rows", `{"version":1,"status":"complete","rows":null}`},
		{"encoding", good + string([]byte{0xff})}, {"size", good + strings.Repeat(" ", 1024)},
		{"count", prefix + row + "," + row + `]}`},
		{"language", prefix + `["macro","f","",1,1]]}`},
		{"fraction", prefix + `["func","f","",1.5,2]]}`},
		{"bounds", prefix + `["func","f","",1,3]]}`},
		{"inverted", prefix + `["func","f","",2,1]]}`},
		{"empty name", prefix + `["func","","",1,1]]}`},
		{"null owner", prefix + `["func","f",null,1,1]]}`},
		{"nested field", prefix + `["func",["f"],"",1,1]]}`},
		{"nested row", prefix + `{"name":"f"}]}`},
		{"wrong shape", prefix + `["func","f","",1,1,2]]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeAnalysis([]byte(tc.raw), "python", 2, 1024, 1)
			if err == nil || len(got.rows) != 0 {
				t.Fatalf("invalid reply accepted: %+v, error %v", got, err)
			}
		})
	}
}

func TestPolyglotCorpus(t *testing.T) {
	data, err := os.ReadFile("testdata/polyglot/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Lang, Case, Path, Src string
		Want                  []json.RawMessage
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	paths := make(map[string]bool)
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	for _, tc := range cases {
		key := tc.Lang + ":" + tc.Case
		if !filepath.IsLocal(tc.Path) || seen[key] || paths[tc.Path] {
			t.Fatalf("invalid corpus entry: %s", tc.Path)
		}
		seen[key], paths[tc.Path] = true, true
		path := filepath.Join(root, tc.Path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(tc.Src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range strings.Fields("go md c cpp csharp rust bash lua python js ts") {
		for _, scenario := range strings.Fields("basic complex negative partial") {
			if !seen[lang+":"+scenario] {
				t.Fatalf("missing %s/%s", lang, scenario)
			}
		}
	}
	if len(cases) != 44 {
		t.Fatalf("unexpected size: %d", len(cases))
	}
	index, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	metas := make(map[string]FileMeta, len(index.Files))
	for _, f := range index.Files {
		metas[f.Path] = f
	}
	for _, tc := range cases {
		got := classifySource(tc.Path, tc.Src)
		want := tc.Lang
		if want == "md" {
			want = "doc"
		} else if filepath.Ext(tc.Path) == ".h" {
			want = "c-family"
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", tc.Path, got, want)
		}
		meta, ok := metas[tc.Path]
		if !ok {
			t.Fatalf("%s: missing from indexed files", tc.Path)
		}
		wantPartial := tc.Case == "partial" && tc.Lang != "md"
		if meta.Kind != want || meta.Partial != wantPartial {
			t.Errorf("%s: kind=%q partial=%v, want kind=%q partial=%v", tc.Path, meta.Kind, meta.Partial, want, wantPartial)
		}
		rows := make([][5]any, 0)
		if tc.Lang == "md" {
			for _, s := range index.Sections {
				if s.Path == tc.Path {
					rows = append(rows, [5]any{"section", s.Title, strconv.Itoa(s.Level), s.Start, s.End})
				}
			}
		} else {
			for _, d := range index.Decls {
				if d.File == tc.Path {
					rows = append(rows, [5]any{d.Kind, d.Name, d.Recv, d.Line, d.End})
				}
			}
		}
		actual, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		expected, err := json.Marshal(tc.Want)
		if err != nil {
			t.Fatal(err)
		}
		if string(actual) != string(expected) {
			t.Errorf("%s: got %s, want %s", tc.Path, actual, expected)
		}
		fileResp, fileErr := Run(root, "file", tc.Path, 50)
		if wantPartial {
			if !errors.Is(fileErr, ErrPartial) || len(fileResp.Hits) != 0 {
				t.Errorf("%s: file query err=%v hits=%d, want partial refusal", tc.Path, fileErr, len(fileResp.Hits))
			}
			continue
		}
		if fileErr != nil {
			t.Errorf("%s: file query: %v", tc.Path, fileErr)
			continue
		}
		for _, hit := range fileResp.Hits {
			if hit.Path != tc.Path {
				t.Errorf("%s: file query returned foreign path %q", tc.Path, hit.Path)
			}
		}
	}
	refsResp, err := Run(root, "refs", "Probe", MaxLimit)
	if err != nil {
		t.Fatalf("refs query: %v", err)
	}
	wantRefs := make(map[string]int)
	for _, tc := range cases {
		for i, line := range strings.Split(tc.Src, "\n") {
			if strings.Contains(line, "Probe") {
				wantRefs[tc.Path+":"+strconv.Itoa(i+1)]++
			}
		}
	}
	gotRefs := make(map[string]int)
	for _, hit := range refsResp.Hits {
		gotRefs[hit.Path+":"+strconv.Itoa(hit.Line)]++
	}
	if len(refsResp.Hits) != refsResp.Count || len(gotRefs) != len(wantRefs) {
		t.Errorf("refs lines: got %d hits in %d places, want %d places", len(refsResp.Hits), len(gotRefs), len(wantRefs))
	}
	for key, count := range wantRefs {
		if gotRefs[key] != count {
			t.Errorf("refs %s: got %d, want %d", key, gotRefs[key], count)
		}
	}
}

func TestSymbolQueryExcludesDocumentHeadings(t *testing.T) {
	index := &Index{
		Decls: []Decl{{Name: "Probe", File: "a.go", Line: 2}, {Name: "ProbeExtra", File: "b.go", Line: 2}},
		Docs:  []Doc{{Path: "guide.md", Title: "Probe Manual", Lines: 1}},
	}
	if hits := Sym(index, "Probe", 20); len(hits) != 1 || hits[0].Path != "a.go" {
		t.Fatalf("expected only the exact symbol, got %+v", hits)
	}
	if hits := Sym(index, "Prob", 20); len(hits) != 2 {
		t.Fatalf("expected both symbols via substring fallback, got %+v", hits)
	}
	if hits := Sym(index, "Manual", 20); len(hits) != 0 {
		t.Fatalf("headings must not appear as symbols: %+v", hits)
	}
	if hits := Search(index, "Manual", 20); len(hits) != 1 || hits[0].Path != "guide.md" {
		t.Fatalf("expected the document in search, got %+v", hits)
	}
}

func TestBashAnalyzerLimits(t *testing.T) {
	script, err := idxlua.NewBash()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if raw, err := script.Analyze(ctx, "ok() { :; }"); !errors.Is(err, context.Canceled) || len(raw) != 0 {
		t.Fatalf("cancelled analysis returned %q, %v", raw, err)
	}
	for _, source := range []string{strings.Repeat("x", MaxSourceBytes+1), "\xff", strings.Repeat("ok() { :; }\n", idxlua.MaxRows+1)} {
		if raw, err := script.Analyze(t.Context(), source); err == nil || len(raw) != 0 {
			t.Fatalf("invalid input returned %d bytes, error %v", len(raw), err)
		}
	}
	for _, tc := range []struct {
		source  string
		partial bool
		rows    int
	}{
		{strings.Repeat("x", 65536), false, 0},
		{"ok() { :; }\nbroken() {", true, 1},
		{"ok() { :; }\ncat <<END\nunterminated", true, 1},
		{"f(){ :; }\n", false, 1},
		{"f() {\n  echo }\n  :\n}\n", false, 1},
		{"cat <<<word\nf() { :; }\n", false, 1},
		{"cat <<A <<B\nB\nA\nfake() { :; }\nB\nreal() { :; }\n", false, 1},
		{"source \"./lib.sh\"\n", false, 1},
		{"source \"./a\".sh\n", false, 0},
		{"ok() { :; }\n", false, 1},
	} {
		raw, err := script.Analyze(t.Context(), tc.source)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeAnalysis(raw, "bash", countLines([]byte(tc.source)), idxlua.MaxReplyBytes, idxlua.MaxRows)
		if err != nil || got.partial != tc.partial || len(got.rows) != tc.rows {
			t.Fatalf("unexpected analysis for %q: %+v, %v", tc.source[:min(80, len(tc.source))], got, err)
		}
		if strings.Contains(tc.source, "echo }") && got.rows[0].end != 4 {
			t.Fatalf("argument brace closed function: %+v", got.rows[0])
		}
		if strings.Contains(tc.source, "fake()") && got.rows[0].name != "real" {
			t.Fatalf("heredoc produced a false symbol: %+v", got.rows[0])
		}
	}
}

// EOF: "analyze_test.go"
