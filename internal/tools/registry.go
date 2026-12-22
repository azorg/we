// File: "registry.go"

package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// NewRegistry returns an empty tool registry.
func NewRegistry() *Registry {
	return &Registry{tools: make(map[string]Tool)}
}

// Register adds or replaces a tool by name.
func (r *Registry) Register(tool Tool) {
	if tool.Name == "" {
		return
	}
	if _, exists := r.tools[tool.Name]; !exists {
		r.order = append(r.order, tool.Name)
	}
	r.tools[tool.Name] = tool
}

// SetAvailability installs an optional availability filter that Names,
// SortedNames, Get and ExecuteWithPolicy consult on every call (TD-014). A
// nil filter makes every registered tool available.
func (r *Registry) SetAvailability(fn AvailabilityFunc) {
	if fn == nil {
		r.avail.Store(nil)
		return
	}
	r.avail.Store(&fn)
}

// available reports whether name may be used right now plus the reason when
// it may not. Safe for concurrent use: the filter is read atomically and is
// expected to read its own thread-safe state.
func (r *Registry) available(name string) (bool, string) {
	fn := r.avail.Load()
	if fn == nil {
		return true, ""
	}
	return (*fn)(name)
}

// DisabledReason reports why a registered tool is currently unavailable. It
// returns "" when the tool is available or not registered at all.
func (r *Registry) DisabledReason(name string) string {
	if _, ok := r.tools[name]; !ok {
		return ""
	}
	if ok, reason := r.available(name); !ok {
		if strings.TrimSpace(reason) == "" {
			return "not available in the current run"
		}
		return reason
	}
	return ""
}

// Get returns a tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	if ok, _ := r.available(name); !ok {
		return Tool{}, false
	}
	tool, ok := r.tools[name]
	return tool, ok
}

// Names returns available registered tool names in registration order.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.order))
	for _, name := range r.order {
		if ok, _ := r.available(name); !ok {
			continue
		}
		out = append(out, name)
	}
	return out
}

// SortedNames returns registered tool names sorted alphabetically.
func (r *Registry) SortedNames() []string {
	out := r.Names()
	sort.Strings(out)
	return out
}

// Execute runs a tool with raw JSON input under the strict guard policy.
func (r *Registry) Execute(ctx context.Context, workDir, name string, input json.RawMessage) (Result, error) {
	return r.ExecuteWithPolicy(ctx, workDir, name, input, StrictPolicy())
}

// ExecuteWithPolicy runs a tool with raw JSON input under pol.
func (r *Registry) ExecuteWithPolicy(ctx context.Context, workDir, name string, input json.RawMessage, pol Policy) (Result, error) {
	tool, ok := r.Get(name)
	if !ok {
		if reason := r.DisabledReason(name); reason != "" {
			return Result{Output: fmt.Sprintf("tool disabled: %s (%s)", name, reason), IsError: true}, nil
		}
		return Result{Output: fmt.Sprintf("unknown tool: %s", name), IsError: true}, nil
	}
	if len(input) == 0 {
		input = json.RawMessage(`{}`)
	}
	return tool.Handler(ctx, workDir, input, pol)
}

// EOF: "registry.go"
