// File: "interface.go"

package tui

import (
	"context"
	"io"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/redact"
	sessionpkg "github.com/azorg/we/internal/session"
)

// Streams groups the terminal streams used by the TUI.
type Streams struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Executor runs one prompt through the agent core using the requested mode,
// model and approver. It is provided by cmd/we so the TUI reuses the core.
type Executor func(ctx context.Context, prompt string, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver, onEvent func(core.Event)) (core.Result, error)

// Options configures one TUI session.
type Options struct {
	Streams      Streams
	WorkDir      string
	Config       config.Config
	Permissions  *perm.Service
	Redaction    *redact.Engine
	ModelRef     string
	TuiMode      string
	Thinking     string
	Mode         core.PermissionMode
	Executor     Executor
	SessionStore *sessionpkg.FileStore
	// InitialSession preloads an existing or forked session into the TUI.
	InitialSession *sessionpkg.Session
	// SessionName sets the display name for a newly started session.
	SessionName string
	// Resume opens the interactive session picker on startup.
	Resume bool
	// ModelsPatterns limits the model picker and Ctrl+P cycling to matches.
	ModelsPatterns []string
	// ProjectTrusted overrides the stored project trust decision when non-nil.
	ProjectTrusted *bool
	// SkipSetupWizard disables auto-opening the setup wizard on missing config.
	SkipSetupWizard bool
}

// App is the TUI component contract.
type App interface {
	// Run starts the interactive session and returns when the user exits.
	Run(ctx context.Context, opts Options) error
}

// EOF: "interface.go"
