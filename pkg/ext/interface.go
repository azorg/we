// File: "interface.go"

package ext

import "strings"

// Manifest is the extension manifest (manifest.yaml|json).
type Manifest struct {
	// Name is the extension identifier.
	Name string `yaml:"name" json:"name"`

	// Version is the SemVer version.
	Version string `yaml:"version" json:"version"`

	// APIVersion must be "1".
	APIVersion string `yaml:"api_version" json:"api_version"`

	// Runtime is prompt, lua, go, python, mcp, or skill.
	Runtime string `yaml:"runtime" json:"runtime"`

	// Description is a string or {ru,en} mapping.
	Description any `yaml:"description,omitempty" json:"description,omitempty"`

	// Entry is the entry file relative to the extension directory.
	Entry string `yaml:"entry,omitempty" json:"entry,omitempty"`

	// Config defines typed extension settings, not host configuration.
	Config SettingSchema `yaml:"config,omitempty" json:"config,omitempty"`

	// Logger holds optional manifest logger hints (level, format); user settings win.
	Logger map[string]any `yaml:"logger,omitempty" json:"logger,omitempty"`

	// Permissions lists explicit capabilities (default deny).
	Permissions map[string]any `yaml:"permissions,omitempty" json:"permissions,omitempty"`

	// Provides lists tools/commands/hooks/providers/renderers.
	Provides map[string]any `yaml:"provides,omitempty" json:"provides,omitempty"`

	// Flags lists registered long flags.
	Flags []string `yaml:"flags,omitempty" json:"flags,omitempty"`
}

// Diagnostic is one lint/validation message.
type Diagnostic struct {
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// Info describes a discovered extension.
type Info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Runtime   string `json:"runtime"`
	Path      string `json:"path"`
	Valid     bool   `json:"valid"`
	Entry     string `json:"entry,omitempty"`
	ErrorText string `json:"error,omitempty"`
}

// LoggerHint returns validated manifest logger hints (level, format).
func LoggerHint(m Manifest) (level, format string) {
	if m.Logger == nil {
		return "", ""
	}
	lv, _ := m.Logger["level"].(string)
	fm, _ := m.Logger["format"].(string)
	return strings.ToLower(strings.TrimSpace(lv)), strings.ToLower(strings.TrimSpace(fm))
}

// EOF: "interface.go"
