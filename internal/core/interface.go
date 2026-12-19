// File: "interface.go"

package core

import (
	"context"
	"io"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/tools"
)

// PermissionMode controls which tools may run non-interactively.
type PermissionMode string

const (
	// PermissionAsk denies writes and shell commands in non-interactive mode.
	PermissionAsk PermissionMode = "ask"
	// PermissionAcceptEdits allows writes/edits but denies shell commands.
	PermissionAcceptEdits PermissionMode = "accept-edits"
	// PermissionFullAccess allows all built-in tools.
	PermissionFullAccess PermissionMode = "full-access"
)

// MessagesClient is the LLM provider component used by the loop.
type MessagesClient interface {
	// Messages performs one Messages API request.
	Messages(ctx context.Context, req llm.Request) (*llm.Response, error)
}

// Options configures one agent loop run.
type Options struct {
	// WorkDir is the working directory for tools and context files.
	WorkDir string

	// Model is the provider model identifier.
	Model string

	// MaxTokens limits each model response.
	MaxTokens int

	// MaxSteps limits LLM/tool iterations.
	MaxSteps int

	// SystemPrompt overrides the built-in system prompt when non-empty.
	SystemPrompt string

	// Mode is the permission mode.
	Mode PermissionMode

	// Registry is the tool registry; NewBuiltins is used when nil.
	Registry *tools.Registry

	// Client is the LLM provider client (required).
	Client MessagesClient

	// Stdout receives final output; Stderr receives tool status lines.
	Stdout io.Writer
	Stderr io.Writer
}

// Loop is the agent-loop component contract.
type Loop interface {
	// Run executes one user prompt and returns the final assistant text.
	Run(ctx context.Context, opts Options, prompt string) (string, error)
}

// Compile-time check for the loop implementation.
var _ Loop = runner{}

// EOF: "interface.go"
