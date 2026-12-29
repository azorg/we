// File: "idx_languages_integration_test.go"

package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idx"
	"github.com/azorg/we/internal/tools"
)

// TestMain_IdxLanguagesIntegration checks every supported language through
// the working SQLite index, CLI, agent tool and MCP interfaces.
func TestMain_IdxLanguagesIntegration(t *testing.T) {
	cases := []struct {
		name      string
		path      string
		source    string
		wantKind  string
		wantStart int
		wantEnd   int
		wantLine  int
		wantText  string
		doc       bool
	}{
		{"go", "a.go", "package demo\n\nfunc Probe() {}\n", "func", 3, 3, 3, "a.go:3-3: func Probe", false},
		{"c", "a.c", "int Probe(void) { return 0; }\n", "func", 1, 1, 1, "a.c:1-1: func Probe", false},
		{"cpp", "a.cpp", "int Probe() { return 0; }\n", "func", 1, 1, 1, "a.cpp:1-1: func Probe", false},
		{"csharp", "a.cs", "class Example {\n    public void Probe() {}\n}\n", "method", 2, 2, 2, "a.cs:2-2: method (Example).Probe", false},
		{"rust", "a.rs", "pub fn Probe() {}\n", "func", 1, 1, 1, "a.rs:1-1: func Probe", false},
		{"lua", "a.lua", "function Probe() end\n", "func", 1, 1, 1, "a.lua:1-1: func Probe", false},
		{"python", "a.py", "def Probe():\n    pass\n", "func", 1, 2, 1, "a.py:1-2: func Probe", false},
		{"javascript", "a.js", "function Probe() {}\n", "func", 1, 1, 1, "a.js:1-1: func Probe", false},
		{"typescript", "a.ts", "function Probe(): void {}\n", "func", 1, 1, 1, "a.ts:1-1: func Probe", false},
		{"bash", "a.sh", "Probe() { :; }\n", "func", 1, 1, 1, "a.sh:1-1: func Probe", false},
		{"markdown", "a.md", "# Probe\n\nBody.\n", "doc", 1, 3, 1, "no matches", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("WEIDX_CACHE", t.TempDir())
			if err := os.WriteFile(filepath.Join(root, tc.path), []byte(tc.source), 0o644); err != nil {
				t.Fatal(err)
			}

			// CLI build must use the analyzer-backed SQLite index.
			if code, out, errOut := runMainWithIO(t, "", "idx", "build", "--root", root); code != 0 || errOut != "" {
				t.Fatalf("build: code=%d out=%q err=%q", code, out, errOut)
			}

			// CLI sym: declarations for code formats, no matches for Markdown headings.
			code, out, errOut := runMainWithIO(t, "", "idx", "sym", "Probe", "--root", root, "--json")
			var sym idx.Response
			if err := json.Unmarshal([]byte(out), &sym); err != nil {
				t.Fatalf("decode sym JSON: %v; out=%q", err, out)
			}
			if errOut != "" {
				t.Fatalf("sym stderr = %q", errOut)
			}
			if tc.doc {
				if code != 1 || sym.Count != 0 || len(sym.Hits) != 0 {
					t.Fatalf("sym Markdown = code %d, %+v; want no matches", code, sym)
				}
			} else {
				if code != 0 || sym.Count != 1 || len(sym.Hits) != 1 {
					t.Fatalf("sym = code %d, %+v; want one hit", code, sym)
				}
				hit := sym.Hits[0]
				if hit.Path != tc.path || hit.Name != "Probe" || hit.Kind != tc.wantKind ||
					hit.Start != tc.wantStart || hit.End != tc.wantEnd {
					t.Fatalf("sym hit = %+v; want %s Probe %s %d-%d", hit, tc.path, tc.wantKind, tc.wantStart, tc.wantEnd)
				}
			}

			// CLI refs is literal line-based search over indexed text.
			code, out, errOut = runMainWithIO(t, "", "idx", "refs", "Probe", "--root", root, "--json")
			var refs idx.Response
			if err := json.Unmarshal([]byte(out), &refs); err != nil {
				t.Fatalf("decode refs JSON: %v; out=%q", err, out)
			}
			if code != 0 || errOut != "" || refs.Count != 1 || len(refs.Hits) != 1 ||
				refs.Hits[0].Path != tc.path || refs.Hits[0].Line != tc.wantLine {
				t.Fatalf("refs = code %d, %+v, stderr=%q; want %s:%d", code, refs, errOut, tc.path, tc.wantLine)
			}

			// CLI file returns declarations for code or the document entry for Markdown.
			code, out, errOut = runMainWithIO(t, "", "idx", "file", tc.path, "--root", root, "--json")
			var fileResp idx.Response
			if err := json.Unmarshal([]byte(out), &fileResp); err != nil {
				t.Fatalf("decode file JSON: %v; out=%q", err, out)
			}
			if code != 0 || errOut != "" || fileResp.Count == 0 {
				t.Fatalf("file %s = code %d, %+v, stderr=%q", tc.path, code, fileResp, errOut)
			}
			found := false
			for _, hit := range fileResp.Hits {
				if hit.Path != tc.path {
					continue
				}
				if tc.doc && hit.Kind == "doc" {
					found = true
				}
				if !tc.doc && hit.Name == "Probe" && hit.Kind == tc.wantKind {
					found = true
				}
			}
			if !found {
				t.Fatalf("file %s = %+v; missing expected %s record", tc.path, fileResp.Hits, tc.name)
			}

			// Agent tool shares the same index and output semantics.
			reg := tools.NewBuiltins()
			toolInput, err := json.Marshal(map[string]any{"action": "sym", "query": "Probe"})
			if err != nil {
				t.Fatal(err)
			}
			res, err := reg.Execute(t.Context(), root, "idx", toolInput)
			if err != nil {
				t.Fatalf("tool idx: %v", err)
			}
			if tc.doc {
				if res.IsError || res.Output != "no matches" {
					t.Fatalf("tool sym Markdown = %+v; want no matches", res)
				}
			} else {
				if res.IsError || res.Output != tc.wantText {
					t.Fatalf("tool sym = %+v; want %q", res, tc.wantText)
				}
			}

			// MCP bridge symbol tool must match the CLI/tool path.
			mcpInput := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"symbol","arguments":{"name":"Probe"}}}` + "\n"
			code, out, errOut = runMainWithIO(t, mcpInput, "idx", "mcp", "--root", root)
			if code != 0 || errOut != "" {
				t.Fatalf("idx mcp: code=%d out=%q err=%q", code, out, errOut)
			}
			var mcpResp struct {
				Result struct {
					IsError bool `json:"isError"`
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &mcpResp); err != nil {
				t.Fatalf("decode MCP response: %v; out=%q", err, out)
			}
			if mcpResp.Result.IsError || len(mcpResp.Result.Content) != 1 {
				t.Fatalf("MCP sym = %+v; want successful text", mcpResp.Result)
			}
			if tc.doc {
				if mcpResp.Result.Content[0].Text != "no matches" {
					t.Fatalf("MCP sym Markdown = %q; want no matches", mcpResp.Result.Content[0].Text)
				}
			} else {
				if mcpResp.Result.Content[0].Text != tc.wantText {
					t.Fatalf("MCP sym = %q; want %q", mcpResp.Result.Content[0].Text, tc.wantText)
				}
			}
		})
	}
}

// EOF: "idx_languages_integration_test.go"
