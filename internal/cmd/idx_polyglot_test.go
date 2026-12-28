// File: "idx_polyglot_test.go"

package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idx"
)

func writeCmdPolyglotFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range map[string]string{
		"a.py": "def Probe(): pass\n",
		"a.c":  "int Probe(void) { return 0; }\n",
		"a.md": "# Probe\n",
	} {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestMain_IdxPolyglotAndPartial(t *testing.T) {
	root := writeCmdPolyglotFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	if code, out, errOut := runMainWithIO(t, "", "idx", "build", "--root", root); code != 0 || errOut != "" {
		t.Fatalf("build: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut := runMainWithIO(t, "", "idx", "sym", "Probe", "--root", root, "--json")
	if code != 0 || errOut != "" {
		t.Fatalf("sym Probe: code=%d out=%q err=%q", code, out, errOut)
	}
	var resp idx.Response
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		t.Fatalf("decode sym: %v out=%q", err, out)
	}
	if resp.Count != 2 {
		t.Errorf("sym Probe = %d hits, want a.py and a.c: %+v", resp.Count, resp.Hits)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "docs", "Probe", "--root", root, "--json")
	if code != 0 || errOut != "" || !strings.Contains(out, "a.md") {
		t.Fatalf("docs Probe: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "refs", "Probe", "--root", root, "--json")
	if code != 0 || errOut != "" {
		t.Fatalf("refs Probe: code=%d out=%q err=%q", code, out, errOut)
	}
	var refsResp idx.Response
	if err := json.Unmarshal([]byte(out), &refsResp); err != nil || refsResp.Count != 3 {
		t.Fatalf("refs Probe = %+v, err=%v", refsResp, err)
	}

	if err := os.WriteFile(filepath.Join(root, "broken.py"), []byte("def Probe(value"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "sym", "Probe", "--root", root)
	if code != 1 || out != "" || !strings.Contains(errOut, "partial") || strings.Contains(errOut, "broken.py") {
		t.Errorf("sym partial: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "check", "--root", root)
	if code != 0 || !strings.Contains(out, "index ok") {
		t.Errorf("check partial: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "stats", "--root", root)
	if code != 1 || out != "" || !strings.Contains(errOut, "partial") || strings.Contains(errOut, "broken.py") {
		t.Errorf("stats partial: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "idx", "refs", "Probe", "--root", root)
	if code != 0 || errOut != "" || !strings.Contains(out, "broken.py:1:") {
		t.Errorf("refs partial: code=%d out=%q err=%q", code, out, errOut)
	}

	mcpInput := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"symbol","arguments":{"name":"Probe"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"refs","arguments":{"name":"Probe"}}}`,
	}, "\n") + "\n"
	code, out, errOut = runMainWithIO(t, mcpInput, "idx", "mcp", "--root", root)
	if code != 0 || errOut != "" {
		t.Fatalf("idx mcp: code=%d out=%q err=%q", code, out, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("MCP responses = %d: %q", len(lines), out)
	}
	var mcpSym struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &mcpSym); err != nil {
		t.Fatalf("decode MCP symbol: %v", err)
	}
	if !mcpSym.Result.IsError || len(mcpSym.Result.Content) != 1 ||
		!strings.Contains(mcpSym.Result.Content[0].Text, "partial") ||
		strings.Contains(mcpSym.Result.Content[0].Text, "broken.py") {
		t.Errorf("MCP symbol partial response = %+v", mcpSym.Result)
	}
	if !strings.Contains(lines[1], `"isError":false`) || !strings.Contains(lines[1], "broken.py:1:") {
		t.Errorf("MCP refs partial response = %s", lines[1])
	}
}

// EOF: "idx_polyglot_test.go"
