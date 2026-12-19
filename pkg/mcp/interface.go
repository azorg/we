// File: "interface.go"

package mcp

// Server describes one MCP server configuration entry.
type Server struct {
	// Command is the stdio executable (for stdio transport).
	Command string `yaml:"command,omitempty" json:"command,omitempty"`
	// Args are stdio command arguments.
	Args []string `yaml:"args,omitempty" json:"args,omitempty"`
	// Env are extra environment variables for the stdio process.
	Env map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	// Cwd is the working directory for the stdio process.
	Cwd string `yaml:"cwd,omitempty" json:"cwd,omitempty"`
	// URL is the HTTP/SSE endpoint (for remote transport).
	URL string `yaml:"url,omitempty" json:"url,omitempty"`
	// Headers are extra HTTP headers for the remote transport.
	Headers map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`
	// Enabled controls whether the server is active (default true).
	Enabled *bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	// Exposure controls tool exposure: direct, codemode, or deferred.
	Exposure string `yaml:"exposure,omitempty" json:"exposure,omitempty"`
}

// IsEnabled reports whether the server is enabled (default true).
func (s Server) IsEnabled() bool {
	if s.Enabled == nil {
		return true
	}
	return *s.Enabled
}

// Config is the mcp.yaml/mcp.json configuration document.
type Config struct {
	// Servers maps server names to their configuration.
	Servers map[string]Server `yaml:"servers,omitempty" json:"servers,omitempty"`
}

// EOF: "interface.go"
