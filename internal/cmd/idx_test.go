// File: "idx_test.go"

package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idx"
)

// writeCmdIdxFixture creates a Go/Markdown workspace for CLI tests.
func writeCmdIdxFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/cmdfixture\n\ngo 1.27.0\n",
		"pkg/util/util.go": `package util

// Helper returns a normalized value.
func Helper(v string) string { return v }

// Token doc mentions api_key = supersecretvalue.
func Token() string { return "" }
`,
		"docs/guide.md": "# Guide\n\n## Section\n\nText.\n",
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestMain_IdxCLI covers build/check/stats/query subcommands and exit codes.
func TestMain_IdxCLI(t *testing.T) {
	root := writeCmdIdxFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())

	code, out, errOut := runMainWithIO(t, "", "idx", "check", "--root", root)
	if code != 1 || !strings.Contains(out, "missing") {
		t.Fatalf("check before build: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "build", "--root", root, "--json")
	if code != 0 || errOut != "" {
		t.Fatalf("build: code=%d out=%q err=%q", code, out, errOut)
	}
	var buildRep struct {
		Root          string `json:"root"`
		SchemaVersion int    `json:"schema-version"`
		Decls         int    `json:"decls"`
		Docs          int    `json:"docs"`
	}
	if err := json.Unmarshal([]byte(out), &buildRep); err != nil {
		t.Fatalf("build json: %v out=%q", err, out)
	}
	if buildRep.SchemaVersion != idx.SchemaVersion || buildRep.Decls == 0 || buildRep.Docs == 0 {
		t.Errorf("build report = %+v", buildRep)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "check", "--root", root)
	if code != 0 || !strings.Contains(out, "index ok") {
		t.Fatalf("check after build: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "stats", "--root", root, "--json")
	if code != 0 {
		t.Fatalf("stats: code=%d err=%q", code, errOut)
	}
	var st idx.Status
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("stats json: %v out=%q", err, out)
	}
	if st.State != "fresh" || st.SchemaVersion != idx.SchemaVersion || st.Files == 0 {
		t.Errorf("stats = %+v", st)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "stats", "--root", root)
	if code != 0 || !strings.Contains(out, "state:") || !strings.Contains(out, "schema:") {
		t.Errorf("stats text: code=%d out=%q err=%q", code, out, errOut)
	}
	// Query commands.
	code, out, errOut = runMainWithIO(t, "", "idx", "search", "Helper", "--root", root)
	if code != 0 || !strings.Contains(out, "pkg/util/util.go:") || !strings.Contains(out, "func Helper") {
		t.Errorf("search: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "search", "Helper", "--root", root, "--json")
	if code != 0 {
		t.Fatalf("search json: code=%d err=%q", code, errOut)
	}
	var resp idx.Response
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		t.Fatalf("search json decode: %v out=%q", err, out)
	}
	if resp.Action != "search" || resp.Count == 0 || len(resp.Hits) == 0 {
		t.Errorf("search response = %+v", resp)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "sym", "Helper", "--root", root, "--limit", "1")
	if code != 0 || !strings.Contains(out, "func Helper") {
		t.Errorf("sym: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "refs", "Token", "--root", root)
	if code != 0 || !strings.Contains(out, "pkg/util/util.go:") {
		t.Errorf("refs: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(out, "supersecretvalue") || !strings.Contains(out, "[redacted]") {
		t.Errorf("refs redaction: %q", out)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "file", "guide", "--root", root)
	if code != 0 || !strings.Contains(out, "Guide") || !strings.Contains(out, "section Section") {
		t.Errorf("file: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "map", "util", "--root", root)
	if code != 0 || !strings.Contains(out, "pkg/util") {
		t.Errorf("map: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "docs", "guide", "--root", root)
	if code != 0 || !strings.Contains(out, "docs/guide.md") {
		t.Errorf("docs: code=%d out=%q err=%q", code, out, errOut)
	}
	// No hits exits 1 with an explicit message.
	code, out, errOut = runMainWithIO(t, "", "idx", "sym", "NoSuchSymbol", "--root", root)
	if code != 1 || !strings.Contains(out, "no matches") {
		t.Errorf("no hits: code=%d out=%q err=%q", code, out, errOut)
	}
	// Usage and argument errors exit 2.
	code, _, errOut = runMainWithIO(t, "", "idx")
	if code != 2 || !strings.Contains(errOut, "usage:") {
		t.Errorf("no subcommand: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "idx", "bogus")
	if code != 2 || !strings.Contains(errOut, "unknown subcommand") {
		t.Errorf("unknown subcommand: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "idx", "search", "--root", root)
	if code != 2 || !strings.Contains(errOut, "query is required") {
		t.Errorf("missing query: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "idx", "build", "--badflag")
	if code != 2 {
		t.Errorf("bad flag: code=%d err=%q", code, errOut)
	}
}

// TestMain_IdxSymbolDeclarationsOnly distinguishes symbol lookup from search
// for both a Markdown-only title and a title shared with a Go declaration.
func TestMain_IdxSymbolDeclarationsOnly(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	for name, content := range map[string]string{
		"go.mod":    "module example.com/symbolfixture\n\ngo 1.27.0\n",
		"manual.md": "# Manual\n",
		"guide.md":  "# Lookup\n",
		"lookup.go": "package fixture\n\nfunc Lookup() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if code, out, errOut := runMainWithIO(t, "", "idx", "build", "--root", root); code != 0 || errOut != "" {
		t.Fatalf("build: code=%d out=%q err=%q", code, out, errOut)
	}

	for _, tc := range []struct {
		action  string
		tool    string
		query   string
		want    []idx.Hit
		wantMCP string
	}{
		{"search", "search", "Manual", []idx.Hit{{Path: "manual.md", Kind: "doc", Title: "Manual"}}, "manual.md:1-1: doc Manual"},
		{"sym", "symbol", "Manual", nil, "no matches"},
		{"search", "search", "Lookup", []idx.Hit{
			{Path: "lookup.go", Kind: "func", Name: "Lookup"},
			{Path: "guide.md", Kind: "doc", Title: "Lookup"},
		}, "lookup.go:3-3: func Lookup\nguide.md:1-1: doc Lookup"},
		{"sym", "symbol", "Lookup", []idx.Hit{{Path: "lookup.go", Kind: "func", Name: "Lookup"}}, "lookup.go:3-3: func Lookup"},
	} {
		t.Run("CLI/"+tc.action+"/"+tc.query, func(t *testing.T) {
			wantCode := 0
			if len(tc.want) == 0 {
				wantCode = 1
			}
			code, out, errOut := runMainWithIO(t, "", "idx", tc.action, tc.query, "--root", root, "--json")
			if code != wantCode || errOut != "" {
				t.Fatalf("code=%d want=%d out=%q err=%q", code, wantCode, out, errOut)
			}
			var resp idx.Response
			if err := json.Unmarshal([]byte(out), &resp); err != nil {
				t.Fatalf("decode response: %v; out=%q", err, out)
			}
			if resp.Action != tc.action || resp.Query != tc.query || resp.Count != len(tc.want) || len(resp.Hits) != len(tc.want) {
				t.Fatalf("unexpected response: %+v; want %d hits", resp, len(tc.want))
			}
			for i, want := range tc.want {
				got := resp.Hits[i]
				if got.Path != want.Path || got.Kind != want.Kind || got.Name != want.Name || got.Title != want.Title {
					t.Errorf("hit %d = %+v; want path, kind, name and title from %+v", i, got, want)
				}
			}
		})
		t.Run("MCP/"+tc.tool+"/"+tc.query, func(t *testing.T) {
			arg := "query"
			if tc.tool == "symbol" {
				arg = "name"
			}
			input := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":{%q:%q}}}`+"\n", tc.tool, arg, tc.query)
			code, out, errOut := runMainWithIO(t, input, "idx", "mcp", "--root", root)
			if code != 0 || errOut != "" {
				t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
			}
			var resp struct {
				ID     int             `json:"id"`
				Error  json.RawMessage `json:"error"`
				Result struct {
					IsError *bool `json:"isError"`
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(out), &resp); err != nil {
				t.Fatalf("decode response: %v; out=%q", err, out)
			}
			result := resp.Result
			if resp.ID != 1 || len(resp.Error) != 0 || result.IsError == nil || *result.IsError || len(result.Content) != 1 ||
				result.Content[0].Type != "text" || result.Content[0].Text != tc.wantMCP {
				t.Errorf("response = %s; want successful text result %q", out, tc.wantMCP)
			}
		})
	}
}

// TestMain_IdxHelp verifies help entries for the idx applet.
func TestMain_IdxHelp(t *testing.T) {
	for _, args := range [][]string{{"idx", "--help"}, {"help", "idx"}, {"idx", "-h"}} {
		code, out, errOut := runMainWithIO(t, "", args...)
		if code != 0 {
			t.Errorf("%v: code=%d err=%q", args, code, errOut)
			continue
		}
		for _, want := range []string{"we idx", "Usage:", "build", "search", "mcp"} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: missing %q in:\n%s", args, want, out)
			}
		}
	}
}

// TestMain_IdxMCP runs the stdio MCP bridge through the CLI dispatcher.
func TestMain_IdxMCP(t *testing.T) {
	root := writeCmdIdxFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	code, _, errOut := runMainWithIO(t, "", "idx", "build", "--root", root)
	if code != 0 {
		t.Fatalf("build: code=%d err=%q", code, errOut)
	}
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","clientInfo":{"name":"cli","version":"1.2"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search","arguments":{"query":"Helper"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"refs","arguments":{"name":"Token"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"bogus","arguments":{}}}`,
		"",
	}, "\n")
	code, out, errOut := runMainWithIO(t, input, "idx", "mcp", "--root", root)
	if code != 0 || errOut != "" {
		t.Fatalf("idx mcp: code=%d out=%q err=%q", code, out, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 6 {
		t.Fatalf("mcp responses = %d, want 6: %q", len(lines), out)
	}
	var initResp struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatal(err)
	}
	if initResp.Result.ProtocolVersion != "2025-03-26" || initResp.Result.ServerInfo.Name != "we-idx" ||
		initResp.Result.ServerInfo.Version == "" {
		t.Errorf("initialize result = %+v", initResp.Result)
	}
	if !strings.Contains(lines[2], `"tools"`) || !strings.Contains(lines[2], `"symbol"`) {
		t.Errorf("tools/list = %q", lines[2])
	}
	if !strings.Contains(lines[3], "pkg/util/util.go:") || strings.Contains(lines[3], "supersecretvalue") {
		t.Errorf("tools/call search = %q", lines[3])
	}
	if !strings.Contains(lines[4], `"isError":false`) || strings.Contains(lines[4], "supersecretvalue") {
		t.Errorf("tools/call refs = %q", lines[4])
	}
	if !strings.Contains(lines[5], `"isError":true`) {
		t.Errorf("tools/call unknown = %q", lines[5])
	}
}

// TestMain_DoctorIdxState checks the doctor index cache line and JSON field.
func TestMain_DoctorIdxState(t *testing.T) {
	root := writeCmdIdxFixture(t)
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	old, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()
	code, out, errOut := runMainWithIO(t, "", "doctor", "--json")
	if code != 0 {
		t.Fatalf("doctor: code=%d err=%q", code, errOut)
	}
	var rep doctorReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("doctor json: %v out=%q", err, out)
	}
	if rep.Idx.State != "missing" {
		t.Errorf("doctor idx state before build = %q", rep.Idx.State)
	}
	code, _, errOut = runMainWithIO(t, "", "idx", "build", "--root", root)
	if code != 0 {
		t.Fatalf("build: code=%d err=%q", code, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "doctor")
	if code != 0 || !strings.Contains(out, "idx: cache=") || !strings.Contains(out, "state=fresh") {
		t.Errorf("doctor text idx line: code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "doctor", "--json")
	if code != 0 {
		t.Fatalf("doctor json 2: code=%d", code)
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Idx.State != "fresh" || rep.Idx.Decls == 0 || rep.Idx.CacheBytes == 0 {
		t.Errorf("doctor idx after build = %+v", rep.Idx)
	}
}

// EOF: "idx_test.go"
