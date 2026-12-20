// File: "interface.go"

package cmd

import (
	"context"
	"io"
)

// IO groups the standard streams used by the dispatcher and applets.
type IO struct {
	// Stdin is the input stream (reserved for interactive applets).
	Stdin io.Reader

	// Stdout is the normal output stream; protocol output must not mix
	// with diagnostics.
	Stdout io.Writer

	// Stderr is the diagnostic/error stream.
	Stderr io.Writer
}

// VersionInfo describes the build metadata provider used by the dispatcher.
type VersionInfo interface {
	// BuildInfo returns the formatted version string for --version output.
	BuildInfo() string
}

// App describes one CLI applet.
type App interface {
	// Name returns the command name used in "we <name>".
	Name() string

	// Description returns a short one-line help description.
	Description() string

	// Run executes the applet with the remaining positional arguments and
	// returns a process exit code (0 ok, 1 failure, 2 usage).
	Run(ctx context.Context, io IO, args []string) int
}

// component is the dispatcher implementation of the command component.
// It is documented here as the structural contract implemented by Main.
type component struct{}

// Run implements App for the dispatcher's internal component check.
func (component) Run(context.Context, IO, []string) int { return 0 }

// Name implements App for the dispatcher's internal component check.
func (component) Name() string { return "we" }

// Description implements App for the dispatcher's internal component check.
func (component) Description() string { return "We Extend command dispatcher" }

var _ App = component{}

// EOF: "interface.go"
