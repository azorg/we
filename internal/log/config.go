// File: "config.go"

package log

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/xlog"
	yaml "github.com/goccy/go-yaml"
)

// Config holds the extension logging policy and legacy combined settings.
// Legacy configuration was stored in the optional ~/.we/logger.yaml|json configuration.
type Config struct {
	Core       CoreConfig       `yaml:"core" json:"core"`
	Rotation   *RotationConfig  `yaml:"rotation" json:"rotation"`
	Extensions ExtensionsConfig `yaml:"extensions" json:"extensions"`
}

// CoreConfig configures application diagnostics.
type CoreConfig struct {
	Stderr string     `yaml:"stderr" json:"stderr"`
	File   FileConfig `yaml:"file" json:"file"`
}

// FileConfig configures the core log file.
type FileConfig struct {
	Enabled *bool  `yaml:"enabled" json:"enabled"`
	Level   string `yaml:"level" json:"level"`
	Format  string `yaml:"format" json:"format"`
}

// RotationConfig configures size/age/count based file rotation.
type RotationConfig struct {
	MaxSizeMB  int `yaml:"max-size-mb" json:"max-size-mb"`
	MaxAgeDays int `yaml:"max-age-days" json:"max-age-days"`
	MaxBackups int `yaml:"max-backups" json:"max-backups"`
	MaxTotalMB int `yaml:"max-total-mb" json:"max-total-mb"`
}

// ExtensionsConfig configures extension log files.
type ExtensionsConfig struct {
	Defaults  ExtensionConfig            `yaml:"defaults" json:"defaults"`
	Overrides map[string]ExtensionConfig `yaml:"overrides" json:"overrides"`
}

// ExtensionConfig configures one extension logger (or defaults).
type ExtensionConfig struct {
	Enabled  *bool           `yaml:"enabled" json:"enabled"`
	Level    string          `yaml:"level" json:"level"`
	Format   string          `yaml:"format" json:"format"`
	Rotation *RotationConfig `yaml:"rotation" json:"rotation"`
}

// CoreSettings is the resolved core logging configuration.
type CoreSettings struct {
	StderrLevel string
	FileEnabled bool
	FileLevel   string
	FileFormat  string
	Rotation    RotationConfig
}

// ExtensionSettings is the resolved logger configuration of one extension.
type ExtensionSettings struct {
	Enabled  bool
	Level    string
	Format   string
	Rotation RotationConfig
}

var (
	userLevels     = map[string]bool{"flood": true, "trace": true, "debug": true, "info": true, "warn": true, "error": true}
	manifestLevels = map[string]bool{"info": true, "warn": true, "error": true}
	logFormats     = map[string]bool{"logfmt": true, "json": true}
)

// LoadConfig reads the logging policy, with the old combined file as fallback.
func LoadConfig(dir string) (Config, bool, error) {
	if cfg, found, err := loadPolicy(dir); found || err != nil {
		return cfg, found, err
	}
	_, _, legacy, err := LoadCoreConfig(dir, xlog.Config{})
	if legacy != nil {
		return *legacy, true, err
	}
	return Config{}, false, err
}

func loadPolicy(dir string) (Config, bool, error) {
	var cfg Config
	data, isJSON, err := readLoggerConfig(dir, "logger-policy")
	if err != nil || data == nil {
		return cfg, false, err
	}
	fields, err := loggerFields(data, isJSON)
	if err != nil {
		return cfg, false, err
	}
	if _, ok := fields["core"]; ok {
		return cfg, false, errors.New("core settings belong in logger.yaml or logger.json")
	}
	if err := decodeLogger(data, isJSON, &cfg); err != nil {
		return Config{}, false, err
	}
	if err := cfg.validate(); err != nil {
		return Config{}, false, err
	}
	return cfg, true, nil
}

// DiskBudget reads the separate policy's disk limit, falling back to the legacy policy.
func DiskBudget(dir string, legacy *Config) (int, error) {
	cfg, found, err := loadPolicy(dir)
	if err != nil {
		return 0, err
	}
	if !found && legacy != nil {
		cfg = *legacy
	}
	return applyRotation(defaultRotation(), cfg.Rotation).MaxTotalMB, nil
}

