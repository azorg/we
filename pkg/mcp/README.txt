package mcp // import "github.com/azorg/we/pkg/mcp"


CONSTANTS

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
    Default MCP transport and configuration values.


FUNCTIONS

func GlobalPath(dir string) string
    GlobalPath returns the user MCP config path in dir (YAML default, JSON
    second/legacy).

func ProjectPath(workspace string) string
    ProjectPath returns the project MCP config path for workspace.

func ResolveCommand(command string) string
    ResolveCommand returns the executable path for a stdio MCP server command.
    A command containing a path separator is returned unchanged. A bare name is
    looked up in PATH first, then in the user MCP directory (<agent dir>/mcp)
    and in the system MCP directory (share/we/mcp next to the we executable,
    where `make install` places the external we-mcp-* servers); a name that
    is not found anywhere is returned unchanged so the start error reports the
    configured command.

func Save(path string, cfg Config) error
    Save writes cfg to path atomically (YAML default; JSON if path ends .json).

func ToolsHash(tools []Tool) string
    ToolsHash returns a stable SHA-256 hex digest of tool definitions (name,
    description, input schema), used for MCP rug-pull detection.

func Validate(name string, s Server) error
    Validate checks a server entry.


TYPES

type CallResult struct {
	Content []ContentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}
    CallResult is the normalized outcome of tools/call.

func (r CallResult) Text() string
    Text returns concatenated text content.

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
    Client is the common contract for MCP transports (stdio and HTTP).

func StartClient(server Server) (Client, error)
    StartClient launches a stdio or HTTP MCP client based on the server entry.

type Config struct {
	// Servers maps server names to their configuration.
	Servers map[string]Server `yaml:"servers,omitempty" json:"servers,omitempty"`
}
    Config is the mcp.yaml/mcp.json configuration document.

func Effective(dir, workspace string) (Config, error)
    Effective loads user config and optional project config for workspace.

func Load(path string) (Config, error)
    Load reads a config file (missing file => empty config).

func Merge(user, project Config) Config
    Merge combines user and project configs (project overrides same names).

func (c Config) Names() []string
    Names returns sorted server names.

type ContentItem struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}
    ContentItem is one content block returned by an MCP tool.

type HTTPClient struct {
	// Has unexported fields.
}
    HTTPClient is a Streamable HTTP MCP client using JSON-RPC 2.0 over POST with
    application/json or text/event-stream responses.

func StartHTTP(server Server) (*HTTPClient, error)
    StartHTTP creates an HTTP MCP client for server.

func (c *HTTPClient) CallTool(ctx context.Context, name string, args map[string]any) (CallResult, error)
    CallTool calls tools/call with arguments.

func (c *HTTPClient) Close() error
    Close marks the client closed. Streamable HTTP servers keep no local
    process.

func (c *HTTPClient) Initialize(ctx context.Context) (ServerInfo, error)
    Initialize performs the MCP initialize handshake and returns server info.

func (c *HTTPClient) ListTools(ctx context.Context) ([]Tool, error)
    ListTools calls tools/list.

type OAuthConfig struct {
	ClientID              string `yaml:"client-id,omitempty" json:"client-id,omitempty"`
	ClientSecret          string `yaml:"client-secret,omitempty" json:"client-secret,omitempty"`
	CallbackPort          int    `yaml:"callback-port,omitempty" json:"callback-port,omitempty"`
	AuthServerMetadataURL string `yaml:"auth-server-metadata-url,omitempty" json:"auth-server-metadata-url,omitempty"`
	Scope                 string `yaml:"scope,omitempty" json:"scope,omitempty"`
}
    OAuthConfig configures browser OAuth for an HTTP MCP server.

type OAuthLoginOptions struct {
	OpenURL func(string) error
	Timeout time.Duration
}
    OAuthLoginOptions controls the browser flow.

type OAuthToken struct {
	AccessToken string
	TokenType   string
	Scope       string
}
    OAuthToken is the result of a successful MCP OAuth login.

func LoginOAuth(ctx context.Context, server Server, opts OAuthLoginOptions) (OAuthToken, error)
    LoginOAuth runs an authorization-code + PKCE browser flow with a local
    callback server and returns the issued access token (D-35).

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

	// OAuth configures browser OAuth for an HTTP server.
	OAuth *OAuthConfig `yaml:"oauth,omitempty" json:"oauth,omitempty"`

	// AccessToken is a runtime-only bearer token resolved from auth storage.
	AccessToken string `yaml:"-" json:"-"`
}
    Server describes one MCP server configuration entry.

func (s Server) IsEnabled() bool
    IsEnabled reports whether the server is enabled (default true).

type ServerInfo struct {
	ProtocolVersion string `json:"protocolVersion"`
	ServerName      string `json:"serverName,omitempty"`
	ServerVersion   string `json:"serverVersion,omitempty"`
}
    ServerInfo is the initialization result reported by an MCP server.

type StdioClient struct {
	// Has unexported fields.
}
    StdioClient is a minimal MCP client over line-delimited JSON-RPC 2.0 stdio.

func StartStdio(server Server) (*StdioClient, error)
    StartStdio launches a configured stdio MCP server.

func (c *StdioClient) CallTool(ctx context.Context, name string, args map[string]any) (CallResult, error)
    CallTool calls tools/call with arguments.

func (c *StdioClient) Close() error
    Close shuts down the server process and closes pipes.

func (c *StdioClient) Initialize(ctx context.Context) (ServerInfo, error)
    Initialize performs the MCP initialize handshake and returns server info.

func (c *StdioClient) ListTools(ctx context.Context) ([]Tool, error)
    ListTools calls tools/list.

type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"inputSchema,omitempty"`
}
    Tool is one tool advertised by an MCP server.

