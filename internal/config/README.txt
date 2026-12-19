package config // import "github.com/azorg/we/internal/config"

Package config implements We Extend zero-config configuration and auth.

Defaults work without any config file. YAML is the default format and JSON is
supported through yconf; the effective configuration follows the order flags >
env > config file > defaults. API keys are stored separately in ~/.we/auth.json
(0600), never in config files or logs.

FUNCTIONS

func AuthPath(dir string) string
    AuthPath returns the auth file path in dir.

func DefaultDir() string
    DefaultDir returns the agent directory (WE_AGENT_DIR or ~/.we).

func DefaultPath(dir string) string
    DefaultPath returns the default config file path in dir.

func DeleteAPIKey(dir, provider string) error
    DeleteAPIKey removes stored credentials for provider.

func Docs() yconf.DocComments
    Docs returns English YAML key comments for Config.

func Find(dir string) string
    Find returns the first existing config file in dir or "".

func HasAPIKey(dir, provider string) (bool, error)
    HasAPIKey reports whether credentials are stored for provider.

func LoadAPIKey(dir, provider string) (string, error)
    LoadAPIKey returns the stored API key for provider from auth.json.

func Migrate(path string, backup, noComments bool) error
    Migrate adds new keys to an existing config file while preserving values and
    YAML comments; a missing file is created.

func Render(cfg Config, format string, noComments bool) ([]byte, error)
    Render returns cfg as YAML (commented) or JSON bytes.

func Reset(dir string) ([]string, error)
    Reset removes config files from dir and returns removed paths.

func Save(path string, cfg Config, noComments bool) error
    Save writes cfg atomically to path (DefaultPath when empty).

func SaveAPIKey(dir, provider, key string) error
    SaveAPIKey stores a provider API key in auth.json (0600).


TYPES

type Config struct {
	// Provider is the LLM provider identifier.
	Provider string `yaml:"provider" json:"provider"`

	// Model is the default model identifier.
	Model string `yaml:"model" json:"model"`

	// BaseURL overrides the provider API base URL when non-empty.
	BaseURL string `yaml:"base-url" json:"base-url"`

	// PermissionMode is ask, accept-edits, or full-access.
	PermissionMode string `yaml:"permission-mode" json:"permission-mode"`

	// MaxTokens limits each model response.
	MaxTokens int `yaml:"max-tokens" json:"max-tokens"`

	// MaxSteps limits agent/tool iterations.
	MaxSteps int `yaml:"max-steps" json:"max-steps"`

	// SessionDir overrides the session storage directory when non-empty.
	SessionDir string `yaml:"session-dir" json:"session-dir"`

	// LogLevel is the logger level for CLI diagnostics.
	LogLevel string `yaml:"log-level" json:"log-level"`
}
    Config is the effective user configuration for we.

func Default() Config
    Default returns zero-config defaults.

func Load(path string) (Config, error)
    Load reads effective configuration: defaults + config file + env overrides.
    A missing file is not an error (zero-config).

func (c Config) Validate() error
    Validate checks configuration values.

type Loader interface {
	// Load reads and validates effective configuration.
	Load(path string) (Config, error)

	// Save writes configuration atomically, preserving YAML comments when
	// requested.
	Save(path string, noComments bool) error
}
    Loader is the configuration component contract implemented by this package.

type Store struct {
	// Dir is the agent directory (default ~/.we).
	Dir string
}
    Store is a file-backed configuration helper bound to an agent directory.

func NewStore(dir string) *Store
    NewStore returns a Store for dir (DefaultDir when empty).

func (s *Store) Load(path string) (Config, error)
    LoadStore loads configuration for the store's directory.

func (s *Store) Save(path string, noComments bool) error
    SaveStore saves cfg into the store directory.

