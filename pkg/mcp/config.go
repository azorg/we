// File: "config.go"

package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	yaml "github.com/goccy/go-yaml"
)

// GlobalPath returns the user MCP config path in dir (YAML default, JSON
// second/legacy).
func GlobalPath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = defaultAgentDir()
	}
	for _, name := range []string{DefaultConfigFileName, configAltYAMLFile, configJSONFile} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return filepath.Join(dir, DefaultConfigFileName)
}

// ProjectPath returns the project MCP config path for workspace.
func ProjectPath(workspace string) string {
	if strings.TrimSpace(workspace) == "" {
		workspace = "."
	}
	dir := filepath.Join(workspace, projectDirName)
	for _, name := range []string{DefaultConfigFileName, configAltYAMLFile, configJSONFile} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return filepath.Join(dir, DefaultConfigFileName)
}

func defaultAgentDir() string {
	if dir := strings.TrimSpace(os.Getenv("WE_AGENT_DIR")); dir != "" {
		return dir
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, DefaultAgentDirName)
	}
	return DefaultAgentDirName
}

// Load reads a config file (missing file => empty config).
func Load(path string) (Config, error) {
	cfg := Config{Servers: map[string]Server{}}
	// #nosec G304 -- MCP config path under the fixed agent/project config
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return cfg, nil
	}
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("mcp: decode %s: %w", path, err)
		}
	} else {
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("mcp: decode %s: %w", path, err)
		}
	}
	if cfg.Servers == nil {
		cfg.Servers = map[string]Server{}
	}
	return cfg, nil
}

// Save writes cfg to path atomically (YAML default; JSON if path ends .json).
func Save(path string, cfg Config) error {
	if cfg.Servers == nil {
		cfg.Servers = map[string]Server{}
	}
	if err := os.MkdirAll(filepath.Dir(path), configDirPerm); err != nil {
		return err
	}
	var data []byte
	var err error
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		data, err = json.MarshalIndent(cfg, "", "  ")
		if err == nil {
			data = append(data, '\n')
		}
	} else {
		data, err = yaml.Marshal(cfg)
		if err == nil {
			data = append([]byte("# we MCP servers configuration\n"), data...)
		}
	}
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, configFilePerm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Merge combines user and project configs (project overrides same names).
func Merge(user, project Config) Config {
	out := Config{Servers: map[string]Server{}}
	for k, v := range user.Servers {
		out.Servers[k] = v
	}
	for k, v := range project.Servers {
		out.Servers[k] = v
	}
	return out
}

// Effective loads user config and optional project config for workspace.
func Effective(dir, workspace string) (Config, error) {
	user, err := Load(GlobalPath(dir))
	if err != nil {
		return Config{}, err
	}
	proj, err := Load(ProjectPath(workspace))
	if err != nil {
		return Config{}, err
	}
	return Merge(user, proj), nil
}

// Validate checks a server entry.
func Validate(name string, s Server) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("server name is required")
	}
	if strings.TrimSpace(s.Command) == "" && strings.TrimSpace(s.URL) == "" {
		return fmt.Errorf("server %q: command (stdio) or url (http) is required", name)
	}
	if strings.TrimSpace(s.Command) != "" && strings.TrimSpace(s.URL) != "" {
		return fmt.Errorf("server %q: specify either command or url, not both", name)
	}
	switch strings.ToLower(strings.TrimSpace(s.Exposure)) {
	case "", "direct", "codemode", "deferred":
	default:
		return fmt.Errorf("server %q: invalid exposure %q (direct|codemode|deferred)", name, s.Exposure)
	}
	if s.OAuth != nil && strings.TrimSpace(s.URL) == "" {
		return fmt.Errorf("server %q: oauth requires url (HTTP transport)", name)
	}
	if s.OAuth != nil && s.OAuth.CallbackPort != 0 && (s.OAuth.CallbackPort < callbackPortMin || s.OAuth.CallbackPort > callbackPortMax) {
		return fmt.Errorf("server %q: invalid oauth callback-port %d", name, s.OAuth.CallbackPort)
	}
	return nil
}

// Names returns sorted server names.
func (c Config) Names() []string {
	out := make([]string, 0, len(c.Servers))
	for k := range c.Servers {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// EOF: "config.go"
