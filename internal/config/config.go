// File: "config.go"

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/azorg/cterm/pkg/yconf"
	"github.com/azorg/we/internal/llm"
)

// Config is the effective user configuration for we.
type Config struct {
	// Provider is the legacy single-provider identifier (compatibility).
	Provider string `yaml:"provider" json:"provider"`

	// Model is the legacy single-model identifier (compatibility).
	Model string `yaml:"model" json:"model"`

	// BaseURL overrides the legacy provider API base URL when non-empty.
	BaseURL string `yaml:"base-url" json:"base-url"`

	// DefaultModel selects the default model as provider/model[:thinking].
	DefaultModel string `yaml:"default-model,omitempty" json:"default-model,omitempty"`

	// Providers maps provider names to their API endpoints and models.
	Providers map[string]Provider `yaml:"providers,omitempty" json:"providers,omitempty"`

	// Theme selects the TUI color scheme (built-in or user YAML theme).
	Theme string `yaml:"theme" json:"theme"`

	// Redaction controls reversible masking of sensitive data at the LLM boundary.
	Redaction RedactionConfig `yaml:"redaction" json:"redaction"`

	// PermissionMode is chat (default), ask, accept-edits, or full-access.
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

// RedactionConfig controls sensitive-data masking sent to LLM providers.
type RedactionConfig struct {
	// Enabled enables reversible masking; default true.
	Enabled bool `yaml:"enabled" json:"enabled"`
	// Entities limits auto-detected entity types (empty means all defaults).
	Entities []string `yaml:"entities,omitempty" json:"entities,omitempty"`
	// Allowlist lists literal values that must never be masked.
	Allowlist []string `yaml:"allowlist,omitempty" json:"allowlist,omitempty"`
	// Tags maps literal values to custom entity tags.
	Tags map[string]string `yaml:"tags,omitempty" json:"tags,omitempty"`
}

// Store is a file-backed configuration helper bound to an agent directory.
type Store struct {
	// Dir is the agent directory (default ~/.we).
	Dir string
}

// NewStore returns a Store for dir (DefaultDir when empty).
func NewStore(dir string) *Store {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return &Store{Dir: dir}
}

// Default returns zero-config defaults.
func Default() Config {
	return Config{
		Provider:       llm.DefaultOpenCodeGoProvider,
		Model:          llm.DefaultOpenCodeGoModel,
		BaseURL:        llm.DefaultOpenCodeGoBaseURL,
		DefaultModel:   llm.DefaultOpenCodeGoProvider + "/" + llm.DefaultOpenCodeGoModel,
		PermissionMode: "chat",
		Theme:          "dark",
		Redaction:      RedactionConfig{Enabled: true},
		MaxTokens:      2048,
		MaxSteps:       20,
		LogLevel:       "info",
	}
}

// DefaultDir returns the agent directory (WE_AGENT_DIR or ~/.we).
func DefaultDir() string {
	if dir := strings.TrimSpace(os.Getenv("WE_AGENT_DIR")); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".we"
	}
	return filepath.Join(home, ".we")
}

