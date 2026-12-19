// File: "registry.go"

package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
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

// Get returns a tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	tool, ok := r.tools[name]
	return tool, ok
}

// Names returns registered tool names in registration order.
func (r *Registry) Names() []string {
	out := append([]string(nil), r.order...)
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
		return Result{Output: fmt.Sprintf("unknown tool: %s", name), IsError: true}, nil
	}
	if len(input) == 0 {
		input = json.RawMessage(`{}`)
	}
	return tool.Handler(ctx, workDir, input, pol)
}

// EOF: "registry.go"