// LoadCoreConfig overlays a native xlog config or returns the old combined settings.
// Explicit color-off is reported independently of its value.
func LoadCoreConfig(dir string, base xlog.Config) (cfg xlog.Config, colorSet bool, legacy *Config, err error) {
	data, isJSON, err := readLoggerConfig(dir, "logger")
	if err != nil || data == nil {
		return base, false, nil, err
	}
	fields, err := loggerFields(data, isJSON)
	if err != nil {
		return base, false, nil, err
	}
	for _, key := range []string{"core", "rotation", "extensions"} {
		if _, ok := fields[key]; ok {
			var old Config
			if err := decodeLogger(data, isJSON, &old); err != nil {
				return base, false, nil, err
			}
			if err := old.validate(); err != nil {
				return base, false, nil, err
			}
			return base, false, &old, nil
		}
	}
	cfg = base
	if err := decodeLogger(data, isJSON, &cfg); err != nil {
		return base, false, nil, err
	}
	for name, v := range fields {
		if v != nil && (name == "color-off" || (isJSON && strings.EqualFold(name, "color-off"))) {
			colorSet = true
		}
	}
	return cfg, colorSet, nil, nil
}

func loggerFields(data []byte, isJSON bool) (map[string]any, error) {
	if isJSON {
		if err := checkJSONKeys(data); err != nil {
			return nil, fmt.Errorf("logger config: %w", err)
		}
	}
	var fields map[string]any
	if err := decodeLogger(data, isJSON, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("logger config: expected a mapping")
	}
	return fields, nil
}

func decodeLogger(data []byte, isJSON bool, target any) error {
	if isJSON {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(target); err != nil {
			return fmt.Errorf("logger config: %w", err)
		}
		if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
			return errors.New("logger config: trailing JSON data")
		}
		return nil
	}
	if err := yaml.UnmarshalWithOptions(data, target, yaml.DisallowUnknownField()); err != nil {
		return fmt.Errorf("logger config: %w", err)
	}
	return nil
}

func readLoggerConfig(dir, stem string) ([]byte, bool, error) {
	var path string
	for _, name := range []string{stem + ".yaml", stem + ".json"} {
		candidate := filepath.Join(dir, name)
		fi, err := os.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		if !fi.Mode().IsRegular() {
			return nil, false, fmt.Errorf("%s: expected a regular file", name)
		}
		if path != "" {
			return nil, false, fmt.Errorf("ambiguous %s.yaml and %s.json", stem, stem)
		}
		path = candidate
	}
	if path == "" {
		return nil, false, nil
	}
	// #nosec G304 -- log config path under the fixed agent log directory
	f, err := os.OpenFile(path, os.O_RDONLY|O_NOFOLLOW, 0)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, false, errors.New("logger config: expected a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	if err != nil || len(data) > maxConfigBytes {
		return nil, false, errors.New("logger config: unreadable or oversized")
	}
	return data, strings.HasSuffix(path, ".json"), nil
}

func checkJSONKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	var walk func() error
	walk = func() error {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		if tok != json.Delim('{') && tok != json.Delim('[') {
			return nil
		}
		seen := map[string]bool{}
		for dec.More() {
			if tok == json.Delim('{') {
				k, err := dec.Token()
				if err != nil {
					return err
				}
				name, ok := k.(string)
				if !ok || seen[name] {
					return errors.New("duplicate or invalid JSON key")
				}
				seen[name] = true
			}
			if err := walk(); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	}
	return walk()
}

func normalizeLevel(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func normalizeFormat(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func validRotation(r *RotationConfig) error {
	if r == nil {
		return nil
	}
	if r.MaxSizeMB < 0 || r.MaxAgeDays < 0 || r.MaxBackups < 0 || r.MaxTotalMB < 0 {
		return errors.New("rotation values must not be negative")
	}
	return nil
}

func (c *Config) validate() error {
	c.Core.Stderr = normalizeLevel(c.Core.Stderr)
	if c.Core.Stderr != "" && c.Core.Stderr != "off" && !userLevels[c.Core.Stderr] {
		return fmt.Errorf("core.stderr: unknown level %q", c.Core.Stderr)
	}
	c.Core.File.Level = normalizeLevel(c.Core.File.Level)
	if c.Core.File.Level != "" && !userLevels[c.Core.File.Level] {
		return fmt.Errorf("core.file.level: unknown level %q", c.Core.File.Level)
	}
	c.Core.File.Format = normalizeFormat(c.Core.File.Format)
	if c.Core.File.Format != "" && !logFormats[c.Core.File.Format] {
		return fmt.Errorf("core.file.format: unsupported format %q", c.Core.File.Format)
	}
	if err := validRotation(c.Rotation); err != nil {
		return fmt.Errorf("rotation: %w", err)
	}
	if err := validateExtensionConfig("extensions.defaults", &c.Extensions.Defaults); err != nil {
		return err
	}
	for name := range c.Extensions.Overrides {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" || trimmed != name || !validExtensionName(trimmed) {
			return fmt.Errorf("extensions.overrides: invalid extension name %q", name)
		}
		item := c.Extensions.Overrides[name]
		if err := validateExtensionConfig("extensions.overrides."+name, &item); err != nil {
			return err
		}
		c.Extensions.Overrides[name] = item
	}
	return nil
}

func validExtensionName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
			if i == 0 && ((r < 'a' || r > 'z') && (r < '0' || r > '9')) {
				return false
			}
			continue
		}
		return false
	}
	return true
}

