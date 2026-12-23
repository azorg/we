// File: "mcp_test.go"

package mcpbrowser

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type mcpTestDriver struct {
	Driver
	t       *testing.T
	connect func(int) Session
}

func (d mcpTestDriver) Name() string { return "mock" }

func (d mcpTestDriver) DefaultScreenshotDir() string { return d.t.TempDir() }

func (d mcpTestDriver) BinaryEnv() string {
	d.t.Fatal("unexpected browser launch")
	return ""
}

func (d mcpTestDriver) Connect(_ context.Context, port int) (Session, error) {
	if d.connect == nil {
		d.t.Fatal("unexpected browser connection")
	}
	return d.connect(port), nil
}

type mcpTestStep struct {
	method string
	args   []string
	reply  any
}

type mcpTestSession struct {
	t     *testing.T
	steps []mcpTestStep
}

func (s *mcpTestSession) next(method string, args ...string) any {
	s.t.Helper()
	if len(s.steps) == 0 {
		s.t.Fatalf("unexpected session call %s %q", method, args)
	}
	step := s.steps[0]
	if method != step.method || !slices.Equal(args, step.args) {
		s.t.Fatalf("session call %s %q; want %s %q", method, args, step.method, step.args)
	}
	s.steps = s.steps[1:]
	return step.reply
}

func (s *mcpTestSession) Version() string { return s.next("version").(string) }

func (s *mcpTestSession) Tabs(context.Context) ([]Tab, error) {
	return slices.Clone(s.next("tabs").([]Tab)), nil
}

func (s *mcpTestSession) NewTab(context.Context) (string, error) {
	return s.next("new").(string), nil
}

func (s *mcpTestSession) CloseTab(_ context.Context, id string) error {
	s.next("close tab", id)
	return nil
}

func (s *mcpTestSession) Navigate(_ context.Context, id, url string) error {
	s.next("navigate", id, url)
	return nil
}

func (s *mcpTestSession) EvalJSON(_ context.Context, id, expr string) (json.RawMessage, error) {
	return json.RawMessage(s.next("eval", id, expr).(string)), nil
}

func (s *mcpTestSession) Screenshot(_ context.Context, id string) (string, error) {
	return s.next("screenshot", id).(string), nil
}

func (s *mcpTestSession) Close(context.Context) error {
	s.next("close")
	return nil
}

type mcpTestResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *mcpError       `json:"error"`
}

func runMCPTranscript(t *testing.T, cfg Config, driver Driver, requests string) []mcpTestResponse {
	t.Helper()
	var out bytes.Buffer
	if err := ServeMCP(t.Context(), cfg, driver, "test-version", strings.NewReader(requests), &out); err != nil {
		t.Fatalf("ServeMCP: %v", err)
	}
	var responses []mcpTestResponse
	scanner := bufio.NewScanner(&out)
	for scanner.Scan() {
		var response mcpTestResponse
		if err := json.Unmarshal(scanner.Bytes(), &response); err != nil {
			t.Fatalf("invalid response line %q: %v", scanner.Text(), err)
		}
		if response.JSONRPC != "2.0" {
			t.Fatalf("response JSON-RPC version = %q; want 2.0", response.JSONRPC)
		}
		responses = append(responses, response)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan MCP responses: %v", err)
	}
	return responses
}

