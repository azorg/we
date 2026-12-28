// File: "analyze_test.go"

package idx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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
		rows := make([][5]any, 0)
		switch tc.Lang {
		case "go":
			for _, d := range index.Decls {
				if d.File == tc.Path {
					rows = append(rows, [5]any{d.Kind, d.Name, d.Recv, d.Line, d.End})
				}
			}
		case "md":
			for _, s := range index.Sections {
				if s.Path == tc.Path {
					rows = append(rows, [5]any{"section", s.Title, strconv.Itoa(s.Level), s.Start, s.End})
				}
			}
		default:
			continue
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

// EOF: "analyze_test.go"
