// File: "idx_acceptance_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/idx"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/mcp"
)

// idxAcceptanceSecret is the synthetic value used to verify redaction.
const idxAcceptanceSecret = "fixture-secret-value-123"

// idxInterfaceSpec describes one canonical index action across interfaces.
type idxInterfaceSpec struct {
	action  string
	mcpTool string
	query   string
	mcpArg  string
}

// idxAcceptanceSpecs returns the seven actions mapped to their interface names.
func idxAcceptanceSpecs() []idxInterfaceSpec {
	return []idxInterfaceSpec{
		{action: "search", mcpTool: "search", query: "SharedSymbol", mcpArg: "query"},
		{action: "sym", mcpTool: "symbol", query: "SharedSymbol", mcpArg: "name"},
		{action: "refs", mcpTool: "refs", query: "api_key", mcpArg: "name"},
		{action: "file", mcpTool: "file", query: "core.go", mcpArg: "path"},
		{action: "map", mcpTool: "map", query: "core", mcpArg: "filter"},
		{action: "docs", mcpTool: "docs", query: "manual", mcpArg: "filter"},
		{action: "stats", mcpTool: "stats", query: "", mcpArg: ""},
	}
}

// writeIdxAcceptanceFile creates one fixture file with parent directories.
func writeIdxAcceptanceFile(t *testing.T, root, rel, content string, mode os.FileMode) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// writeIdxAcceptanceFixture creates a Go/Markdown workspace with secret-like
// values, skipped secret files, a symlink, binary content and an unreadable file.
func writeIdxAcceptanceFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeIdxAcceptanceFile(t, root, "go.mod", "module example.com/acceptance\n\ngo 1.27.0\n", 0o644)
	writeIdxAcceptanceFile(t, root, "pkg/core/core.go", `package core

// SharedSymbol returns the input.
func SharedSymbol(v string) string { return v }

// Lookup returns a known value.
func Lookup() string { return "" }

// SecretDoc mentions api_key = `+idxAcceptanceSecret+`.
func SecretDoc() string { return "" }
`, 0o644)
	writeIdxAcceptanceFile(t, root, "docs/manual.md", "# Manual\n\nManual body.\n", 0o644)
	writeIdxAcceptanceFile(t, root, "docs/shared.md", "# SharedSymbol\n\nShared heading.\n", 0o644)
	writeIdxAcceptanceFile(t, root, "docs/lookup.md", "# Lookup\n\nLookup heading.\n", 0o644)
	writeIdxAcceptanceFile(t, root, "notes.txt", "# Notes\n\npassword = fixture-password-value-999\n", 0o644)
	writeIdxAcceptanceFile(t, root, ".env", "fixture-env-value-456\n", 0o644)
	writeIdxAcceptanceFile(t, root, "secret.pem", "-----BEGIN PRIVATE KEY-----\nfixture-pem-value-789\n", 0o644)
	writeIdxAcceptanceFile(t, root, "blob.txt", "abc\x00fixture-blob-value-000\n", 0o644)
	writeIdxAcceptanceFile(t, root, "unreadable.go", "package acceptance\n\nfunc HiddenUnreadable() {}\n", 0o644)
	writeIdxAcceptanceFile(t, root, "unreadable.md", "# HiddenUnreadableDoc\n", 0o644)
	if err := os.Chmod(filepath.Join(root, "unreadable.go"), 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "unreadable.md"), 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("pkg", "core", "core.go"), filepath.Join(root, "link.go")); err != nil {
		t.Fatal(err)
	}
	return root
}

// idxAcceptanceMCPArguments builds the tool-specific arguments for one case.
func idxAcceptanceMCPArguments(spec idxInterfaceSpec, limit int) map[string]any {
	args := map[string]any{}
	if spec.mcpArg != "" && spec.query != "" {
		args[spec.mcpArg] = spec.query
	}
	if limit > 0 {
		args["limit"] = limit
	}
	return args
}

// idxAcceptanceToolInput builds the agent tool input for one case.
func idxAcceptanceToolInput(t *testing.T, spec idxInterfaceSpec, limit int) json.RawMessage {
	t.Helper()
	in := map[string]any{"action": spec.action}
	if spec.query != "" {
		in["query"] = spec.query
	}
	if limit > 0 {
		in["limit"] = limit
	}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// idxAcceptanceCLIArgs builds the CLI argument list for one query action.
func idxAcceptanceCLIArgs(action, query, root string, limit int) []string {
	args := []string{"idx", action}
	if query != "" {
		args = append(args, query)
	}
	args = append(args, "--root", root)
	if limit > 0 {
		args = append(args, "--limit", fmt.Sprint(limit))
	}
	return args
}

// canonicalIdxJSON returns the canonical JSON view of one value.
func canonicalIdxJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// idxMCPToolResult is the MCP tools/call result envelope used by tests.
type idxMCPToolResult struct {
	Result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	} `json:"result"`

	Error json.RawMessage `json:"error"`
}

