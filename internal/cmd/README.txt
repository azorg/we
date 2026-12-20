package cmd // import "github.com/azorg/we/internal/cmd"

Package cmd implements the command dispatcher for the we binary.

The dispatcher follows the lightweight applet model from cnet/internal/cmd
(D-14): one binary, a shared global flag/help/version path, and small applets
implementing App. It intentionally avoids symlink aliases and keeps parsing
explicit and testable. The initial slice provides only the global help/version
plus the version and help applets; further applets (run, config, ext, mcp, auth,
session, models, doctor) are added on top of the same contract.

FUNCTIONS

func Main(args []string, streams IO) int
    Main runs the we command dispatcher and returns a process exit code.

    args includes argv[0]. The dispatcher supports global --help/-h and
    --version/-v, plus the applets registered in builtinApplets. Unknown
    commands and flags return exit code 2 with a diagnostic on stderr.


TYPES

type App interface {
	// Name returns the command name used in "we <name>".
	Name() string

	// Description returns a short one-line help description.
	Description() string

	// Run executes the applet with the remaining positional arguments and
	// returns a process exit code (0 ok, 1 failure, 2 usage).
	Run(ctx context.Context, io IO, args []string) int
}
    App describes one CLI applet.

type IO struct {
	// Stdin is the input stream (reserved for interactive applets).
	Stdin io.Reader

	// Stdout is the normal output stream; protocol output must not mix
	// with diagnostics.
	Stdout io.Writer

	// Stderr is the diagnostic/error stream.
	Stderr io.Writer
}
    IO groups the standard streams used by the dispatcher and applets.

type VersionInfo interface {
	// BuildInfo returns the formatted version string for --version output.
	BuildInfo() string
}
    VersionInfo describes the build metadata provider used by the dispatcher.

