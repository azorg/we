// File: "mcp.go"

package idxsvc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// MCP bridge limits and protocol defaults.
const (
	// maxMCPRequestBytes caps one MCP JSON-RPC request line.
	maxMCPRequestBytes = 1 << 20

	// maxMCPOutputBytes caps one MCP tool result text.
	maxMCPOutputBytes = 64 << 10

	// defaultMCPProtocol is the fallback MCP protocol version.
	defaultMCPProtocol = "2024-11-05"
)

// NoProviderDiagnostic is the explicit guidance shown when no index provider
// is active. The CLI, doctor and the MCP bridge share the same wording.
const NoProviderDiagnostic = "no index provider available (install and enable an index provider extension, for example index-go, index-c-family, index-rust, index-docs)"

// rpcRequest is one incoming JSON-RPC 2.0 request or notification.
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// rpcError is one JSON-RPC 2.0 error object.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// rpcResponse is one outgoing JSON-RPC 2.0 response.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// mcpTool is one tool advertised through tools/list.
type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// ServeMCP runs a stdio JSON-RPC 2.0 MCP server backed by reg over in/out
// until EOF.
//
// Supported methods: initialize (echoing the client protocol version),
// notifications/initialized, ping, tools/list and tools/call. Tool errors
// are returned as tool results with isError=true; protocol errors use
// JSON-RPC error codes. A registry without an active provider is still
// served: every tool call fails with the explicit no-provider diagnostic and
// no provider is called.
func ServeMCP(ctx context.Context, reg *Registry, serverVersion string, in io.Reader, out io.Writer) error {
	reader := bufio.NewReaderSize(in, 64*1024)
	writer := bufio.NewWriter(out)
	for {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			resp, notification := handleMCPLine(ctx, reg, serverVersion, line)
			if !notification {
				data, merr := json.Marshal(resp)
				if merr != nil {
					return merr
				}
				if _, werr := writer.Write(append(data, '\n')); werr != nil {
					return werr
				}
				if ferr := writer.Flush(); ferr != nil {
					return ferr
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// handleMCPLine handles one JSON-RPC line and reports notifications.
func handleMCPLine(ctx context.Context, reg *Registry, serverVersion string, line []byte) (rpcResponse, bool) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return rpcResponse{}, true
	}
	if len(trimmed) > maxMCPRequestBytes {
		return errorResponse(nil, -32600, "request too large"), false
	}
	var req rpcRequest
	if err := json.Unmarshal(trimmed, &req); err != nil {
		return errorResponse(nil, -32700, "parse error: "+err.Error()), false
	}
	notification := len(bytes.TrimSpace(req.ID)) == 0
	if strings.TrimSpace(req.Method) == "" {
		if notification {
			return rpcResponse{}, true
		}
		return errorResponse(req.ID, -32600, "invalid request: method is required"), false
	}
	switch req.Method {
	case "notifications/initialized", "initialized":
		return rpcResponse{}, true
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(req.Params, &p)
		proto := strings.TrimSpace(p.ProtocolVersion)
		if proto == "" {
			proto = defaultMCPProtocol
		}
		result := map[string]any{
			"protocolVersion": proto,
			"capabilities": map[string]any{
				"tools": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    "we-idx",
				"version": serverVersion,
			},
			"instructions": "Workspace index of we. Tools: search, symbol, refs, file, map, docs, stats. Results use compact path:start-end ranges.",
		}
		if notification {
			return rpcResponse{}, true
		}
		return okResponse(req.ID, result), false
	case "ping":
		if notification {
			return rpcResponse{}, true
		}
		return okResponse(req.ID, map[string]any{}), false
	case "tools/list":
		if notification {
			return rpcResponse{}, true
		}
		return okResponse(req.ID, map[string]any{"tools": mcpTools()}), false
	case "tools/call":
		if notification {
			return rpcResponse{}, true
		}
		return handleMCPToolCall(ctx, reg, req), false
	default:
		if notification {
			return rpcResponse{}, true
		}
		return errorResponse(req.ID, -32601, "method not found: "+req.Method), false
	}
}

// okResponse builds a successful JSON-RPC response.
func okResponse(id json.RawMessage, result any) rpcResponse {
	if len(bytes.TrimSpace(id)) == 0 {
		id = json.RawMessage("null")
	}
	return rpcResponse{JSONRPC: "2.0", ID: id, Result: result}
}

// errorResponse builds a JSON-RPC error response.
func errorResponse(id json.RawMessage, code int, message string) rpcResponse {
	if len(bytes.TrimSpace(id)) == 0 {
		id = json.RawMessage("null")
	}
	return rpcResponse{
		JSONRPC: "2.0", ID: id,
		Error: &rpcError{Code: code, Message: message},
	}
}

// handleMCPToolCall dispatches tools/call to one index tool.
func handleMCPToolCall(ctx context.Context, reg *Registry, req rpcRequest) rpcResponse {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return errorResponse(req.ID, -32602, "invalid params: "+err.Error())
	}
	if strings.TrimSpace(p.Name) == "" {
		return errorResponse(req.ID, -32602, "tool name is required")
	}
	text, isErr := callMCPTool(ctx, reg, p.Name, p.Arguments)
	result := map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isErr,
	}
	return okResponse(req.ID, result)
}

