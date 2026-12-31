// File: "idx_tool.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/azorg/we/internal/idxsvc"
	"github.com/azorg/we/internal/tools"
)

// idxToolInput is the input schema of the facade-backed idx agent tool.
type idxToolInput struct {
	Action   string `json:"action"`
	Query    string `json:"query"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Filter   string `json:"filter"`
	Limit    int    `json:"limit"`
	Language string `json:"language"`
	Provider string `json:"provider"`
}

// registerIndexTool registers the read-only idx agent tool only when at least
// one enabled, non-revoked index provider is active. Without an active
// provider the tool is absent and no provider scan or cache access happens.
func registerIndexTool(reg *tools.Registry, idxReg *idxsvc.Registry) {
	if reg == nil || idxReg == nil || !idxReg.HasActive() {
		return
	}
	reg.Register(tools.Tool{
		Name:        "idx",
		Description: "Query the workspace index through active extension index providers (read-only). Actions: search, sym, refs, file, map, docs, stats. Results use compact path:start-end ranges so only the needed lines are read afterwards.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action":   map[string]any{"type": "string", "enum": []any{"search", "sym", "refs", "file", "map", "docs", "stats"}, "description": "Query action."},
				"query":    map[string]any{"type": "string", "description": "Search text, symbol name, refs name, path substring or filter (required except map/docs/stats)."},
				"name":     map[string]any{"type": "string", "description": "Optional name used as the query when query is empty."},
				"path":     map[string]any{"type": "string", "description": "Optional path filter; also used as the query for file when query is empty."},
				"filter":   map[string]any{"type": "string", "description": "Optional map/docs filter when query is empty."},
				"limit":    map[string]any{"type": "integer", "description": "Maximum number of hits (default 200, max 500)."},
				"language": map[string]any{"type": "string", "description": "Optional language filter selecting providers that declare it."},
				"provider": map[string]any{"type": "string", "description": "Optional provider id filter."},
			},
			"required": []any{"action"},
		},
		Handler: func(ctx context.Context, _ string, raw json.RawMessage, _ tools.Policy) (tools.Result, error) {
			return handleIndexTool(ctx, idxReg, raw)
		},
	})
}

// handleIndexTool executes one idx agent tool call through the index facade.
func handleIndexTool(ctx context.Context, idxReg *idxsvc.Registry, raw json.RawMessage) (tools.Result, error) {
	var in idxToolInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return tools.Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	action, err := normalizeIndexAction(in.Action)
	if err != nil {
		return tools.Result{Output: err.Error(), IsError: true}, nil
	}
	query := strings.TrimSpace(in.Query)
	switch action {
	case "search", "sym", "refs":
		if query == "" {
			query = firstNonEmptyValue(in.Name, in.Path)
		}
	case "file":
		if query == "" {
			query = firstNonEmptyValue(in.Path, in.Name)
		}
	case "map", "docs":
		if query == "" {
			query = firstNonEmptyValue(in.Filter, in.Name, in.Path)
		}
	}
	limit := in.Limit
	if limit == 0 {
		limit = tools.SearchLines(ctx)
	}
	if limit > idxsvc.MaxLimit {
		limit = idxsvc.MaxLimit
	}
	res, err := idxReg.Run(ctx, idxsvc.Request{
		Action:   action,
		Query:    query,
		Path:     strings.TrimSpace(in.Path),
		Language: strings.TrimSpace(in.Language),
		Provider: strings.TrimSpace(in.Provider),
		Limit:    limit,
	})
	if ctxErr := ctx.Err(); ctxErr != nil {
		return tools.Result{}, ctxErr
	}
	if err != nil {
		return tools.Result{Output: "idx: " + err.Error(), IsError: true}, nil
	}
	return tools.Result{Output: tools.TruncateOutput(res.Text, tools.OutputBytes(ctx))}, nil
}

// normalizeIndexAction maps user tool action aliases to canonical actions.
func normalizeIndexAction(action string) (string, error) {
	a := strings.ToLower(strings.TrimSpace(action))
	if a == "symbol" {
		a = "sym"
	}
	switch a {
	case "search", "sym", "refs", "file", "map", "docs", "stats":
		return a, nil
	}
	return "", fmt.Errorf("unknown idx action %q (search|sym|refs|file|map|docs|stats)", idxsvc.RedactText(action))
}

// firstNonEmptyValue returns the first non-empty trimmed value.
func firstNonEmptyValue(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// EOF: "idx_tool.go"