func validateExtensionConfig(field string, e *ExtensionConfig) error {
	e.Level = normalizeLevel(e.Level)
	if e.Level != "" && !userLevels[e.Level] {
		return fmt.Errorf("%s.level: unknown level %q", field, e.Level)
	}
	e.Format = normalizeFormat(e.Format)
	if e.Format != "" && !logFormats[e.Format] {
		return fmt.Errorf("%s.format: unsupported format %q", field, e.Format)
	}
	if err := validRotation(e.Rotation); err != nil {
		return fmt.Errorf("%s.rotation: %w", field, err)
	}
	return nil
}

func defaultRotation() RotationConfig {
	return RotationConfig{MaxSizeMB: DefaultRotateMaxSize, MaxAgeDays: DefaultRotateMaxAge, MaxBackups: DefaultRotateMaxBackups, MaxTotalMB: DefaultRotateMaxTotalMB}
}

func applyRotation(base RotationConfig, r *RotationConfig) RotationConfig {
	if r == nil {
		return base
	}
	if r.MaxSizeMB > 0 {
		base.MaxSizeMB = r.MaxSizeMB
	}
	if r.MaxAgeDays > 0 {
		base.MaxAgeDays = r.MaxAgeDays
	}
	if r.MaxBackups > 0 {
		base.MaxBackups = r.MaxBackups
	}
	if r.MaxTotalMB > 0 {
		base.MaxTotalMB = r.MaxTotalMB
	}
	return base
}

// ResolveCore resolves the core logger settings.
func (c Config) ResolveCore() CoreSettings {
	rot := applyRotation(defaultRotation(), c.Rotation)
	level := c.Core.File.Level
	if level == "" {
		level = DefaultLevel
	}
	format := c.Core.File.Format
	if format == "" {
		format = "logfmt"
	}
	return CoreSettings{
		StderrLevel: c.Core.Stderr,
		FileEnabled: c.Core.File.Enabled != nil && *c.Core.File.Enabled,
		FileLevel:   level,
		FileFormat:  format,
		Rotation:    rot,
	}
}

// ResolveExtension applies built-in defaults, manifest hints, user defaults and overrides.
func (c Config) ResolveExtension(name, hintLevel, hintFormat string) ExtensionSettings {
	settings := ExtensionSettings{Enabled: true, Level: DefaultLevel, Format: "logfmt", Rotation: defaultRotation()}
	settings.Rotation = applyRotation(settings.Rotation, c.Rotation)
	hintLevel = normalizeLevel(hintLevel)
	if manifestLevels[hintLevel] {
		settings.Level = hintLevel
	}
	hintFormat = normalizeFormat(hintFormat)
	if logFormats[hintFormat] {
		settings.Format = hintFormat
	}
	apply := func(e ExtensionConfig) {
		if e.Enabled != nil {
			settings.Enabled = *e.Enabled
		}
		if e.Level != "" {
			settings.Level = e.Level
		}
		if e.Format != "" {
			settings.Format = e.Format
		}
		settings.Rotation = applyRotation(settings.Rotation, e.Rotation)
	}
	apply(c.Extensions.Defaults)
	if override, ok := c.Extensions.Overrides[name]; ok {
		apply(override)
	}
	// The total disk budget is global and cannot be raised by an extension.
	settings.Rotation.MaxTotalMB = applyRotation(defaultRotation(), c.Rotation).MaxTotalMB
	return settings
}

// EOF: "config.go"