// callMCPTool executes one MCP tool by name with JSON arguments through the
// facade. The registry may be nil or hold no active provider: the call then
// fails with the explicit no-provider diagnostic without calling anything.
func callMCPTool(ctx context.Context, reg *Registry, name string, raw json.RawMessage) (string, bool) {
	if reg == nil || !reg.HasActive() {
		return RedactText(NoProviderDiagnostic), true
	}
	var args struct {
		Query    string `json:"query"`
		Name     string `json:"name"`
		Path     string `json:"path"`
		Filter   string `json:"filter"`
		Language string `json:"language"`
		Provider string `json:"provider"`
		Limit    int    `json:"limit"`
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
	}
	req := Request{
		Language: strings.TrimSpace(args.Language),
		Provider: strings.TrimSpace(args.Provider),
		Limit:    args.Limit,
	}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "search":
		req.Action = "search"
		req.Query = firstNonEmpty(args.Query, args.Name, args.Path)
		req.Path = strings.TrimSpace(args.Path)
	case "symbol":
		req.Action = "sym"
		req.Query = firstNonEmpty(args.Name, args.Query)
	case "refs":
		req.Action = "refs"
		req.Query = firstNonBlank(args.Name, args.Query)
	case "file":
		req.Action = "file"
		req.Path = firstNonEmpty(args.Path, args.Query)
		req.Query = req.Path
	case "map":
		req.Action = "map"
		req.Query = firstNonEmpty(args.Filter, args.Query)
	case "docs":
		req.Action = "docs"
		req.Query = firstNonEmpty(args.Filter, args.Query)
		req.Path = strings.TrimSpace(args.Path)
	case "stats":
		req.Action = "stats"
	default:
		return "unknown tool: " + RedactText(name), true
	}
	if req.Limit < 0 {
		return "invalid index argument: limit must not be negative", true
	}
	if req.Limit > MaxLimit {
		req.Limit = MaxLimit
	}
	res, err := reg.run(ctx, req, true)
	if err != nil {
		return mcpErrorText(req.Action, err), true
	}
	return truncateMCPText(res.Text), false
}

// mcpErrorText maps a facade error to a safe tool result message. Only known
// sentinel errors are echoed (redacted); anything else stays generic.
func mcpErrorText(action string, err error) string {
	for _, sentinel := range []error{
		ErrNoProvider, ErrInvalidAction, ErrInvalidArgument,
		ErrPartial, ErrProviderFailed, ErrPermissionDenied,
	} {
		if errors.Is(err, sentinel) {
			return RedactText(err.Error())
		}
	}
	if strings.TrimSpace(action) == "" {
		return "idx failed"
	}
	return "idx " + action + " failed"
}

// truncateMCPText caps tool result text at maxMCPOutputBytes with an explicit
// truncation marker.
func truncateMCPText(text string) string {
	if len(text) <= maxMCPOutputBytes {
		return text
	}
	return text[:maxMCPOutputBytes] + "\n...[truncated]"
}

// firstNonEmpty returns the first non-empty trimmed string.
func firstNonEmpty(values ...string) string {
	return strings.TrimSpace(firstNonBlank(values...))
}

// firstNonBlank selects a non-blank string without changing its literal value.
func firstNonBlank(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// mcpTools returns the MCP tool catalog of the index bridge.
func mcpTools() []mcpTool {
	limitProp := map[string]any{
		"type": "integer", "description": "Maximum number of hits (default 200, max 500).",
	}
	languageProp := map[string]any{
		"type": "string", "description": "Restrict the call to providers declaring this language.",
	}
	providerProp := map[string]any{
		"type": "string", "description": "Restrict the call to one provider id.",
	}
	pathProp := map[string]any{
		"type": "string", "description": "Restrict the call to providers owning this file extension.",
	}
	return []mcpTool{
		{
			Name:        "search",
			Description: "Search declarations and documents by case-insensitive substring; returns path:start-end lines with an owner when available.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":    map[string]any{"type": "string", "description": "Text to search for."},
					"limit":    limitProp,
					"language": languageProp,
					"provider": providerProp,
					"path":     pathProp,
				},
				"required": []any{"query"},
			},
		},
		{
			Name:        "symbol",
			Description: "Find declarations of a symbol (exact name, else substring); returns path:start-end lines with an owner when available.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":     map[string]any{"type": "string", "description": "Symbol name."},
					"limit":    limitProp,
					"language": languageProp,
					"provider": providerProp,
				},
				"required": []any{"name"},
			},
		},
		{
			Name:        "refs",
			Description: "Find all mentions of a name in indexed sources and documents; returns path:line lines.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":     map[string]any{"type": "string", "description": "Name to find mentions of."},
					"limit":    limitProp,
					"language": languageProp,
					"provider": providerProp,
				},
				"required": []any{"name"},
			},
		},
		{
			Name:        "file",
			Description: "List declarations, sections and the document entry of files matching a path substring, with an owner when available.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":     map[string]any{"type": "string", "description": "Path substring."},
					"limit":    limitProp,
					"language": languageProp,
					"provider": providerProp,
				},
				"required": []any{"path"},
			},
		},
		{
			Name:        "map",
			Description: "List packages with files, tests and line counts; optional filter substring.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"filter":   map[string]any{"type": "string", "description": "Optional package path substring."},
					"language": languageProp,
					"provider": providerProp,
				},
			},
		},
		{
			Name:        "docs",
			Description: "List indexed documents (path, lines, title); optional filter substring.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"filter":   map[string]any{"type": "string", "description": "Optional path or title substring."},
					"language": languageProp,
					"provider": providerProp,
					"path":     pathProp,
				},
			},
		},
		{
			Name:        "stats",
			Description: "Show per-provider index status, freshness state and counters without rebuilding.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

// EOF: "mcp.go"
