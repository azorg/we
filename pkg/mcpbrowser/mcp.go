// File: "mcp.go"

package mcpbrowser

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	mcpProtocolVersion = "2024-11-05"
	mcpMaxLineBytes    = 4 << 20
)

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

// MCPTools returns the tool definitions advertised by the browser MCP
// servers (shared by Firefox and Chromium).
func MCPTools() []map[string]any {
	refSelector := func(desc string) map[string]any {
		return map[string]any{
			"type":        "string",
			"description": desc,
		}
	}
	return []map[string]any{
		{
			"name":        "browser_status",
			"description": "Connect to the browser (launching headless when needed) and report connection mode, port, version, active tab and open tabs.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "browser_tabs",
			"description": "List tabs, open a new tab (optionally with url), switch to a tab, or close a tab. action defaults to list; tab accepts a context id, unique prefix or 1-based index.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{"type": "string", "enum": []string{"list", "new", "switch", "close"}, "description": "Tab operation (default list)."},
					"url":    map[string]any{"type": "string", "description": "URL for action=new (http, https, file, data or about)."},
					"tab":    map[string]any{"type": "string", "description": "Tab context id, unique prefix or 1-based index for switch/close."},
				},
			},
		},
		{
			"name":        "browser_navigate",
			"description": "Navigate the active tab to an http/https/file/data/about URL, wait for load completion, and return the title and URL.",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"url": map[string]any{"type": "string", "description": "Absolute URL to open."}},
				"required":   []string{"url"},
			},
		},
		{
			"name":        "browser_snapshot",
			"description": "Return the active tab title, URL, visible text and interactive elements with short refs (e1, e2, ...) for browser_click and browser_type.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "browser_click",
			"description": "Click an element in the active tab by snapshot ref or CSS selector. Refs become stale after clicking; take a new snapshot.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ref":      refSelector("Short element ref from browser_snapshot (for example e3)."),
					"selector": refSelector("CSS selector for the element (alternatively use ref)."),
					"wait_ms":  map[string]any{"type": "integer", "description": "Optional delay after clicking (0..10000 ms)."},
				},
			},
		},
		{
			"name":        "browser_type",
			"description": "Focus an input, textarea, select or contenteditable element (by snapshot ref or CSS selector), enter text, and optionally clear first or submit the form.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ref":      refSelector("Short element ref from browser_snapshot (for example e4)."),
					"selector": refSelector("CSS selector for the element (alternatively use ref)."),
					"text":     map[string]any{"type": "string", "description": "Text to enter."},
					"clear":    map[string]any{"type": "boolean", "description": "Replace the current value (default true)."},
					"submit":   map[string]any{"type": "boolean", "description": "Submit the enclosing form or send Enter after typing."},
					"wait_ms":  map[string]any{"type": "integer", "description": "Optional delay after typing (0..10000 ms)."},
				},
				"required": []string{"text"},
			},
		},
		{
			"name":        "browser_evaluate",
			"description": "Evaluate a JavaScript expression in the active tab and return a string or compact JSON value (use an IIFE for statements).",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"expression": map[string]any{"type": "string", "description": "JavaScript expression, for example document.title."}},
				"required":   []string{"expression"},
			},
		},
		{
			"name":        "browser_screenshot",
			"description": "Capture the active tab as a PNG file and return its absolute path (no base64 is sent to the model).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "Optional output path; default is a timestamped file in the screenshot directory."},
				},
			},
		},
		{
			"name":        "browser_wait",
			"description": "Wait for a number of milliseconds or until a CSS selector matches in the active tab.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ms":         map[string]any{"type": "integer", "description": "Delay in milliseconds (1..60000); cannot be combined with selector."},
					"selector":   map[string]any{"type": "string", "description": "CSS selector to wait for."},
					"timeout_ms": map[string]any{"type": "integer", "description": "Selector timeout in milliseconds (100..60000, default 10000)."},
				},
			},
		},
	}
}

func mcpToolNames() map[string]bool {
	out := map[string]bool{}
	for _, tool := range MCPTools() {
		if name, _ := tool["name"].(string); name != "" {
			out[name] = true
		}
	}
	return out
}

// ServeMCP runs a line-delimited JSON-RPC 2.0 MCP server over in/out until
// EOF or context cancellation. Browser processes are started lazily on the
// first browser action and closed before returning. The server name is
// we-mcp-<driver.Name()>; version is reported in serverInfo.
func ServeMCP(ctx context.Context, cfg Config, driver Driver, version string, in io.Reader, out io.Writer) error {
	browser := NewBrowser(cfg, driver)
	defer func() { _ = browser.Close() }()

	done := make(chan struct{})
	defer close(done)
	if closer, ok := in.(io.Closer); ok {
		go func() {
			select {
			case <-ctx.Done():
				_ = closer.Close()
			case <-done:
			}
		}()
	}

	br := bufio.NewReaderSize(in, 64*1024)
	bw := bufio.NewWriter(out)
	known := mcpToolNames()
	for {
		line, err := readLimitedLine(br, mcpMaxLineBytes)
		if err != nil {
			if errors.Is(err, io.EOF) || ctx.Err() != nil || errors.Is(err, os.ErrClosed) {
				return nil
			}
			return err
		}
		line = []byte(strings.TrimSpace(string(line)))
		if len(line) == 0 {
			continue
		}
		resp := handleMCPRequest(ctx, browser, known, line, version)
		if resp == nil {
			continue
		}
		data, merr := json.Marshal(resp)
		if merr != nil {
			return fmt.Errorf("mcp: encode response: %w", merr)
		}
		if _, err := bw.Write(append(data, '\n')); err != nil {
			return err
		}
		if err := bw.Flush(); err != nil {
			return err
		}
	}
}

