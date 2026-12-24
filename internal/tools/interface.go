// File: "interface.go"

package tools

import (
	"context"
	"encoding/json"
	"sync/atomic"
)

// Result is the outcome of one tool execution.
type Result struct {
	// Output is the textual tool result returned to the model.
	Output string

	// IsError marks a failed tool result.
	IsError bool
}

// Handler executes a tool with raw JSON input under the given guard policy.
type Handler func(ctx context.Context, workDir string, input json.RawMessage, pol Policy) (Result, error)

// Tool is one registered tool.
type Tool struct {
	// Name is the unique tool name.
	Name string

	// Description is shown to the model.
	Description string

	// Schema is the JSON Schema for tool input.
	Schema map[string]any

	// Handler executes the tool.
	Handler Handler
}

// AvailabilityFunc reports whether a registered tool is currently available
// and, when it is not, a short reason shown to the model. Registries consult
// it on every call so a run in flight picks up tool-set changes (for example
// /web on|off) on its next model step.
type AvailabilityFunc func(name string) (available bool, reason string)

// Registry is the tool registry component used by the agent loop.
type Registry struct {
	tools map[string]Tool
	order []string
	avail atomic.Pointer[AvailabilityFunc]
}

// Compile-time interface assertion for the registry component.
var _ interface {
	Register(Tool)
	Get(string) (Tool, bool)
	Names() []string
} = (*Registry)(nil)

// EOF: "interface.go"
