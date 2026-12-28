// File: "tool_logging.go"

package cmd

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/xlog/logx"
)

func logToolStart(logger *logx.Logger, msg string, registry *tools.Registry, ev core.Event, attrs ...any) {
	if !logger.Enabled(context.Background(), slog.LevelDebug) {
		return
	}
	attrs = append(attrs, "tool", ev.Tool)
	// Raw values and undeclared keys can contain user content or secrets.
	if tool, ok := registry.Get(ev.Tool); ok && len(ev.Input) <= 64<<10 {
		if props, ok := tool.Schema["properties"].(map[string]any); ok {
			var input map[string]json.RawMessage
			if json.Unmarshal([]byte(ev.Input), &input) == nil {
				var names []string
				for name := range input {
					if _, declared := props[name]; declared && len(name) <= 64 {
						names = append(names, name)
					}
				}
				slices.Sort(names)
				if len(names) > 0 {
					attrs = append(attrs, "arg_names", names[:min(len(names), 32)])
				}
			}
		}
	}
	logger.Debug(msg, attrs...)
}

func logToolEnd(logger *logx.Logger, msg string, ev core.Event, attrs ...any) {
	attrs = append(attrs, "tool", ev.Tool, "error", ev.IsError, "duration_ms", ev.DurationMs)
	if ev.IsError {
		logger.Debug(msg, attrs...)
	} else {
		logger.Trace(msg, attrs...)
	}
}

// EOF: "tool_logging.go"
