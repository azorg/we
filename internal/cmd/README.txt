package cmd // import "github.com/azorg/we/internal/cmd"

Package cmd implements the command dispatcher for the we binary.

The dispatcher follows the lightweight applet model from cnet/internal/cmd
(D-14): one binary, a shared global flag/help/version path, and small applets
implementing App. It intentionally avoids symlink aliases and keeps parsing
explicit and testable. The initial slice provides only the global help/version
plus the version and help applets; further applets (run, config, ext, mcp, auth,
session, models, doctor) are added on top of the same contract.

CONSTANTS

const (
	// DefaultDirPerm is the mode for CLI-created directories.
	DefaultDirPerm = 0o700

	// DefaultConfigDirPerm is the mode for config parent directories.
	DefaultConfigDirPerm = 0o750

	// DefaultConfigFilePerm is the mode for config files.
	DefaultConfigFilePerm = 0o640

	// DefaultFilePerm is the mode for generated diagnostic/export files.
	DefaultFilePerm = 0o600

	// DefaultPublicFilePerm is the mode for public key files.
	DefaultPublicFilePerm = 0o644
)
    Immutable CLI file permissions and shared defaults.

const (
	// DefaultExtensionTimeout bounds extension registration/invocation.
	DefaultExtensionTimeout = time.Duration(config.DefaultExtensionTimeoutSeconds) * time.Second

	// DefaultLuaTimeout bounds the Lua runtime smoke check.
	DefaultLuaTimeout = 2 * time.Second

	// DefaultRuntimeProbeTimeout bounds a Go/Python runtime smoke check.
	DefaultRuntimeProbeTimeout = 5 * time.Second

	// DefaultHTTPProbeTimeout bounds provider endpoint probes.
	DefaultHTTPProbeTimeout = 2 * time.Second

	// DefaultMCPProbeTimeout bounds MCP initialize/tools probes.
	DefaultMCPProbeTimeout = 5 * time.Second

	// DefaultMCPCallTimeout bounds MCP probe/call commands.
	DefaultMCPCallTimeout = 20 * time.Second

	// DefaultMCPRuntimeTimeout bounds MCP runtime calls.
	DefaultMCPRuntimeTimeout = 10 * time.Second

	// DefaultOAuthTimeout bounds interactive OAuth login.
	DefaultOAuthTimeout = mcp.DefaultOAuthTimeout

	// DefaultDiagAuditEntries caps audit entries included in diagnostics.
	DefaultDiagAuditEntries = 200

	// DefaultExtBuildOutputLimit truncates extension build diagnostics.
	DefaultExtBuildOutputLimit = 400

	// DefaultHelpWidth is the default CLI help wrap width.
	DefaultHelpWidth = 80

	// DefaultHelpWrapWidth is the wrapped body width in help output.
	DefaultHelpWrapWidth = 78

	// DefaultHelpDescWrapWidth is the wrapped description width in help output.
	DefaultHelpDescWrapWidth = 72

	// DefaultHelpMinAvail is the minimum help width.
	DefaultHelpMinAvail = 10

	// DefaultStdinReadLimit bounds piped stdin input.
	DefaultStdinReadLimit = 4 << 20

	// DefaultExtensionMaxResponseBytes bounds capability net.request/storage payloads.
	DefaultExtensionMaxResponseBytes = 1 << 20

	// DefaultExtensionEventQueue bounds queued events.emit deliveries.
	DefaultExtensionEventQueue = 64

	// DefaultExtensionLogRate and DefaultExtensionLogBurst bound we.logger records.
	DefaultExtensionLogRate  = 100
	DefaultExtensionLogBurst = 200

	// DefaultInputFileLimit bounds an explicit text attachment read.
	DefaultInputFileLimit = 256 * 1024

	// DefaultRPCScannerInitialBytes and DefaultRPCScannerMaxBytes bound RPC lines.
	DefaultRPCScannerInitialBytes = 64 * 1024
	DefaultRPCScannerMaxBytes     = 4 * 1024 * 1024

	// DefaultSigningKeyDirPerm, DefaultSigningKeyFilePerm and
	// DefaultSigningPubFilePerm are signing key permissions.
	DefaultSigningKeyDirPerm  = 0o700
	DefaultSigningKeyFilePerm = 0o600
	DefaultSigningPubFilePerm = 0o644

	// DefaultGeneratedExtBinaryPerm is the mode for a temporary built binary.
	DefaultGeneratedExtBinaryPerm = 0o755

	// DefaultProbeServerErrorMin is the first HTTP status reported as server error.
	DefaultProbeServerErrorMin = 500
)
    Default CLI timeouts, limits and permissions.

const O_NOFOLLOW = syscall.O_NOFOLLOW
    O_NOFOLLOW is the open(2) flag that rejects a final symlink component when a
    file is created or opened for writing (SPEC-F C-01, D-001).


FUNCTIONS

func HandbookCLIHelp() []handbook.CLIHelp
    HandbookCLIHelp returns the CLI help metadata sorted by command name for the
    embedded handbook reference generator.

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

type TranscriptWriter struct {
	// Has unexported fields.
}
    TranscriptWriter queues formatted records for the TUI service transcript.

func (TranscriptWriter) Close() error
    Close leaves ownership of the UI with the command.

func (TranscriptWriter) IsRotatable() bool
    IsRotatable reports that the transcript is not a file.

func (TranscriptWriter) Rotate() error
    Rotate has no effect on a transcript.

func (w TranscriptWriter) Write(p []byte) (int, error)
    Write leaves terminal sanitization and rendering to the UI event loop.

type VersionInfo interface {
	// BuildInfo returns the formatted version string for --version output.
	BuildInfo() string
}
    VersionInfo describes the build metadata provider used by the dispatcher.

