// File: "idx.go"

package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/azorg/we/internal/ext-idx"
	"github.com/azorg/we/internal/idx"
)

func init() {
	idx.SetSourceAnalyzer(idxlua.NewBuiltin())
}

// idxInput is the input schema of the built-in idx tool.
type idxInput struct {
	Action string `json:"action"`
	Query  string `json:"query"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Filter string `json:"filter"`
	Limit  int    `json:"limit"`
}

// handleIdx queries the workspace index (read-only, auto-refreshed).
func handleIdx(ctx context.Context, workDir string, raw json.RawMessage, _ Policy) (Result, error) {
	var in idxInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	action, err := idx.NormalizeAction(in.Action)
	if err != nil {
		return Result{Output: err.Error(), IsError: true}, nil
	}
	query := strings.TrimSpace(in.Query)
	switch action {
	case "search":
		if query == "" {
			query = firstNonEmptyString(in.Name, in.Path)
		}
	case "sym":
		if query == "" {
			query = firstNonEmptyString(in.Name, in.Path)
		}
	case "refs":
		if query == "" {
			query = firstNonEmptyString(in.Name, in.Path)
		}
	case "file":
		if query == "" {
			query = firstNonEmptyString(in.Path, in.Name)
		}
	case "map", "docs":
		if query == "" {
			query = firstNonEmptyString(in.Filter, in.Name, in.Path)
		}
	}
	if query == "" && action != "map" && action != "docs" && action != "stats" {
		return Result{Output: fmt.Sprintf("idx %s: query is required", action), IsError: true}, nil
	}
	root := workDir
	if resolved, rerr := idx.FindRoot(workDir); rerr == nil {
		root = resolved
	}
	limit := in.Limit
	if limit <= 0 {
		limit = limitsFrom(ctx).maxSearchLines()
	}
	if limit > idx.MaxLimit {
		limit = idx.MaxLimit
	}
	resp, err := idx.RunContext(ctx, root, action, query, limit)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Result{}, ctxErr
	}
	if err != nil {
		return Result{Output: "idx: " + err.Error(), IsError: true}, nil
	}
	maxBytes := limitsFrom(ctx).maxOutputBytes()
	return Result{Output: idx.TruncateOutput(resp.Text(), maxBytes)}, nil
}

// firstNonEmptyString returns the first non-empty trimmed value.
func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// EOF: "idx.go"
