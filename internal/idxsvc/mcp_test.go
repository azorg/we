// File: "mcp_test.go"

package idxsvc

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// mcpTestProvider builds the scripted provider used by the MCP bridge tests.
func mcpTestProvider() *fakeProvider {
	p := &fakeProvider{
		decl: Decl{
			ID:        "go",
			Contract:  ContractVersion,
			Languages: map[string][]string{"go": {"go"}},
			Kinds:     []string{"function", "doc", "ref", "package"},
			Actions:   []string{"build", "query", "status"},
		},
	}
	p.fn = func(ctx context.Context, op string, params map[string]any) (json.RawMessage, error) {
		action, _ := params["action"].(string)
		query, _ := params["query"].(string)
		switch op {
		case "build":
			return json.RawMessage(`{"status":"complete","files":1,"records":3,"db-bytes":16}`), nil
		case "status":
			return json.RawMessage(`{"status":"complete","state":"fresh","files":1,"records":3,"db-bytes":16,"contract-version":1}`), nil
		}
		var records []Record
		switch action {
		case "search":
			if query == "big" {
				longPath := strings.Repeat("a", 4000) + ".go"
				for i := 0; i < 30; i++ {
					records = append(records, Record{
						Path: longPath, Start: i + 1, End: i + 1,
						Kind: "function", Name: "Helper",
					})
				}
			} else if strings.Contains(query, "secret") {
				records = append(records, Record{
					Path: "ghp_aaaaaaaaaaaaaaaaaaaaaaaaaaaa.go", Start: 1, End: 1,
					Kind: "function", Name: "api_key = supersecretvalue",
				})
			} else {
				records = append(records, Record{
					Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "Helper",
				})
			}
		case "sym":
			records = append(records, Record{
				Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "Helper",
			})
		case "refs":
			records = append(records, Record{
				Path: "a.go", Line: 3, Kind: "ref", Name: query,
			})
		case "file":
			records = append(records, Record{
				Path: query, Start: 1, End: 1, Kind: "function", Name: "Helper",
			})
		case "map":
			records = append(records, Record{
				Path: "pkg/util", Kind: "package", Name: "example.com/pkg/util",
			})
		case "docs":
			records = append(records, Record{
				Path: "README.md", Start: 1, End: 2, Kind: "doc", Name: "README",
			})
		}
		raw, _ := json.Marshal(map[string]any{
			"status": StatusComplete, "records": records, "truncated": false,
		})
		return raw, nil
	}
	return p
}

// mcpTestRegistry builds a registry with the scripted provider.
func mcpTestRegistry(t *testing.T) *Registry {
	t.Helper()
	return newTestRegistry(t, mcpTestProvider())
}

// serveMCPTest runs the bridge over the input and returns JSONL response lines.
func serveMCPTest(t *testing.T, reg *Registry, input string) []string {
	t.Helper()
	var out strings.Builder
	if err := ServeMCP(context.Background(), reg, "test-version", strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeMCP: %v", err)
	}
	trimmed := strings.TrimSpace(out.String())
	if trimmed == "" {
		return nil
	}
	lines := strings.Split(trimmed, "\n")
	for _, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("response line is not pure JSON: %q: %v", line, err)
		}
		if obj["jsonrpc"] != "2.0" {
			t.Fatalf("response missing jsonrpc 2.0: %q", line)
		}
	}
	return lines
}

// mcpCallResult decodes one tools/call response.
type mcpCallResult struct {
	Result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	} `json:"result"`
	Error *rpcError `json:"error"`
}

// decodeMCPCall decodes one tools/call response line.
func decodeMCPCall(t *testing.T, line string) mcpCallResult {
	t.Helper()
	var res mcpCallResult
	if err := json.Unmarshal([]byte(line), &res); err != nil {
		t.Fatalf("decode tools/call %q: %v", line, err)
	}
	if res.Error != nil {
		t.Fatalf("tools/call protocol error: %+v", res.Error)
	}
	if len(res.Result.Content) != 1 || res.Result.Content[0].Type != "text" {
		t.Fatalf("tools/call content = %+v", res.Result.Content)
	}
	return res
}