func handleMCPRequest(ctx context.Context, browser *Browser, known map[string]bool, line []byte, version string) *mcpResponse {
	var req mcpRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return &mcpResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &mcpError{Code: -32700, Message: "parse error: invalid JSON"}}
	}
	notification := len(req.ID) == 0 || string(req.ID) == "null"
	if req.JSONRPC != "" && req.JSONRPC != "2.0" {
		if notification {
			return nil
		}
		return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: &mcpError{Code: -32600, Message: "invalid request: jsonrpc must be 2.0"}}
	}
	if notification {
		// notifications/initialized, notifications/cancelled and unknown
		// notifications never receive a response.
		return nil
	}
	fail := func(code int, msg string) *mcpResponse {
		return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: &mcpError{Code: code, Message: msg}}
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 {
			_ = json.Unmarshal(req.Params, &p)
		}
		proto := strings.TrimSpace(p.ProtocolVersion)
		if proto == "" {
			proto = mcpProtocolVersion
		}
		return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
			"protocolVersion": proto,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "we-mcp-" + browser.driver.Name(), "version": version},
			"instructions":    "Use browser_status first, then browser_snapshot to see page text and element refs. Use browser_navigate, browser_click, browser_type, browser_evaluate, browser_screenshot and browser_wait. Refs are short-lived; take a new snapshot after clicks or navigation.",
		}}
	case "ping":
		return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": MCPTools()}}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if len(req.Params) == 0 || json.Unmarshal(req.Params, &p) != nil {
			return fail(-32602, "invalid params: expected {name, arguments}")
		}
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" {
			return fail(-32602, "invalid params: tool name is required")
		}
		if !known[p.Name] {
			return fail(-32602, "unknown tool: "+p.Name)
		}
		text, isErr := callMCPTool(ctx, browser, p.Name, p.Arguments)
		return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": isErr,
		}}
	default:
		return fail(-32601, "method not found: "+req.Method)
	}
}

