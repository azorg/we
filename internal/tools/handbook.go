// File: "handbook.go"

package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/azorg/we/internal/handbook"
)

// handbookToolName is the built-in read-only handbook tool name.
const handbookToolName = "handbook"

// handbookMaxReadBytes bounds one tool read result sent to the model.
const handbookMaxReadBytes = 12000

// handbookInput is the JSON input of the handbook tool.
type handbookInput struct {
	// Action is list, search or read.
	Action string `json:"action"`

	// Query is the search query or an optional section filter for read.
	Query string `json:"query"`

	// Topic is the topic or document identifier for read.
	Topic string `json:"topic"`

	// Lang is ru or en; empty uses the interface locale with English fallback.
	Lang string `json:"lang"`

	// Limit bounds search results (default 8, max 20).
	Limit int `json:"limit"`
}

// registerHandbookTool registers the read-only handbook built-in.
func registerHandbookTool(r *Registry) {
	r.Register(Tool{
		Name:        handbookToolName,
		Description: "Read the built-in we handbook (user documentation for we itself: CLI, TUI, footer, configuration, models, permissions, redaction, subagents, MCP, extensions API, troubleshooting). Actions: list, search, read. Use only when the user asks about we itself; never for project code. Offline, read-only, bounded results; full/export are CLI-only.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{"type": "string", "enum": []any{"list", "search", "read"}, "description": "Query action."},
				"query":  map[string]any{"type": "string", "description": "Search query (search) or section filter (read); colloquial forms are expanded from the terms glossary."},
				"topic":  map[string]any{"type": "string", "description": "Topic or document id for read (run list or search first)."},
				"lang":   map[string]any{"type": "string", "enum": []any{"ru", "en"}, "description": "Handbook language (default from locale, fallback en)."},
				"limit":  map[string]any{"type": "integer", "description": "Maximum search results (default 8, max 20)."},
			},
			"required": []any{"action"},
		},
		Handler: handleHandbook,
	})
}

// handleHandbook serves handbook list/search/read calls.
func handleHandbook(_ context.Context, _ string, raw json.RawMessage, _ Policy) (Result, error) {
	var in handbookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	lang := handbook.ResolveLang("")
	if strings.TrimSpace(in.Lang) != "" {
		norm := handbook.NormalizeLang(in.Lang)
		if norm == "" {
			return Result{Output: fmt.Sprintf("handbook: invalid lang %q (use ru or en)", in.Lang), IsError: true}, nil
		}
		lang = norm
	}
	switch strings.ToLower(strings.TrimSpace(in.Action)) {
	case "list":
		var b strings.Builder
		for _, e := range handbook.List(lang) {
			fmt.Fprintf(&b, "%s (%s) — %s", e.ID, e.Kind, e.Title)
			if e.Summary != "" {
				fmt.Fprintf(&b, ": %s", e.Summary)
			}
			b.WriteString("\n")
		}
		return Result{Output: strings.TrimRight(b.String(), "\n")}, nil
	case "search":
		query := strings.TrimSpace(in.Query)
		if query == "" {
			return Result{Output: "handbook: search requires a query", IsError: true}, nil
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 8
		}
		if limit > 20 {
			limit = 20
		}
		hits := handbook.Search(lang, query, limit)
		if len(hits) == 0 {
			return Result{Output: "no matches in the we handbook"}, nil
		}
		var b strings.Builder
		for _, h := range hits {
			fmt.Fprintf(&b, "%s (%s) — %s\n", h.ID, h.Kind, h.Title)
			for _, line := range h.Lines {
				fmt.Fprintf(&b, "  %s\n", line)
			}
		}
		return Result{Output: strings.TrimRight(b.String(), "\n")}, nil
	case "read":
		topic := strings.TrimSpace(in.Topic)
		if topic == "" {
			return Result{Output: "handbook: read requires a topic", IsError: true}, nil
		}
		content, ok := handbook.Show(lang, topic)
		if !ok {
			return Result{Output: fmt.Sprintf("handbook: unknown topic %q; use list or search first%s", topic, handbookSuggestions(lang, topic)), IsError: true}, nil
		}
		if filter := strings.TrimSpace(in.Query); filter != "" {
			section := handbook.Section(content, filter)
			if section == "" {
				return Result{Output: fmt.Sprintf("handbook: section %q not found in %s; try list or search%s", filter, topic, handbookSuggestions(lang, filter)), IsError: true}, nil
			}
			content = section
		}
		if len(content) > handbookMaxReadBytes {
			cut := content[:handbookMaxReadBytes]
			if idx := strings.LastIndex(cut, "\n"); idx > handbookMaxReadBytes/2 {
				cut = cut[:idx]
			}
			content = cut + "\n...[truncated; read a more specific topic or section]"
		}
		return Result{Output: strings.TrimRight(content, "\n")}, nil
	default:
		return Result{Output: fmt.Sprintf("handbook: unknown action %q (use list, search or read)", in.Action), IsError: true}, nil
	}
}

// handbookSuggestions returns compact topic suggestions for a failed read so
// the model can correct a guessed topic/section instead of retrying variants.
func handbookSuggestions(lang, query string) string {
	hits := handbook.Search(lang, query, 3)
	if len(hits) == 0 {
		return ""
	}
	ids := make([]string, 0, len(hits))
	for _, hit := range hits {
		if hit.ID != "" {
			ids = append(ids, hit.ID)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	return "; suggested topics: " + strings.Join(ids, ", ")
}

// EOF: "handbook.go"
