// File: "provider_resume.go"

package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/azorg/cterm/pkg/duration"
	yamlv3 "go.yaml.in/yaml/v3"
)

const providerResumeKey = "provider-auto-resume"

// ProviderAutoResumeConfig controls long retries of the current model request.
type ProviderAutoResumeConfig struct {

	// Disable turns off the long retry phase only.
	Disable bool `yaml:"disable" json:"disable"`

	// Delay is the first long retry delay (default 1m).
	Delay duration.Duration `yaml:"delay" json:"delay"`

	// MaxDelay caps local backoff (default 5m), not a provider's retry hint.
	MaxDelay duration.Duration `yaml:"max-delay" json:"max-delay"`
}

// Delays returns the local backoff intervals after applying defaults.
func (c ProviderAutoResumeConfig) Delays() (delay, limit time.Duration) {
	delay, limit = c.Delay.TD(), c.MaxDelay.TD()
	if delay == 0 {
		delay = time.Minute
	}
	if limit == 0 {
		limit = 5 * time.Minute
	}
	return delay, limit
}

func (c ProviderAutoResumeConfig) withDefaults() ProviderAutoResumeConfig {
	delay, limit := c.Delays()
	c.Delay, c.MaxDelay = duration.TD(delay), duration.TD(limit)
	return c
}

func (c ProviderAutoResumeConfig) validate() error {
	delay, limit := c.Delays()
	if delay < time.Second || limit > 24*time.Hour || delay > limit {
		return fmt.Errorf("config: %s: require 1s <= delay <= max-delay <= 24h", providerResumeKey)
	}
	return nil
}

func parseResumeDuration(key, value string) (duration.Duration, error) {
	if value == "0" || value == "0s" {
		return 0, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d < time.Second || d > 24*time.Hour {
		return 0, fmt.Errorf("config: %s: expected a duration with units in 1s..24h or 0", key)
	}
	return duration.TD(d), nil
}

func decodeResumeJSON(data []byte) (ProviderAutoResumeConfig, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var policy ProviderAutoResumeConfig
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return policy, fmt.Errorf("config: expected an object")
	}
	seen := false
	for dec.More() {
		field, err := dec.Token()
		if err != nil {
			return policy, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return policy, err
		}
		if field != providerResumeKey {
			continue
		}
		if seen {
			return policy, fmt.Errorf("config: duplicate %s section", providerResumeKey)
		}
		seen = true
		if err := json.Unmarshal(raw, &policy); err != nil {
			return policy, err
		}
	}
	return policy, nil
}

// UnmarshalJSON checks the original scalar type and lexeme before conversion.
func (c *ProviderAutoResumeConfig) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return fmt.Errorf("config: %s: expected an object", providerResumeKey)
	}
	var next ProviderAutoResumeConfig
	seen := map[string]bool{}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || seen[key] {
			return fmt.Errorf("config: %s: invalid or duplicate field", providerResumeKey)
		}
		seen[key] = true
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return err
		}
		switch key {
		case "disable":
			if string(v) != "true" && string(v) != "false" {
				return fmt.Errorf("config: %s.disable: expected a boolean", providerResumeKey)
			}
			next.Disable = string(v) == "true"
		case "delay", "max-delay":
			raw := string(v)
			if raw != "0" && (len(v) == 0 || v[0] != '"' || json.Unmarshal(v, &raw) != nil) {
				return fmt.Errorf("config: %s.%s: expected a duration string or 0", providerResumeKey, key)
			}
			if err := next.setDuration(key, raw); err != nil {
				return err
			}
		default:
			return fmt.Errorf("config: %s: unknown field", providerResumeKey)
		}
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	if err := next.validate(); err != nil {
		return err
	}
	*c = next.withDefaults()
	return nil
}

func (c *ProviderAutoResumeConfig) setDuration(key, raw string) error {
	d, err := parseResumeDuration(providerResumeKey+"."+key, raw)
	if err != nil {
		return err
	}
	if key == "delay" {
		c.Delay = d
	} else {
		c.MaxDelay = d
	}
	return nil
}

func resumeYAMLNode(node yamlv3.Node) yamlv3.Node {
	// Aliases point at syntax nodes, retaining tags and numeric spellings.
	if node.Kind == yamlv3.AliasNode && node.Alias != nil {
		return *node.Alias
	}
	return node
}

func decodeResumeYAML(data []byte) (ProviderAutoResumeConfig, error) {
	var root map[string]yamlv3.Node
	if err := yamlv3.Unmarshal(data, &root); err != nil {
		return ProviderAutoResumeConfig{}, err
	}
	section := resumeYAMLNode(root[providerResumeKey])
	if section.Kind != yamlv3.MappingNode || section.ShortTag() != "!!map" {
		return ProviderAutoResumeConfig{}, fmt.Errorf("config: %s: expected a mapping", providerResumeKey)
	}
	var fields map[string]yamlv3.Node
	if err := section.Decode(&fields); err != nil {
		return ProviderAutoResumeConfig{}, err
	}
	var next ProviderAutoResumeConfig
	for key, field := range fields {
		v := resumeYAMLNode(field)
		if v.Kind != yamlv3.ScalarNode {
			return next, fmt.Errorf("config: %s: expected scalar fields", providerResumeKey)
		}
		switch key {
		case "disable":
			if v.ShortTag() != "!!bool" || v.Decode(&next.Disable) != nil {
				return next, fmt.Errorf("config: %s.disable: expected a boolean", providerResumeKey)
			}
		case "delay", "max-delay":
			if tag := v.ShortTag(); tag != "!!str" && (tag != "!!int" || v.Value != "0") {
				return next, fmt.Errorf("config: %s.%s: expected a duration string or 0", providerResumeKey, key)
			}
			if err := next.setDuration(key, v.Value); err != nil {
				return next, err
			}
		default:
			return next, fmt.Errorf("config: %s: unknown field", providerResumeKey)
		}
	}
	return next.withDefaults(), next.validate()
}

// isProjectConfigEdit compares the explicit editor target with the file the
// workspace loader selects, not with a suffix shared by unrelated files.
func isProjectConfigEdit(workspace, path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	if workspace == "" {
		var err error
		workspace, err = os.Getwd()
		if err != nil {
			return false
		}
	}
	project := projectConfigFind(workspace)
	if project == "" {
		// Any supported name would become the overlay if created now.
		switch filepath.Base(path) {
		case ConfigFileName, ConfigAltYAMLName, ConfigJSONName:
			project = filepath.Join(workspace, ".we", filepath.Base(path))
		default:
			return false
		}
	}
	return configEditPath(path) == configEditPath(project)
}

// Resolve aliases, including aliases of a parent directory when the file does
// not exist yet. Compare paths, not inodes: writes replace directory entries.
func configEditPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	for p := abs; ; p = filepath.Dir(p) {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			rest, err := filepath.Rel(p, abs)
			if err == nil {
				return filepath.Join(resolved, rest)
			}
		}
		if filepath.Dir(p) == p {
			return abs
		}
	}
}

func applyResumeOption(c *Config, key, raw string) error {
	p := c.ProviderAutoResume
	if key == "disable" {
		switch raw {
		case "true":
			p.Disable = true
		case "false":
			p.Disable = false
		default:
			return fmt.Errorf("config: %s.disable: expected true or false", providerResumeKey)
		}
	} else if err := p.setDuration(key, raw); err != nil {
		return err
	}
	if err := p.validate(); err != nil {
		return err
	}
	c.ProviderAutoResume = p.withDefaults()
	return nil
}

// EOF: "provider_resume.go"