func TestServeMCPProtocol(t *testing.T) {
	const requests = `
	{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":" 2025-03-26 "}}
	{"jsonrpc":"2.0","id":1,"method":"initialize"}
	{"jsonrpc":"2.0","method":"notifications/initialized"}
	{"jsonrpc":"1.0","id":null,"method":"notification"}
	{"jsonrpc":"2.0","id":2,"method":"ping"}
	{"jsonrpc":"2.0","id":3,"method":"tools/list"}
	{
	{"jsonrpc":"1.0","id":4,"method":"ping"}
	{"jsonrpc":"2.0","id":5,"method":"missing"}
	{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"arguments":[]}}
	{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":" "}}
	{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"not_a_tool"}}
	`
	responses := runMCPTranscript(t, Config{}, mcpTestDriver{t: t}, requests)
	wantIDs := []string{`"init"`, "1", "2", "3", "null", "4", "5", "6", "7", "8"}
	if len(responses) != len(wantIDs) {
		t.Fatalf("got %d responses; want %d", len(responses), len(wantIDs))
	}
	for i, r := range responses {
		if string(r.ID) != wantIDs[i] {
			t.Errorf("response %d ID = %s; want %s", i, r.ID, wantIDs[i])
		}
		if i < 4 && r.Error != nil {
			t.Errorf("response %d unexpected error: %+v", i, r.Error)
		}
	}
	for i, version := range []string{"2025-03-26", "2024-11-05"} {
		var init struct {
			ProtocolVersion string `json:"protocolVersion"`
			Capabilities    struct {
				Tools struct {
					ListChanged *bool `json:"listChanged"`
				} `json:"tools"`
			} `json:"capabilities"`
			ServerInfo struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
			Instructions string `json:"instructions"`
		}
		r := responses[i]
		if err := json.Unmarshal(r.Result, &init); err != nil {
			t.Fatalf("decode initialize: %v", err)
		}
		changed := init.Capabilities.Tools.ListChanged
		if init.ProtocolVersion != version || init.ServerInfo.Name != "we-mcp-mock" ||
			init.ServerInfo.Version != "test-version" || changed == nil || *changed ||
			!strings.Contains(init.Instructions, "browser_snapshot") {
			t.Errorf("unexpected initialize result: %s", r.Result)
		}
	}
	if got := string(responses[2].Result); got != "{}" {
		t.Errorf("ping result = %s; want {}", got)
	}
	var list struct {
		Tools []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			InputSchema struct {
				Type       string                     `json:"type"`
				Properties map[string]json.RawMessage `json:"properties"`
				Required   []string                   `json:"required"`
			} `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(responses[3].Result, &list); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	wantTools := map[string][]string{
		"browser_status": nil, "browser_tabs": nil, "browser_navigate": {"url"},
		"browser_snapshot": nil, "browser_click": nil, "browser_type": {"text"},
		"browser_evaluate": {"expression"}, "browser_screenshot": nil, "browser_wait": nil,
	}
	for _, tool := range list.Tools {
		required, ok := wantTools[tool.Name]
		if !ok || tool.Description == "" || tool.InputSchema.Type != "object" ||
			tool.InputSchema.Properties == nil || !slices.Equal(tool.InputSchema.Required, required) {
			t.Errorf("unexpected tool definition: %+v", tool)
		}
		for _, name := range required {
			if _, ok := tool.InputSchema.Properties[name]; !ok {
				t.Errorf("tool %s is missing required property %s", tool.Name, name)
			}
		}
		delete(wantTools, tool.Name)
	}
	if len(wantTools) != 0 {
		t.Errorf("missing tool definitions: %v", wantTools)
	}
	wantErrors := []mcpError{
		{-32700, "parse error: invalid JSON"},
		{-32600, "invalid request: jsonrpc must be 2.0"},
		{-32601, "method not found: missing"},
		{-32602, "invalid params: expected {name, arguments}"},
		{-32602, "invalid params: tool name is required"},
		{-32602, "unknown tool: not_a_tool"},
	}
	for i, want := range wantErrors {
		r := responses[4+i]
		if r.Error == nil || *r.Error != want || len(r.Result) != 0 {
			t.Errorf("response %s: result=%s error=%+v; want only error %+v", r.ID, r.Result, r.Error, want)
		}
	}
}

func TestServeMCPBrowserWorkflow(t *testing.T) {
	// Only the attach probe uses TCP. All browser commands use the scripted session.
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Errorf("close attach listener: %v", err)
		}
	})
	port := listener.Addr().(*net.TCPAddr).Port
	dir := t.TempDir()
	path := filepath.Join(dir, "captures", "page.png")
	const png64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aXioAAAAASUVORK5CYII="
	png, err := base64.StdEncoding.DecodeString(png64)
	if err != nil {
		t.Fatal(err)
	}
	first := Tab{Context: "tab-first", URL: "about:blank"}
	second := Tab{Context: "tab-second", URL: "https://example.test/", Title: "Example"}
	both := []Tab{first, second}
	const snapshot = `{"url":"https://example.test/","title":"Example","text":"A sample form","elements":[{"tag":"input","role":"textbox","name":"Name","selector":"#name","type":"text"},{"tag":"button","name":"Save","selector":"#save","disabled":true}]}`
	session := &mcpTestSession{t: t, steps: []mcpTestStep{
		{method: "tabs", reply: []Tab{first}}, {method: "version", reply: "Mock/1"},
		{method: "new", reply: second.Context},
		{method: "navigate", args: []string{second.Context, second.URL}},
		{method: "eval", args: []string{second.Context, "document.title"}, reply: `"Example"`},
		{method: "tabs", reply: both},
		{method: "eval", args: []string{second.Context, snapshotJS}, reply: snapshot},
		{method: "eval", args: []string{second.Context, typeExpr("#name", "é", true, false)}, reply: "true"},
		{method: "eval", args: []string{second.Context, clickExpr("#name")}, reply: "true"},
		{method: "eval", args: []string{second.Context, snapshotJS}, reply: snapshot},
		{method: "tabs", reply: both}, {method: "tabs", reply: both}, {method: "tabs", reply: both},
		{method: "navigate", args: []string{first.Context, "about:blank"}},
		{method: "eval", args: []string{first.Context, "document.title"}, reply: `"Blank"`},
		{method: "tabs", reply: both}, {method: "tabs", reply: both},
		{method: "eval", args: []string{second.Context, typeExpr("#name", "!", false, true)}, reply: "true"},
		{method: "eval", args: []string{second.Context, "({count: 2})"}, reply: `{"count":2}`},
		{method: "eval", args: []string{second.Context, `!!document.querySelector("#name")`}, reply: "true"},
		{method: "screenshot", args: []string{second.Context}, reply: "!"},
		{method: "screenshot", args: []string{second.Context}, reply: png64},
		{method: "tabs", reply: both},
		{method: "close tab", args: []string{second.Context}},
		{method: "tabs", reply: []Tab{first}}, {method: "tabs", reply: []Tab{first}},
		{method: "close"},
	}}
	connections := 0
	driver := mcpTestDriver{t: t, connect: func(gotPort int) Session {
		connections++
		if gotPort != port {
			t.Fatalf("attach port = %d; want %d", gotPort, port)
		}
		return session
	}}

	const firstOnly = "tabs:\n  1. [*] tab-first  about:blank"
	const firstActive = firstOnly + "\n  2. [ ] tab-second  https://example.test/  — Example"
	const secondActive = "tabs:\n  1. [ ] tab-first  about:blank\n  2. [*] tab-second  https://example.test/  — Example"
	const snapshotText = "url: https://example.test/\ntitle: Example\nelements:\n  [e1] textbox \"Name\" type=text\n  [e2] button \"Save\" disabled\ntext:\nA sample form"
	const staleRef = `error: mock: unknown ref "e1"; take a new browser_snapshot`
	calls := []struct {
		tool string
		args map[string]any
		text string
		fail bool
	}{
		{"browser_status", nil, fmt.Sprintf("mode: attached\nheadless: true\nport: %d\nprofile: %s\nbrowser: Mock/1\nactive: tab-first\n%s", port, dir, firstOnly), false},
		{"browser_tabs", map[string]any{"action": " NEW ", "url": " https://example.test/ "}, "opened tab tab-second (https://example.test/)\n" + secondActive, false},
		{"browser_snapshot", nil, snapshotText, false},
		{"browser_type", map[string]any{"ref": "e1", "text": "é"}, "typed 1 characters into e1", false},
		{"browser_click", map[string]any{"ref": "e1", "selector": "#name"}, "error: mock: specify either ref or selector, not both", true},
		{"browser_click", map[string]any{"ref": "e1"}, "clicked e1", false},
		{"browser_click", map[string]any{"ref": "e1"}, staleRef, true},
		{"browser_snapshot", nil, snapshotText, false},
		{"browser_tabs", map[string]any{"action": "switch", "tab": "tab-"}, `error: mock: tab prefix "tab-" is ambiguous`, true},
		{"browser_tabs", map[string]any{"action": "switch", "tab": " 1 "}, "active tab: 1\n" + firstActive, false},
		{"browser_click", map[string]any{"ref": "e1"}, staleRef, true},
		{"browser_navigate", map[string]any{"url": " about:blank "}, "navigated: about:blank\ntitle: Blank\ncontext: tab-first", false},
		{"browser_tabs", map[string]any{"action": "switch", "tab": "tab-sec"}, "active tab: tab-sec\n" + secondActive, false},
		{"browser_type", map[string]any{"ref": "e1", "text": "!", "clear": false, "submit": true}, "typed 1 characters into e1", false},
		{"browser_click", map[string]any{"ref": "e1"}, staleRef, true},
		{"browser_evaluate", map[string]any{"expression": "({count: 2})"}, `{"count":2}`, false},
		{"browser_wait", map[string]any{"ms": 1, "selector": "#name"}, "error: mock: specify either ms or selector, not both", true},
		{"browser_wait", map[string]any{"selector": " #name "}, "selector matched: #name", false},
		{"browser_screenshot", map[string]any{"path": path}, "error: mock: decode screenshot: illegal base64 data at input byte 0", true},
		{"browser_screenshot", map[string]any{"path": " " + path + " "}, fmt.Sprintf("screenshot: %s (%d bytes)", path, len(png)), false},
		{"browser_tabs", map[string]any{"action": "close", "tab": "2"}, "closed tab: 2\n" + firstOnly, false},
		{"browser_tabs", map[string]any{"action": "close", "tab": first.Context}, "error: mock: cannot close the last tab", true},
	}
	var requests bytes.Buffer
	encoder := json.NewEncoder(&requests)
	for i, call := range calls {
		if err := encoder.Encode(map[string]any{
			"jsonrpc": "2.0", "id": i + 1, "method": "tools/call",
			"params": map[string]any{"name": call.tool, "arguments": call.args},
		}); err != nil {
			t.Fatal(err)
		}
	}
	responses := runMCPTranscript(t, Config{Port: port, ProfileDir: dir, Headless: true}, driver, requests.String())
	if connections != 1 || len(session.steps) != 0 {
		t.Errorf("got %d connections and %d pending session steps; want one connection and no pending steps", connections, len(session.steps))
	}
	if len(responses) != len(calls) {
		t.Fatalf("got %d responses; want %d", len(responses), len(calls))
	}
	type content struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	for i, call := range calls {
		r := responses[i]
		if string(r.ID) != fmt.Sprint(i+1) || r.Error != nil {
			t.Errorf("call %d %s: unexpected ID %s or error %+v", i+1, call.tool, r.ID, r.Error)
		}
		var result struct {
			Content []content `json:"content"`
			IsError *bool     `json:"isError"`
		}
		if err := json.Unmarshal(r.Result, &result); err != nil {
			t.Fatalf("call %d %s: decode result: %v", i+1, call.tool, err)
		}
		if result.IsError == nil || *result.IsError != call.fail ||
			!slices.Equal(result.Content, []content{{Type: "text", Text: call.text}}) {
			t.Errorf("call %d %s: got %s; want text %q, isError=%t", i+1, call.tool, r.Result, call.text, call.fail)
		}
	}
	gotPNG, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotPNG, png) {
		t.Errorf("saved screenshot = %x; want %x", gotPNG, png)
	}
}

func TestReadLimitedLine(t *testing.T) {
	const limit = 32
	for _, tc := range []struct {
		name string
		line string
		want string
		err  string
	}{
		{"exact limit over multiple fragments", strings.Repeat(" ", limit-1) + "\n", strings.Repeat(" ", limit-1) + "\n", ""},
		{"one byte over limit", strings.Repeat(" ", limit) + "\n", "", "mcp: request line exceeds 32 bytes"},
		{"unterminated line", "partial", "partial", io.EOF.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line, err := readLimitedLine(bufio.NewReaderSize(strings.NewReader(tc.line), 16), limit)
			switch tc.err {
			case "":
				if err != nil {
					t.Fatalf("readLimitedLine: %v", err)
				}
			case io.EOF.Error():
				if err != io.EOF {
					t.Fatalf("readLimitedLine error = %v; want EOF", err)
				}
			default:
				if err == nil || err.Error() != tc.err {
					t.Fatalf("readLimitedLine error = %v; want %s", err, tc.err)
				}
			}
			if string(line) != tc.want {
				t.Errorf("line = %q; want %q", line, tc.want)
			}
		})
	}
}

// EOF: "mcp_test.go"