// callRawIdxMCP invokes one tool through the `we idx mcp` stdio bridge.
func callRawIdxMCP(t *testing.T, root, toolName string, arguments map[string]any) (string, bool) {
	t.Helper()
	argsJSON, err := json.Marshal(arguments)
	if err != nil {
		t.Fatal(err)
	}
	request := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`+"\n", toolName, argsJSON)
	code, out, errOut := runMainWithIO(t, request, "idx", "mcp", "--root", root)
	if code != 0 || errOut != "" {
		t.Fatalf("raw mcp %s: code=%d out=%q err=%q", toolName, code, out, errOut)
	}
	var resp idxMCPToolResult
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		t.Fatalf("raw mcp %s decode: %v; out=%q", toolName, err, out)
	}
	if len(resp.Error) != 0 || len(resp.Result.Content) != 1 || resp.Result.Content[0].Type != "text" {
		t.Fatalf("raw mcp %s unexpected envelope: %s", toolName, out)
	}
	return resp.Result.Content[0].Text, resp.Result.IsError
}

// startIdxAcceptanceMCPClient launches the pkg/mcp stdio client against the
// helper process running idx.ServeMCP.
func startIdxAcceptanceMCPClient(t *testing.T, root, cache string) *mcp.StdioClient {
	t.Helper()
	client, err := mcp.StartStdio(mcp.Server{
		Command: os.Args[0],
		Args:    []string{"-test.run=^TestIdxAcceptanceMCPHelperProcess$", "--"},
		Env: map[string]string{
			"WE_IDX_ACCEPTANCE_HELPER": "1",
			"WE_IDX_ACCEPTANCE_ROOT":   root,
			"WEIDX_CACHE":              cache,
		},
	})
	if err != nil {
		t.Fatalf("pkg/mcp StartStdio: %v", err)
	}
	return client
}

// callIdxMCPClient invokes one MCP tool with a bounded per-call context.
func callIdxMCPClient(t *testing.T, client *mcp.StdioClient, tool string, args map[string]any) (mcp.CallResult, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return client.CallTool(ctx, tool, args)
}

// idxAcceptanceContext returns the bounded MCP client context for one test.
func idxAcceptanceContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// TestIdxAcceptanceMCPHelperProcess is the stdio MCP child used by tests.
func TestIdxAcceptanceMCPHelperProcess(t *testing.T) {
	if os.Getenv("WE_IDX_ACCEPTANCE_HELPER") != "1" {
		return
	}
	if err := idx.ServeMCP(context.Background(), os.Getenv("WE_IDX_ACCEPTANCE_ROOT"), "acceptance", os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

// TestIdxInterfaceAcceptanceMatrix compares all seven index actions across
// CLI, the built-in idx tool and the MCP stdio bridge (raw and pkg/mcp).
func TestIdxInterfaceAcceptanceMatrix(t *testing.T) {
	root := writeIdxAcceptanceFixture(t)
	cache := t.TempDir()
	t.Setenv("WEIDX_CACHE", cache)
	if code, out, errOut := runMainWithIO(t, "", "idx", "build", "--root", root); code != 0 || errOut != "" || !strings.Contains(out, ">>> idx:") {
		t.Fatalf("build: code=%d out=%q err=%q", code, out, errOut)
	}
	reg := tools.NewDefaultBuiltins()
	client := startIdxAcceptanceMCPClient(t, root, cache)
	defer func() { _ = client.Close() }()
	ctx := idxAcceptanceContext(t)
	info, err := client.Initialize(ctx)
	if err != nil || info.ServerName != "we-idx" || info.ProtocolVersion == "" {
		t.Fatalf("Initialize info=%+v err=%v", info, err)
	}
	listed, err := client.ListTools(ctx)
	if err != nil || len(listed) != 7 {
		t.Fatalf("ListTools = %d err=%v", len(listed), err)
	}
	wantTools := map[string]bool{"search": true, "symbol": true, "refs": true, "file": true, "map": true, "docs": true, "stats": true}
	for _, tool := range listed {
		if !wantTools[tool.Name] || tool.InputSchema["type"] != "object" {
			t.Errorf("unexpected tool metadata: %+v", tool)
		}
	}

	for _, spec := range idxAcceptanceSpecs() {
		t.Run(spec.action, func(t *testing.T) {
			ref, err := idx.Run(root, spec.action, spec.query, 0)
			if err != nil {
				t.Fatalf("internal/idx reference: %v", err)
			}
			if spec.action != "stats" {
				if ref.Count == 0 || len(ref.Hits) == 0 {
					t.Fatalf("reference returned no hits: %+v", ref)
				}
				lines := strings.Split(ref.Text(), "\n")
				if len(lines) != ref.Count {
					t.Errorf("reference text lines = %d, want count %d: %q", len(lines), ref.Count, ref.Text())
				}
				assertUniqueIdxLines(t, spec.action, lines)
			} else if ref.Stats == nil {
				t.Fatal("stats reference missing status")
			}

			cliJSONArgs := append(idxAcceptanceCLIArgs(spec.action, spec.query, root, 0), "--json")
			code, out, errOut := runMainWithIO(t, "", cliJSONArgs...)
			if code != 0 || errOut != "" {
				t.Fatalf("CLI JSON: code=%d out=%q err=%q", code, out, errOut)
			}
			if spec.action == "stats" {
				var status idx.Status
				if err := json.Unmarshal([]byte(out), &status); err != nil {
					t.Fatalf("CLI stats JSON decode: %v out=%q", err, out)
				}
				if got, want := canonicalIdxJSON(t, status), canonicalIdxJSON(t, *ref.Stats); got != want {
					t.Errorf("CLI stats JSON differs from internal/idx:\n got %s\nwant %s", got, want)
				}
			} else {
				var resp idx.Response
				if err := json.Unmarshal([]byte(out), &resp); err != nil {
					t.Fatalf("CLI JSON decode: %v out=%q", err, out)
				}
				if got, want := canonicalIdxJSON(t, resp), canonicalIdxJSON(t, ref); got != want {
					t.Errorf("CLI JSON differs from internal/idx:\n got %s\nwant %s", got, want)
				}
			}
			cliArgs := idxAcceptanceCLIArgs(spec.action, spec.query, root, 0)
			code, out, errOut = runMainWithIO(t, "", cliArgs...)
			if code != 0 || errOut != "" || out != ref.Text()+"\n" {
				t.Errorf("CLI text: code=%d out=%q err=%q; want %q", code, out, errOut, ref.Text()+"\n")
			}

			gotTool, err := reg.Execute(context.Background(), root, "idx", idxAcceptanceToolInput(t, spec, 0))
			if err != nil || gotTool.IsError || gotTool.Output != ref.Text() {
				t.Errorf("agent tool: result=%+v err=%v; want output %q", gotTool, err, ref.Text())
			}

			rawText, rawIsError := callRawIdxMCP(t, root, spec.mcpTool, idxAcceptanceMCPArguments(spec, 0))
			if rawIsError || rawText != ref.Text() {
				t.Errorf("raw MCP: text=%q isError=%v; want %q", rawText, rawIsError, ref.Text())
			}
			clientRes, err := callIdxMCPClient(t, client, spec.mcpTool, idxAcceptanceMCPArguments(spec, 0))
			if err != nil || clientRes.IsError || clientRes.Text() != ref.Text() {
				t.Errorf("pkg/mcp: result=%+v err=%v; want %q", clientRes, err, ref.Text())
			}

			// Repeated calls on the same snapshot keep the exact ordering.
			repeat, err := idx.Run(root, spec.action, spec.query, 0)
			if err != nil {
				t.Fatalf("repeat reference: %v", err)
			}
			if got, want := canonicalIdxJSON(t, repeat), canonicalIdxJSON(t, ref); got != want {
				t.Errorf("repeat result changed:\n got %s\nwant %s", got, want)
			}
			repeatRaw, repeatErr := callRawIdxMCP(t, root, spec.mcpTool, idxAcceptanceMCPArguments(spec, 0))
			if repeatErr || repeatRaw != rawText {
				t.Errorf("repeat raw MCP changed: text=%q isError=%v", repeatRaw, repeatErr)
			}
		})
	}
}

// assertUniqueIdxLines verifies that one formatted result has no duplicate lines.
func assertUniqueIdxLines(t *testing.T, action string, lines []string) {
	t.Helper()
	seen := make(map[string]bool, len(lines))
	for _, line := range lines {
		if seen[line] {
			t.Errorf("%s output contains duplicate line %q", action, line)
		}
		seen[line] = true
	}
}

// TestIdxInterfaceAcceptanceEmptyAndErrors checks empty results and client
// errors for CLI, the agent tool and MCP (raw and pkg/mcp).
func TestIdxInterfaceAcceptanceEmptyAndErrors(t *testing.T) {
	root := writeIdxAcceptanceFixture(t)
	cache := t.TempDir()
	t.Setenv("WEIDX_CACHE", cache)
	if _, err := idx.Build(root); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewDefaultBuiltins()
	client := startIdxAcceptanceMCPClient(t, root, cache)
	defer func() { _ = client.Close() }()
	ctx := idxAcceptanceContext(t)
	if _, err := client.Initialize(ctx); err != nil {
		t.Fatal(err)
	}

	for _, base := range idxAcceptanceSpecs() {
		if base.action == "stats" {
			continue
		}
		spec := base
		spec.query = "NoSuchThingXYZ"
		t.Run("empty/"+spec.action, func(t *testing.T) {
			ref, err := idx.Run(root, spec.action, spec.query, 0)
			if err != nil || ref.Count != 0 || len(ref.Hits) != 0 || ref.Text() != "no matches" {
				t.Fatalf("internal/idx empty response = %+v err=%v", ref, err)
			}
			cliJSONArgs := append(idxAcceptanceCLIArgs(spec.action, spec.query, root, 0), "--json")
			code, out, errOut := runMainWithIO(t, "", cliJSONArgs...)
			if code != 1 || errOut != "" {
				t.Fatalf("CLI empty JSON: code=%d out=%q err=%q", code, out, errOut)
			}
			var resp idx.Response
			if err := json.Unmarshal([]byte(out), &resp); err != nil {
				t.Fatalf("CLI empty JSON decode: %v out=%q", err, out)
			}
			if got, want := canonicalIdxJSON(t, resp), canonicalIdxJSON(t, ref); got != want {
				t.Errorf("CLI empty JSON differs:\n got %s\nwant %s", got, want)
			}
			if strings.Contains(out, `"hits"`) {
				t.Errorf("CLI empty JSON includes hits: %q", out)
			}
			code, out, errOut = runMainWithIO(t, "", idxAcceptanceCLIArgs(spec.action, spec.query, root, 0)...)
			if code != 1 || out != "no matches\n" || errOut != "" {
				t.Errorf("CLI empty text: code=%d out=%q err=%q", code, out, errOut)
			}
			gotTool, err := reg.Execute(context.Background(), root, "idx", idxAcceptanceToolInput(t, spec, 0))
			if err != nil || gotTool.IsError || gotTool.Output != "no matches" {
				t.Errorf("agent tool empty: result=%+v err=%v", gotTool, err)
			}
			rawText, rawIsError := callRawIdxMCP(t, root, spec.mcpTool, idxAcceptanceMCPArguments(spec, 0))
			if rawIsError || rawText != "no matches" {
				t.Errorf("raw MCP empty: text=%q isError=%v", rawText, rawIsError)
			}
			clientRes, err := callIdxMCPClient(t, client, spec.mcpTool, idxAcceptanceMCPArguments(spec, 0))
			if err != nil || clientRes.IsError || clientRes.Text() != "no matches" {
				t.Errorf("pkg/mcp empty: result=%+v err=%v", clientRes, err)
			}
		})
	}

	t.Run("CLI errors", func(t *testing.T) {
		code, out, errOut := runMainWithIO(t, "", "idx")
		if code != 2 || out != "" || !strings.Contains(errOut, "usage: we idx") {
			t.Errorf("no subcommand: code=%d out=%q err=%q", code, out, errOut)
		}
		for _, action := range []string{"search", "sym", "refs", "file"} {
			code, out, errOut := runMainWithIO(t, "", "idx", action, "--root", root)
			if code != 2 || out != "" || !strings.Contains(errOut, "query is required") {
				t.Errorf("missing query %s: code=%d out=%q err=%q", action, code, out, errOut)
			}
		}
		code, out, errOut = runMainWithIO(t, "", "idx", "bogus")
		if code != 2 || out != "" || !strings.Contains(errOut, "unknown subcommand") {
			t.Errorf("unknown subcommand: code=%d out=%q err=%q", code, out, errOut)
		}
		code, out, errOut = runMainWithIO(t, "", "idx", "search", "x", "--badflag")
		if code != 2 || out != "" || !strings.Contains(errOut, "flag provided but not defined") {
			t.Errorf("bad flag: code=%d out=%q err=%q", code, out, errOut)
		}
		blockedCache := filepath.Join(t.TempDir(), "cache-file")
		if err := os.WriteFile(blockedCache, []byte("not a directory"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("WEIDX_CACHE", blockedCache)
		code, out, errOut = runMainWithIO(t, "", "idx", "search", "x", "--root", root)
		if code != 1 || out != "" || !strings.HasPrefix(errOut, "we idx search: ") {
			t.Errorf("execution error: code=%d out=%q err=%q", code, out, errOut)
		}
	})

	t.Run("agent tool errors", func(t *testing.T) {
		for _, tc := range []struct{ input, want string }{
			{`{"action":"bogus"}`, "unknown idx action"},
			{`{"action":"search"}`, "query is required"},
			{`not json`, "invalid input"},
			{`{"action":"search","query":"x","limit":"bad"}`, "invalid input"},
		} {
			res, err := reg.Execute(context.Background(), root, "idx", json.RawMessage(tc.input))
			if err != nil || !res.IsError || !strings.Contains(res.Output, tc.want) {
				t.Errorf("agent tool %s: result=%+v err=%v; want IsError containing %q", tc.input, res, err, tc.want)
			}
		}
	})

	t.Run("MCP errors", func(t *testing.T) {
		rawText, rawIsError := callRawIdxMCP(t, root, "bogus", map[string]any{})
		if !rawIsError || !strings.Contains(rawText, "unknown tool") {
			t.Errorf("raw MCP unknown tool: text=%q isError=%v", rawText, rawIsError)
		}
		rawText, rawIsError = callRawIdxMCP(t, root, "search", map[string]any{"query": 7})
		if !rawIsError || !strings.Contains(rawText, "invalid arguments") {
			t.Errorf("raw MCP bad arguments: text=%q isError=%v", rawText, rawIsError)
		}
		clientRes, err := callIdxMCPClient(t, client, "bogus", map[string]any{})
		if err != nil || !clientRes.IsError || !strings.Contains(clientRes.Text(), "unknown tool") {
			t.Errorf("pkg/mcp unknown tool: result=%+v err=%v", clientRes, err)
		}
		protocol := strings.Join([]string{
			`{"jsonrpc":"2.0","id":1,"method":"no/such/method"}`,
			`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"arguments":{}}}`,
			`{"jsonrpc":"2.0","id":3}`,
			`not json`,
			"",
		}, "\n")
		code, out, errOut := runMainWithIO(t, protocol, "idx", "mcp", "--root", root)
		if code != 0 || errOut != "" {
			t.Fatalf("raw MCP protocol errors: code=%d out=%q err=%q", code, out, errOut)
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 4 {
			t.Fatalf("raw MCP protocol responses = %d, want 4: %q", len(lines), out)
		}
		for i, wantCode := range []string{"-32601", "-32602", "-32600", "-32700"} {
			if !strings.Contains(lines[i], wantCode) {
				t.Errorf("protocol response %d = %q, want code %s", i, lines[i], wantCode)
			}
		}
	})
}

// writeIdxLimitFixture creates a workspace with more than 500 hits for each
// query action so default, explicit and capped limits can be compared.
func writeIdxLimitFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeIdxAcceptanceFile(t, root, "go.mod", "module example.com/limits\n\ngo 1.27.0\n", 0o644)
	const total = 520
	var many strings.Builder
	many.WriteString("package limit\n\n")
	for i := 0; i < total; i++ {
		fmt.Fprintf(&many, "func Match%04d() {}\n", i)
	}
	writeIdxAcceptanceFile(t, root, "many.go", many.String(), 0o644)
	for i := 0; i < total; i++ {
		writeIdxAcceptanceFile(t, root, fmt.Sprintf("docs/item%04d.md", i), fmt.Sprintf("# Doc%04d\n", i), 0o644)
		writeIdxAcceptanceFile(t, root, fmt.Sprintf("pkg/pkg%04d/a.go", i), fmt.Sprintf("package p\n\nfunc X%04d() {}\n", i), 0o644)
	}
	return root
}

// TestIdxInterfaceAcceptanceLimits checks limit 1/200/500 and overflow across
// all query actions and interfaces on a corpus with more than 500 hits.
func TestIdxInterfaceAcceptanceLimits(t *testing.T) {
	root := writeIdxLimitFixture(t)
	cache := t.TempDir()
	t.Setenv("WEIDX_CACHE", cache)
	if _, err := idx.Build(root); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewDefaultBuiltins()
	client := startIdxAcceptanceMCPClient(t, root, cache)
	defer func() { _ = client.Close() }()
	ctx := idxAcceptanceContext(t)
	if _, err := client.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		limit     int // 0 means omitted (default limit)
		effective int
	}{
		{"default", 0, idx.DefaultLimit},
		{"limit-1", 1, 1},
		{"limit-200", 200, 200},
		{"limit-500", 500, 500},
		{"limit-999", 999, idx.MaxLimit},
	}
	queries := map[string]string{
		"search": "Match",
		"sym":    "Match",
		"refs":   "Match",
		"file":   "many.go",
		"map":    "pkg",
		"docs":   "item",
	}
	for _, spec := range idxAcceptanceSpecs() {
		if spec.action == "stats" {
			continue
		}
		query := queries[spec.action]
		spec.query = query
		for _, tc := range cases {
			t.Run(spec.action+"/"+tc.name, func(t *testing.T) {
				ref, err := idx.Run(root, spec.action, query, tc.limit)
				if err != nil {
					t.Fatalf("internal/idx limit %d: %v", tc.limit, err)
				}
				if ref.Count != tc.effective || len(ref.Hits) != tc.effective {
					t.Fatalf("reference count=%d hits=%d, want %d", ref.Count, len(ref.Hits), tc.effective)
				}
				lines := strings.Split(ref.Text(), "\n")
				if len(lines) != tc.effective {
					t.Fatalf("reference text lines=%d, want %d", len(lines), tc.effective)
				}
				assertUniqueIdxLines(t, spec.action, lines)

				cliJSONArgs := append(idxAcceptanceCLIArgs(spec.action, query, root, tc.limit), "--json")
				code, out, errOut := runMainWithIO(t, "", cliJSONArgs...)
				if code != 0 || errOut != "" {
					t.Fatalf("CLI JSON: code=%d out=%q err=%q", code, out, errOut)
				}
				var resp idx.Response
				if err := json.Unmarshal([]byte(out), &resp); err != nil {
					t.Fatalf("CLI JSON decode: %v", err)
				}
				if resp.Count != tc.effective || len(resp.Hits) != tc.effective {
					t.Errorf("CLI JSON count=%d hits=%d, want %d", resp.Count, len(resp.Hits), tc.effective)
				}
				if got, want := canonicalIdxJSON(t, resp), canonicalIdxJSON(t, ref); got != want {
					t.Errorf("CLI JSON differs from internal/idx at limit %d", tc.limit)
				}

				gotTool, err := reg.Execute(context.Background(), root, "idx", idxAcceptanceToolInput(t, spec, tc.limit))
				if err != nil || gotTool.IsError || gotTool.Output != ref.Text() {
					t.Errorf("agent tool limit %d: result=%+v err=%v", tc.limit, gotTool, err)
				}
				rawText, rawIsError := callRawIdxMCP(t, root, spec.mcpTool, idxAcceptanceMCPArguments(spec, tc.limit))
				if rawIsError || rawText != ref.Text() {
					t.Errorf("raw MCP limit %d: text=%q isError=%v", tc.limit, rawText, rawIsError)
				}
				clientRes, err := callIdxMCPClient(t, client, spec.mcpTool, idxAcceptanceMCPArguments(spec, tc.limit))
				if err != nil || clientRes.IsError || clientRes.Text() != ref.Text() {
					t.Errorf("pkg/mcp limit %d: result=%+v err=%v", tc.limit, clientRes, err)
				}
			})
		}
	}
}

// writeIdxBug0160Fixture creates a workspace with a heading-only document and
// a heading that matches an exact Go declaration name.
func writeIdxBug0160Fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeIdxAcceptanceFile(t, root, "go.mod", "module example.com/bug0160\n\ngo 1.27.0\n", 0o644)
	writeIdxAcceptanceFile(t, root, "manual.md", "# Manual\n", 0o644)
	writeIdxAcceptanceFile(t, root, "lookup.md", "# Lookup\n", 0o644)
	writeIdxAcceptanceFile(t, root, "lookup.go", "package fixture\n\nfunc Lookup() {}\n", 0o644)
	return root
}

// TestIdxBug0160SymbolHeadings verifies the ADR-0086/D-279 decision across all
// interfaces: sym/symbol only finds declarations; headings remain in docs/search.
func TestIdxBug0160SymbolHeadings(t *testing.T) {
	root := writeIdxBug0160Fixture(t)
	cache := t.TempDir()
	t.Setenv("WEIDX_CACHE", cache)
	if _, err := idx.Build(root); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewDefaultBuiltins()
	client := startIdxAcceptanceMCPClient(t, root, cache)
	defer func() { _ = client.Close() }()
	ctx := idxAcceptanceContext(t)
	if _, err := client.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	type wantHit struct{ path, kind, name, title string }
	checkOutput := func(t *testing.T, label, text string, want []wantHit) {
		t.Helper()
		if len(want) == 0 {
			if text != "no matches" {
				t.Errorf("%s = %q, want no matches", label, text)
			}
			return
		}
		lines := strings.Split(text, "\n")
		if len(lines) != len(want) {
			t.Fatalf("%s lines=%d, want %d: %q", label, len(lines), len(want), text)
		}
		assertUniqueIdxLines(t, label, lines)
		for _, w := range want {
			matched := false
			for _, line := range lines {
				if !strings.Contains(line, w.path) {
					continue
				}
				switch w.kind {
				case "doc":
					if strings.Contains(line, "doc "+w.title) {
						matched = true
					}
				default:
					if strings.Contains(line, " "+w.kind+" "+w.name) {
						matched = true
					}
				}
			}
			if !matched {
				t.Errorf("%s output %q does not contain want %+v", label, text, w)
			}
		}
	}
	manualDoc := wantHit{path: "manual.md", kind: "doc", title: "Manual"}
	lookupDecl := wantHit{path: "lookup.go", kind: "func", name: "Lookup"}
	lookupDoc := wantHit{path: "lookup.md", kind: "doc", title: "Lookup"}
	cases := []struct {
		name     string
		action   string
		mcpTool  string
		mcpArg   string
		query    string
		want     []wantHit
		cliExit  int
		wantHit  []idx.Hit
		extraCLI string
	}{
		{name: "search heading only", action: "search", mcpTool: "search", mcpArg: "query", query: "Manual", want: []wantHit{manualDoc}, cliExit: 0},
		{name: "sym heading only", action: "sym", mcpTool: "symbol", mcpArg: "name", query: "Manual", want: nil, cliExit: 1},
		{name: "docs heading only", action: "docs", mcpTool: "docs", mcpArg: "filter", query: "Manual", want: []wantHit{manualDoc}, cliExit: 0},
		{name: "search shared heading", action: "search", mcpTool: "search", mcpArg: "query", query: "Lookup", want: []wantHit{lookupDecl, lookupDoc}, cliExit: 0},
		{name: "sym shared heading", action: "sym", mcpTool: "symbol", mcpArg: "name", query: "Lookup", want: []wantHit{lookupDecl}, cliExit: 0},
		{name: "docs shared heading", action: "docs", mcpTool: "docs", mcpArg: "filter", query: "Lookup", want: []wantHit{lookupDoc}, cliExit: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := idxInterfaceSpec{action: tc.action, mcpTool: tc.mcpTool, query: tc.query, mcpArg: tc.mcpArg}
			ref, err := idx.Run(root, tc.action, tc.query, 0)
			if err != nil {
				t.Fatalf("internal/idx: %v", err)
			}
			if len(ref.Hits) != len(tc.want) || ref.Count != len(tc.want) {
				t.Fatalf("internal/idx hits=%+v count=%d, want %d", ref.Hits, ref.Count, len(tc.want))
			}
			for _, w := range tc.want {
				found := false
				for _, h := range ref.Hits {
					if h.Path == w.path && h.Kind == w.kind && h.Name == w.name && h.Title == w.title {
						found = true
					}
				}
				if !found {
					t.Errorf("internal/idx hits %+v missing want %+v", ref.Hits, w)
				}
			}
			if tc.action == "sym" {
				for _, h := range ref.Hits {
					if h.Kind == "doc" || h.Path == "manual.md" || strings.HasSuffix(h.Path, ".md") {
						t.Errorf("sym returned non-declaration hit: %+v", h)
					}
				}
			}

			cliJSONArgs := append(idxAcceptanceCLIArgs(tc.action, tc.query, root, 0), "--json")
			code, out, errOut := runMainWithIO(t, "", cliJSONArgs...)
			if code != tc.cliExit || errOut != "" {
				t.Fatalf("CLI JSON: code=%d want=%d out=%q err=%q", code, tc.cliExit, out, errOut)
			}
			var resp idx.Response
			if err := json.Unmarshal([]byte(out), &resp); err != nil {
				t.Fatalf("CLI JSON decode: %v", err)
			}
			if got, want := canonicalIdxJSON(t, resp), canonicalIdxJSON(t, ref); got != want {
				t.Errorf("CLI JSON differs from internal/idx:\n got %s\nwant %s", got, want)
			}
			code, out, errOut = runMainWithIO(t, "", idxAcceptanceCLIArgs(tc.action, tc.query, root, 0)...)
			if code != tc.cliExit || errOut != "" {
				t.Errorf("CLI text: code=%d want=%d err=%q", code, tc.cliExit, errOut)
			}
			checkOutput(t, "CLI text", strings.TrimSuffix(out, "\n"), tc.want)

			gotTool, err := reg.Execute(context.Background(), root, "idx", idxAcceptanceToolInput(t, spec, 0))
			if err != nil || gotTool.IsError {
				t.Fatalf("agent tool: result=%+v err=%v", gotTool, err)
			}
			checkOutput(t, "agent tool", gotTool.Output, tc.want)

			rawText, rawIsError := callRawIdxMCP(t, root, tc.mcpTool, idxAcceptanceMCPArguments(spec, 0))
			if rawIsError {
				t.Errorf("raw MCP returned isError for %s", tc.name)
			}
			checkOutput(t, "raw MCP", rawText, tc.want)

			clientRes, err := callIdxMCPClient(t, client, tc.mcpTool, idxAcceptanceMCPArguments(spec, 0))
			if err != nil || clientRes.IsError {
				t.Errorf("pkg/mcp: result=%+v err=%v", clientRes, err)
			} else {
				checkOutput(t, "pkg/mcp", clientRes.Text(), tc.want)
			}
		})
	}
}

// TestIdxInterfaceAcceptanceRedactionAndRestrictions verifies redaction and
// that secret, binary, symlinked and unreadable paths never leak in output.
func TestIdxInterfaceAcceptanceRedactionAndRestrictions(t *testing.T) {
	root := writeIdxAcceptanceFixture(t)
	cache := t.TempDir()
	t.Setenv("WEIDX_CACHE", cache)
	if _, err := idx.Build(root); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewDefaultBuiltins()
	client := startIdxAcceptanceMCPClient(t, root, cache)
	defer func() { _ = client.Close() }()
	ctx := idxAcceptanceContext(t)
	if _, err := client.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	secrets := []string{
		idxAcceptanceSecret,
		"fixture-password-value-999",
		"fixture-env-value-456",
		"fixture-pem-value-789",
		"fixture-blob-value-000",
	}
	forbiddenPaths := []string{".env", "secret.pem", "link.go", "blob.txt", "unreadable.go", "unreadable.md"}
	assertSafe := func(t *testing.T, label, text string) {
		t.Helper()
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				t.Errorf("%s leaked secret %q: %q", label, secret, text)
			}
		}
		for _, path := range forbiddenPaths {
			if strings.Contains(text, path) {
				t.Errorf("%s leaked path %q: %q", label, path, text)
			}
		}
	}
	collect := func(t *testing.T, action, query string) []string {
		t.Helper()
		spec := idxInterfaceSpec{action: action, query: query, mcpArg: mcpArgForIdxAction(action)}
		spec.mcpTool = mcpToolForIdxAction(action)
		var outputs []string
		cliJSONArgs := append(idxAcceptanceCLIArgs(action, query, root, 0), "--json")
		code, out, errOut := runMainWithIO(t, "", cliJSONArgs...)
		if code != 0 && code != 1 {
			t.Fatalf("%s %q CLI JSON: code=%d err=%q", action, query, code, errOut)
		}
		if code == 0 || code == 1 {
			var resp idx.Response
			if err := json.Unmarshal([]byte(out), &resp); err == nil {
				outputs = append(outputs, canonicalIdxJSON(t, resp.Hits))
			}
		}
		outputs = append(outputs, errOut)
		args := idxAcceptanceCLIArgs(action, query, root, 0)
		code, out, errOut = runMainWithIO(t, "", args...)
		if code != 0 && code != 1 {
			t.Fatalf("%s %q CLI text: code=%d err=%q", action, query, code, errOut)
		}
		outputs = append(outputs, out, errOut)
		result, err := reg.Execute(context.Background(), root, "idx", idxAcceptanceToolInput(t, spec, 0))
		if err != nil {
			t.Fatalf("%s %q agent tool: %v", action, query, err)
		}
		outputs = append(outputs, result.Output)
		rawText, _ := callRawIdxMCP(t, root, spec.mcpTool, idxAcceptanceMCPArguments(spec, 0))
		outputs = append(outputs, rawText)
		clientRes, err := callIdxMCPClient(t, client, spec.mcpTool, idxAcceptanceMCPArguments(spec, 0))
		if err != nil {
			t.Fatalf("%s %q pkg/mcp: %v", action, query, err)
		}
		outputs = append(outputs, clientRes.Text())
		return outputs
	}

	t.Run("redaction", func(t *testing.T) {
		for _, tc := range []struct{ action, query string }{
			{"search", "SecretDoc"},
			{"refs", "api_key"},
			{"refs", "password"},
			{"refs", idxAcceptanceSecret},
		} {
			outputs := collect(t, tc.action, tc.query)
			foundRedacted := false
			for _, output := range outputs {
				assertSafe(t, tc.action+" "+tc.query, output)
				if strings.Contains(output, "[redacted]") {
					foundRedacted = true
				}
			}
			if !foundRedacted {
				t.Errorf("%s %s: no [redacted] marker in any interface", tc.action, tc.query)
			}
		}
	})
	t.Run("restrictions", func(t *testing.T) {
		for _, tc := range []struct{ action, query string }{
			{"docs", ""},
			{"map", ""},
			{"search", "secret"},
			{"search", "secret.pem"},
			{"search", ".env"},
			{"sym", "HiddenUnreadable"},
			{"search", "HiddenUnreadable"},
			{"file", "link.go"},
			{"file", "unreadable"},
			{"refs", "fixture-env-value-456"},
			{"refs", "fixture-pem-value-789"},
			{"refs", "fixture-blob-value-000"},
		} {
			for _, output := range collect(t, tc.action, tc.query) {
				assertSafe(t, tc.action+" "+tc.query, output)
			}
		}
	})
}

// mcpArgForIdxAction returns the MCP argument name for one canonical action.
func mcpArgForIdxAction(action string) string {
	for _, spec := range idxAcceptanceSpecs() {
		if spec.action == action {
			return spec.mcpArg
		}
	}
	return ""
}

// mcpToolForIdxAction returns the MCP tool name for one canonical action.
func mcpToolForIdxAction(action string) string {
	for _, spec := range idxAcceptanceSpecs() {
		if spec.action == action {
			return spec.mcpTool
		}
	}
	return action
}

// EOF: "idx_acceptance_test.go"
