// File: "defaults.go"

package mcp

import "time"

// Default MCP transport and configuration values.
const (
	// DefaultTimeout bounds each transport request.
	DefaultTimeout = 15 * time.Second

	// DefaultCloseTimeout bounds graceful stdio shutdown.
	DefaultCloseTimeout = 2 * time.Second

	// DefaultOAuthTimeout bounds the interactive OAuth browser flow.
	DefaultOAuthTimeout = 300 * time.Second

	// DefaultAgentDirName is the fallback agent directory name.
	DefaultAgentDirName = ".we"

	// DefaultConfigFileName is the default MCP configuration filename.
	DefaultConfigFileName = "mcp.yaml"
)

// EOF: "defaults.go"