// TestServeMCPProtocol exercises the JSON-RPC methods, tool catalog, tool
// calls, protocol errors and error mapping of the MCP bridge.
func TestServeMCPProtocol(t *testing.T) {
	reg := mcpTestRegistry(t)
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","clientInfo":{"name":"test","version":"9.9"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search","arguments":{"query":"Helper"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"symbol","arguments":{"name":"Helper"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"refs","arguments":{"name":"Helper"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"file","arguments":{"path":"a.go"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"map","arguments":{"filter":"pkg"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"docs","arguments":{"filter":"README"}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"stats","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"nope","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"search","arguments":{"query":"Helper","provider":"go","language":"go"}}}`,
		`{"jsonrpc":"2.0","id":13,"method":"tools/call","params":{"name":"search","arguments":{"query":"Helper","provider":"unknown"}}}`,
		`{"jsonrpc":"2.0","id":14,"method":"tools/call","params":{"name":"search","arguments":{"query":"Helper","limit":"bad"}}}`,
		`{"jsonrpc":"2.0","id":15,"method":"unknown/method"}`,
		`not json`,
		`{"jsonrpc":"2.0","id":16,"method":"tools/call","params":"bad"}`,
		`{"jsonrpc":"2.0","id":17,"method":"tools/call","params":{"arguments":{}}}`,
		"",
	}, "\n")
	lines := serveMCPTest(t, reg, input)
	if len(lines) != 18 {
		t.Fatalf("responses = %d, want 18 (notification omitted): %q", len(lines), lines)
	}
	var initResp struct {
		Result struct {
			ProtocolVersion string         `json:"protocolVersion"`
			Capabilities    map[string]any `json:"capabilities"`
			ServerInfo      map[string]any `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatal(err)
	}
	if initResp.Result.ProtocolVersion != "2025-03-26" {
		t.Errorf("protocol echo = %q", initResp.Result.ProtocolVersion)
	}
	if _, ok := initResp.Result.Capabilities["tools"]; !ok {
		t.Errorf("capabilities missing tools: %+v", initResp.Result.Capabilities)
	}
	if initResp.Result.ServerInfo["name"] != "we-idx" || initResp.Result.ServerInfo["version"] != "test-version" {
		t.Errorf("serverInfo = %+v", initResp.Result.ServerInfo)
	}
	if !strings.Contains(lines[1], `"result":{}`) {
		t.Errorf("ping response = %q", lines[1])
	}
	var listResp struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &listResp); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range listResp.Result.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"search", "symbol", "refs", "file", "map", "docs", "stats"} {
		if !names[want] {
			t.Errorf("tools/list missing %q: %+v", want, names)
		}
	}
	if len(listResp.Result.Tools) != 7 {
		t.Errorf("tools count = %d, want 7", len(listResp.Result.Tools))
	}

	// search, symbol, refs, file, map, docs and stats calls succeed.
	for _, tc := range []struct {
		index int
		want  string
	}{
		{3, "a.go:1-2"},
		{4, "a.go:1-2"},
		{5, "a.go:3"},
		{6, "a.go:1-1"},
		{7, "pkg/util"},
		{8, "README.md:1-2"},
		{9, "stats: providers=1"},
	} {
		res := decodeMCPCall(t, lines[tc.index])
		if res.Result.IsError || !strings.Contains(res.Result.Content[0].Text, tc.want) {
			t.Errorf("tool call %d = %+v, want %q", tc.index, res.Result, tc.want)
		}
	}
	// Unknown tool, unknown provider, bad argument type are tool errors.
	for _, idx := range []int{10, 12, 13} {
		res := decodeMCPCall(t, lines[idx])
		if !res.Result.IsError {
			t.Errorf("tool call %d must set isError: %+v", idx, res.Result)
		}
	}
	if res := decodeMCPCall(t, lines[10]); !strings.Contains(res.Result.Content[0].Text, "unknown tool") {
		t.Errorf("unknown tool text = %q", res.Result.Content[0].Text)
	}
	if res := decodeMCPCall(t, lines[12]); !strings.Contains(res.Result.Content[0].Text, "unknown-provider") {
		t.Errorf("unknown provider text = %q", res.Result.Content[0].Text)
	}
	if res := decodeMCPCall(t, lines[13]); !strings.Contains(res.Result.Content[0].Text, "invalid arguments") {
		t.Errorf("bad argument text = %q", res.Result.Content[0].Text)
	}
	// Protocol errors: unknown method, parse error, invalid params, missing name.
	var errResp rpcResponse
	if err := json.Unmarshal([]byte(lines[14]), &errResp); err != nil {
		t.Fatal(err)
	}
	if errResp.Error == nil || errResp.Error.Code != -32601 {
		t.Errorf("unknown method response = %q", lines[14])
	}
	if err := json.Unmarshal([]byte(lines[15]), &errResp); err != nil {
		t.Fatal(err)
	}
	if errResp.Error == nil || errResp.Error.Code != -32700 {
		t.Errorf("parse error response = %q", lines[15])
	}
	for _, idx := range []int{16, 17} {
		if err := json.Unmarshal([]byte(lines[idx]), &errResp); err != nil {
			t.Fatal(err)
		}
		if errResp.Error == nil || errResp.Error.Code != -32602 {
			t.Errorf("invalid params response %d = %q", idx, lines[idx])
		}
	}

	// The successful search used the provider and language filters without
	// changing the result.
	res := decodeMCPCall(t, lines[11])
	if res.Result.IsError || !strings.Contains(res.Result.Content[0].Text, "a.go:1-2") {
		t.Errorf("filtered search = %+v", res.Result)
	}
}

