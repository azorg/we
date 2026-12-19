// File: "interface.go"

package mcp

import (
	"context"
	"strings"
)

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

// ServerInfo is the initialization result reported by an MCP server.
type ServerInfo struct {
	ProtocolVersion string `json:"protocolVersion"`
	ServerName      string `json:"serverName,omitempty"`
	ServerVersion   string `json:"serverVersion,omitempty"`
}

// Tool is one tool advertised by an MCP server.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"inputSchema,omitempty"`
}

// CallResult is the normalized outcome of tools/call.
type CallResult struct {
	Content []ContentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// ContentItem is one content block returned by an MCP tool.
type ContentItem struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// Text returns concatenated text content.
func (r CallResult) Text() string {
	var out []string
	for _, c := range r.Content {
		if c.Type == "text" && c.Text != "" {
			out = append(out, c.Text)
		}
	}
	return strings.Join(out, "\n")
}

// Client is the common contract for MCP transports (stdio and HTTP).
type Client interface {
	// Initialize performs the initialize handshake.
	Initialize(ctx context.Context) (ServerInfo, error)
	// ListTools returns the tools advertised by the server.
	ListTools(ctx context.Context) ([]Tool, error)
	// CallTool invokes one tool by name with JSON arguments.
	CallTool(ctx context.Context, name string, args map[string]any) (CallResult, error)
	// Close releases transport resources.
	Close() error
}

// EOF: "interface.go"