// Find returns the first existing config file in dir or "".
func Find(dir string) string {
	for _, name := range []string{"config.yaml", "config.yml", "config.json"} {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// DefaultPath returns the default config file path in dir.
func DefaultPath(dir string) string {
	if existing := Find(dir); existing != "" {
		return existing
	}
	return filepath.Join(dir, "config.yaml")
}

// Load reads effective configuration: defaults + config file + env overrides.
// A missing file is not an error (zero-config).
func Load(path string) (Config, error) {
	return load(path, true)
}

// LoadFile reads configuration without applying environment overrides.
// It is used by the configuration service so env values are never persisted.
func LoadFile(path string) (Config, error) {
	return load(path, false)
}

func load(path string, useEnv bool) (Config, error) {
	cfg := Default()
	if path == "" {
		path = Find(DefaultDir())
	}
	if path != "" {
		if err := yconf.Read(&cfg, path); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return cfg, fmt.Errorf("config: read %s: %w", path, err)
			}
		}
	}
	if useEnv {
		applyEnv(&cfg)
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// LoadStore loads configuration for the store's directory.
func (s *Store) Load(path string) (Config, error) {
	if path == "" {
		path = Find(s.Dir)
	}
	if path == "" {
		cfg := Default()
		applyEnv(&cfg)
		cfg.Normalize()
		return cfg, cfg.Validate()
	}
	return Load(path)
}

// Validate checks configuration values.
func (c Config) Validate() error {
	if err := c.validateModels(); err != nil {
		return err
	}
	switch c.PermissionMode {
	case "chat", "ask", "accept-edits", "full-access":
	case "":
		return errors.New("config: permission-mode is required")
	default:
		return fmt.Errorf("config: invalid permission-mode %q (chat|ask|accept-edits|full-access)", c.PermissionMode)
	}
	if c.MaxTokens <= 0 {
		return fmt.Errorf("config: max-tokens must be positive, got %d", c.MaxTokens)
	}
	if c.MaxSteps <= 0 {
		return fmt.Errorf("config: max-steps must be positive, got %d", c.MaxSteps)
	}
	if strings.TrimSpace(c.Theme) == "" {
		return errors.New("config: theme is required")
	}
	return nil
}

// Docs returns English YAML key comments for Config.
func Docs() yconf.DocComments {
	return yconf.DocComments{
		"github.com/azorg/we/internal/config.RedactionConfig": {
			Doc: []string{"Sensitive-data masking before sending to LLM"},
			Fields: map[string][]string{
				"Enabled":   {"Enable reversible masking of sensitive data (default: true)."},
				"Entities":  {"Limit auto-detected entity types (empty: all defaults)."},
				"Allowlist": {"Literal values that must never be masked."},
				"Tags":      {"Map literal values to custom entity tags."},
			},
		},
		"github.com/azorg/we/internal/config.Config": {
			Doc: []string{"We Extend configuration"},
			Fields: map[string][]string{
				"Provider":       {"LLM provider identifier (default: opencode-go)."},
				"Model":          {"Default chat model identifier."},
				"BaseURL":        {"Provider API base URL (empty: provider default)."},
				"DefaultModel":   {"Default model reference: provider/model[:thinking]."},
				"Providers":      {"Configured providers keyed by name (api, base-url, auth-ref, highlighted models)."},
				"Theme":          {"TUI color scheme name: built-in (dark, light, gost, ...) or user YAML theme."},
				"Redaction":      {"Reversible masking of secrets, PII and absolute paths before sending to LLM."},
				"PermissionMode": {"Tool permissions: chat (default), ask, accept-edits, or full-access."},
				"MaxTokens":      {"Maximum tokens per model response."},
				"MaxSteps":       {"Maximum model/tool steps per run."},
				"SessionDir":     {"Session storage directory override."},
				"LogLevel":       {"Logger level: debug, info, warn, error."},
			},
		},
	}
}

// Save writes cfg atomically to path (DefaultPath when empty).
func Save(path string, cfg Config, noComments bool) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if path == "" {
		path = DefaultPath(DefaultDir())
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("config: mkdir: %w", err)
	}
	docs := Docs()
	if noComments {
		docs = yconf.NoComments()
	}
	if err := yconf.RewriteCommented(cfg, path, false, docs); err != nil {
		return fmt.Errorf("config: write %s: %w", path, err)
	}
	return nil
}

// SaveStore saves cfg into the store directory.
func (s *Store) Save(path string, noComments bool) error {
	cfg, err := s.Load("")
	if err != nil {
		cfg = Default()
	}
	return Save(path, cfg, noComments)
}

// Migrate adds new keys to an existing config file while preserving values
// and YAML comments; a missing file is created.
func Migrate(path string, backup, noComments bool) error {
	if path == "" {
		path = DefaultPath(DefaultDir())
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("config: mkdir: %w", err)
	}
	docs := Docs()
	if noComments {
		docs = yconf.NoComments()
	}
	if err := yconf.MigrateCommented(Default(), path, backup, docs); err != nil {
		return fmt.Errorf("config: migrate %s: %w", path, err)
	}
	return nil
}

// Reset removes config files from dir and returns removed paths.
func Reset(dir string) ([]string, error) {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	var removed []string
	for _, name := range []string{"config.yaml", "config.yml", "config.json"} {
		path := filepath.Join(dir, name)
		if err := os.Remove(path); err == nil {
			removed = append(removed, path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
	}
	return removed, nil
}

// Render returns cfg as YAML (commented) or JSON bytes.
func Render(cfg Config, format string, noComments bool) ([]byte, error) {
	switch strings.ToLower(format) {
	case "", "yaml", "yml":
		docs := Docs()
		if noComments {
			docs = yconf.NoComments()
		}
		return yconf.MarshalYAMLCommented(cfg, docs)
	case "json":
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return nil, err
		}
		return append(data, '\n'), nil
	default:
		return nil, fmt.Errorf("config: unsupported format %q", format)
	}
}

func applyEnv(cfg *Config) {
	providerChanged := false
	modelChanged := false
	if v := strings.TrimSpace(os.Getenv("WE_PROVIDER")); v != "" {
		cfg.Provider = v
		providerChanged = true
	}
	if v := strings.TrimSpace(os.Getenv("WE_MODEL")); v != "" {
		cfg.Model = v
		modelChanged = true
	}
	if providerChanged || modelChanged {
		cfg.DefaultModel = cfg.Provider + "/" + cfg.Model
	}
	if v := strings.TrimSpace(os.Getenv("WE_BASE_URL")); v != "" {
		cfg.BaseURL = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_PERMISSION_MODE")); v != "" {
		cfg.PermissionMode = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_MAX_TOKENS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxTokens = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_MAX_STEPS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxSteps = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WE_SESSION_DIR")); v != "" {
		cfg.SessionDir = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_LOG_LEVEL")); v != "" {
		cfg.LogLevel = v
	}
	if v := strings.TrimSpace(os.Getenv("WE_THEME")); v != "" {
		cfg.Theme = v
	}
}

// EOF: "config.go"
