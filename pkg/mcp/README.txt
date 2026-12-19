package mcp // import "github.com/azorg/we/pkg/mcp"


FUNCTIONS

func GlobalPath(dir string) string
    GlobalPath returns the user MCP config path in dir (YAML default, JSON
    second/legacy).

func ProjectPath(workspace string) string
    ProjectPath returns the project MCP config path for workspace.

func Save(path string, cfg Config) error
    Save writes cfg to path atomically (YAML default; JSON if path ends .json).

func Validate(name string, s Server) error
    Validate checks a server entry.


TYPES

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
    Server describes one MCP server configuration entry.

func (s Server) IsEnabled() bool
    IsEnabled reports whether the server is enabled (default true).