func decodeArgs(args map[string]any, out any) error {
	if args == nil {
		args = map[string]any{}
	}
	data, err := json.Marshal(args)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

func callMCPTool(ctx context.Context, b *Browser, name string, args map[string]any) (string, bool) {
	fail := func(err error) (string, bool) {
		if err == nil {
			err = errors.New("unknown error")
		}
		return "error: " + err.Error(), true
	}
	switch name {
	case "browser_status":
		st, err := b.Status(ctx)
		if err != nil {
			return fail(err)
		}
		mode := "launched"
		if st.Attached {
			mode = "attached"
		}
		var out strings.Builder
		fmt.Fprintf(&out, "mode: %s\nheadless: %t\nport: %d\nprofile: %s\n", mode, st.Headless, st.Port, st.ProfileDir)
		if st.Binary != "" {
			fmt.Fprintf(&out, "binary: %s\n", st.Binary)
		}
		if st.BrowserVersion != "" {
			fmt.Fprintf(&out, "browser: %s\n", st.BrowserVersion)
		}
		if st.ActiveContext != "" {
			fmt.Fprintf(&out, "active: %s\n", st.ActiveContext)
		}
		writeTabs(&out, st.Tabs)
		return strings.TrimRight(out.String(), "\n"), false
	case "browser_tabs":
		var in struct {
			Action string `json:"action"`
			URL    string `json:"url"`
			Tab    string `json:"tab"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return fail(err)
		}
		action := strings.ToLower(strings.TrimSpace(in.Action))
		if action == "" {
			action = "list"
		}
		var prefix string
		switch action {
		case "list":
		case "new":
			tab, err := b.NewTab(ctx, in.URL)
			if err != nil {
				return fail(err)
			}
			prefix = fmt.Sprintf("opened tab %s (%s)\n", tab.Context, tab.URL)
		case "switch":
			if err := b.SwitchTab(ctx, in.Tab); err != nil {
				return fail(err)
			}
			prefix = fmt.Sprintf("active tab: %s\n", strings.TrimSpace(in.Tab))
		case "close":
			if err := b.CloseTab(ctx, in.Tab); err != nil {
				return fail(err)
			}
			prefix = fmt.Sprintf("closed tab: %s\n", strings.TrimSpace(in.Tab))
		default:
			return fail(fmt.Errorf("unknown action %q (use list, new, switch or close)", in.Action))
		}
		tabs, err := b.Tabs(ctx)
		if err != nil {
			return fail(err)
		}
		var out strings.Builder
		out.WriteString(prefix)
		writeTabs(&out, tabs)
		return strings.TrimRight(out.String(), "\n"), false
	case "browser_navigate":
		var in struct {
			URL string `json:"url"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return fail(err)
		}
		page, err := b.Navigate(ctx, in.URL)
		if err != nil {
			return fail(err)
		}
		return fmt.Sprintf("navigated: %s\ntitle: %s\ncontext: %s", page.URL, page.Title, page.Context), false
	case "browser_snapshot":
		snap, err := b.Snapshot(ctx)
		if err != nil {
			return fail(err)
		}
		var out strings.Builder
		fmt.Fprintf(&out, "url: %s\ntitle: %s\n", snap.URL, snap.Title)
		if len(snap.Elements) == 0 {
			out.WriteString("elements: (none)\n")
		} else {
			out.WriteString("elements:\n")
			for _, el := range snap.Elements {
				role := el.Role
				if role == "" {
					role = el.Tag
				}
				fmt.Fprintf(&out, "  [%s] %s %q", el.Selector, role, el.Name)
				if el.Type != "" {
					fmt.Fprintf(&out, " type=%s", el.Type)
				}
				if el.Disabled {
					out.WriteString(" disabled")
				}
				out.WriteString("\n")
			}
		}
		out.WriteString("text:\n")
		if snap.Text == "" {
			out.WriteString("(empty)")
		} else {
			out.WriteString(snap.Text)
		}
		return strings.TrimRight(out.String(), "\n"), false
	case "browser_click":
		var in struct {
			Ref      string `json:"ref"`
			Selector string `json:"selector"`
			WaitMS   int    `json:"wait_ms"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return fail(err)
		}
		if err := b.Click(ctx, in.Ref, in.Selector, in.WaitMS); err != nil {
			return fail(err)
		}
		target := strings.TrimSpace(in.Ref)
		if target == "" {
			target = strings.TrimSpace(in.Selector)
		}
		return "clicked " + target, false
	case "browser_type":
		var in struct {
			Ref      string `json:"ref"`
			Selector string `json:"selector"`
			Text     string `json:"text"`
			Clear    *bool  `json:"clear"`
			Submit   bool   `json:"submit"`
			WaitMS   int    `json:"wait_ms"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return fail(err)
		}
		clear := true
		if in.Clear != nil {
			clear = *in.Clear
		}
		if err := b.Type(ctx, in.Ref, in.Selector, in.Text, clear, in.Submit, in.WaitMS); err != nil {
			return fail(err)
		}
		target := strings.TrimSpace(in.Ref)
		if target == "" {
			target = strings.TrimSpace(in.Selector)
		}
		return fmt.Sprintf("typed %d characters into %s", len([]rune(in.Text)), target), false
	case "browser_evaluate":
		var in struct {
			Expression string `json:"expression"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return fail(err)
		}
		val, err := b.Evaluate(ctx, in.Expression)
		if err != nil {
			return fail(err)
		}
		return val, false
	case "browser_screenshot":
		var in struct {
			Path string `json:"path"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return fail(err)
		}
		path, n, err := b.Screenshot(ctx, in.Path)
		if err != nil {
			return fail(err)
		}
		return fmt.Sprintf("screenshot: %s (%d bytes)", path, n), false
	case "browser_wait":
		var in struct {
			MS        int    `json:"ms"`
			Selector  string `json:"selector"`
			TimeoutMS int    `json:"timeout_ms"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return fail(err)
		}
		if err := b.Wait(ctx, in.MS, in.Selector, in.TimeoutMS); err != nil {
			return fail(err)
		}
		if in.MS > 0 {
			return fmt.Sprintf("waited %d ms", in.MS), false
		}
		return "selector matched: " + strings.TrimSpace(in.Selector), false
	default:
		return fail(errors.New("unknown tool: " + name))
	}
}

func writeTabs(out *strings.Builder, tabs []Tab) {
	if len(tabs) == 0 {
		out.WriteString("tabs: (none)\n")
		return
	}
	out.WriteString("tabs:\n")
	for i, tab := range tabs {
		mark := " "
		if tab.Active {
			mark = "*"
		}
		fmt.Fprintf(out, "  %d. [%s] %s  %s", i+1, mark, tab.Context, tab.URL)
		if tab.Title != "" {
			fmt.Fprintf(out, "  — %s", tab.Title)
		}
		out.WriteString("\n")
	}
}

func readLimitedLine(br *bufio.Reader, max int) ([]byte, error) {
	var out []byte
	for {
		frag, err := br.ReadSlice('\n')
		out = append(out, frag...)
		if len(out) > max {
			return nil, fmt.Errorf("mcp: request line exceeds %d bytes", max)
		}
		if err == nil {
			return out, nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return out, err
	}
}

// EOF: "mcp.go"