// TestServeMCPNoProvider verifies that a registry without providers still
// serves the protocol and fails every tool call with the explicit diagnostic.
func TestServeMCPNoProvider(t *testing.T) {
	for name, reg := range map[string]*Registry{
		"empty": NewRegistry(Options{}),
		"nil":   nil,
	} {
		t.Run(name, func(t *testing.T) {
			input := strings.Join([]string{
				`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
				`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
				`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
				`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search","arguments":{"query":"x"}}}`,
				`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"stats","arguments":{}}}`,
				"",
			}, "\n")
			lines := serveMCPTest(t, reg, input)
			if len(lines) != 5 {
				t.Fatalf("responses = %d, want 5: %q", len(lines), lines)
			}
			for _, idx := range []int{3, 4} {
				res := decodeMCPCall(t, lines[idx])
				if !res.Result.IsError || !strings.Contains(res.Result.Content[0].Text, NoProviderDiagnostic) {
					t.Errorf("tool call %d = %+v, want no-provider diagnostic", idx, res.Result)
				}
			}
		})
	}
}

// TestServeMCPRedactionAndTruncation verifies that secret-like values are
// redacted and oversized tool output is cut with an explicit marker.
func TestServeMCPRedactionAndTruncation(t *testing.T) {
	reg := mcpTestRegistry(t)
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search","arguments":{"query":"secret"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search","arguments":{"query":"big"}}}`,
		"",
	}, "\n")
	lines := serveMCPTest(t, reg, input)
	if len(lines) != 2 {
		t.Fatalf("responses = %d, want 2: %q", len(lines), lines)
	}
	redacted := decodeMCPCall(t, lines[0])
	if redacted.Result.IsError {
		t.Fatalf("redaction call failed: %+v", redacted.Result)
	}
	if text := redacted.Result.Content[0].Text; strings.Contains(text, "ghp_aaaa") || !strings.Contains(text, "[redacted]") {
		t.Errorf("redaction text = %q", text)
	}
	big := decodeMCPCall(t, lines[1])
	if big.Result.IsError {
		t.Fatalf("truncation call failed: %+v", big.Result)
	}
	text := big.Result.Content[0].Text
	if !strings.HasSuffix(text, "...[truncated]") || len(text) > maxMCPOutputBytes+len("\n...[truncated]") {
		t.Errorf("truncated text length = %d, suffix ok = %v", len(text), strings.HasSuffix(text, "...[truncated]"))
	}
}

// TestServeMCPPartialError verifies that an incomplete structural action
// returns isError=true with the facade's safe partial message.
func TestServeMCPPartialError(t *testing.T) {
	p := &fakeProvider{
		decl: Decl{
			ID:        "go",
			Contract:  ContractVersion,
			Languages: map[string][]string{"go": {"go"}},
			Kinds:     []string{"function"},
			Actions:   []string{"build", "query", "status"},
		},
	}
	p.fn = func(ctx context.Context, op string, params map[string]any) (json.RawMessage, error) {
		return json.RawMessage(`{"status":"partial","message":"analyzer incomplete","records":[{"path":"a.go","start":1,"end":1,"kind":"function","name":"Helper"}]}`), nil
	}
	reg := newTestRegistry(t, p)
	input := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"symbol","arguments":{"name":"Helper"}}}` + "\n"
	lines := serveMCPTest(t, reg, input)
	if len(lines) != 1 {
		t.Fatalf("responses = %d, want 1", len(lines))
	}
	res := decodeMCPCall(t, lines[0])
	if !res.Result.IsError || !strings.Contains(res.Result.Content[0].Text, "incomplete result") {
		t.Errorf("partial symbol = %+v", res.Result)
	}
	if strings.Contains(res.Result.Content[0].Text, "internal") {
		t.Errorf("partial text leaks internals: %q", res.Result.Content[0].Text)
	}
}

// TestServeMCPLargeRequest verifies that an overly long request line returns
// a JSON-RPC -32600 error.
func TestServeMCPLargeRequest(t *testing.T) {
	reg := mcpTestRegistry(t)
	big := `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"x":"` +
		strings.Repeat("a", maxMCPRequestBytes) + `"}}` + "\n"
	lines := serveMCPTest(t, reg, big)
	if len(lines) != 1 || !strings.Contains(lines[0], "-32600") {
		t.Fatalf("large request response = %q", lines)
	}
}

// EOF: "mcp_test.go"
