// File: "defaults.go"

package cmd

import (
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/mcp"
)

// Default CLI timeouts, limits and permissions.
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

// EOF: "defaults.go"
