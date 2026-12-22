// File: "mcp.go"

package idx

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// maxMCPRequestBytes caps one MCP JSON-RPC request line.
const maxMCPRequestBytes = 1 << 20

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

// ServeMCP runs a stdio JSON-RPC 2.0 MCP server over in/out until EOF.
//
// Supported methods: initialize (echoes the client protocol version),
// notifications/initialized, ping, tools/list and tools/call. Tool errors
// are returned as tool results with isError=true; protocol errors use
// JSON-RPC error codes.
func ServeMCP(ctx context.Context, root, serverVersion string, in io.Reader, out io.Writer) error {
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
			resp, notification := handleMCPLine(root, serverVersion, line)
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
func handleMCPLine(root, serverVersion string, line []byte) (rpcResponse, bool) {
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
		return handleMCPToolCall(root, req), false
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
func handleMCPToolCall(root string, req rpcRequest) rpcResponse {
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
	text, isErr := callMCPTool(root, p.Name, p.Arguments)
	result := map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isErr,
	}
	return okResponse(req.ID, result)
}

// callMCPTool executes one MCP tool by name with JSON arguments.
func callMCPTool(root, name string, raw json.RawMessage) (string, bool) {
	var args struct {
		Query  string `json:"query"`
		Name   string `json:"name"`
		Path   string `json:"path"`
		Filter string `json:"filter"`
		Limit  int    `json:"limit"`
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
	}
	var action, query string
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "search":
		action = "search"
		query = firstNonEmpty(args.Query, args.Name, args.Path)
	case "symbol":
		action = "sym"
		query = firstNonEmpty(args.Name, args.Query)
	case "refs":
		action = "refs"
		query = firstNonEmpty(args.Name, args.Query)
	case "file":
		action = "file"
		query = firstNonEmpty(args.Path, args.Query)
	case "map":
		action = "map"
		query = firstNonEmpty(args.Filter, args.Query)
	case "docs":
		action = "docs"
		query = firstNonEmpty(args.Filter, args.Query)
	case "stats":
		action = "stats"
	default:
		return "unknown tool: " + name, true
	}
	resp, err := Run(root, action, query, args.Limit)
	if err != nil {
		return RedactLine(err.Error()), true
	}
	return TruncateOutput(resp.Text(), MaxOutputBytes), false
}

// firstNonEmpty returns the first non-empty trimmed string.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// mcpTools returns the MCP tool catalog of the index bridge.
func mcpTools() []mcpTool {
	limitProp := map[string]any{
		"type": "integer", "description": "Maximum number of hits (default 200, max 500).",
	}
	return []mcpTool{
		{
			Name:        "search",
			Description: "Search declarations and documents by case-insensitive substring; returns compact path:start-end lines.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Text to search for."},
					"limit": limitProp,
				},
				"required": []any{"query"},
			},
		},
		{
			Name:        "symbol",
			Description: "Find declarations of a symbol (exact name, else substring); returns path:start-end lines with kind and doc.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":  map[string]any{"type": "string", "description": "Symbol name."},
					"limit": limitProp,
				},
				"required": []any{"name"},
			},
		},
		{
			Name:        "refs",
			Description: "Find all mentions of a name in indexed sources and documents; returns path:line lines with redacted text.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":  map[string]any{"type": "string", "description": "Name to find mentions of."},
					"limit": limitProp,
				},
				"required": []any{"name"},
			},
		},
		{
			Name:        "file",
			Description: "List declarations, sections and the document entry of files matching a path substring.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":  map[string]any{"type": "string", "description": "Path substring."},
					"limit": limitProp,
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
					"filter": map[string]any{"type": "string", "description": "Optional package path substring."},
				},
			},
		},
		{
			Name:        "docs",
			Description: "List indexed documents (path, lines, title); optional filter substring.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"filter": map[string]any{"type": "string", "description": "Optional path or title substring."},
				},
			},
		},
		{
			Name:        "stats",
			Description: "Show index cache state, schema version, file/declaration/document/package counts.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

// FormatMCPError is a small helper for protocol error messages.
func FormatMCPError(code int, message string) string {
	return fmt.Sprintf("%d %s", code, message)
}

// EOF: "mcp.go"
