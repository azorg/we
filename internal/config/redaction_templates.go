// File: "redaction_templates.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
)

// RedactionTemplatesFileName is the user-editable redaction template library
// in the effective agent directory. When it exists, it replaces the embedded
// library as the base library (editing/deleting templates works directly);
// when absent, the embedded library is used.
const RedactionTemplatesFileName = "redaction-templates.yaml"

// RedactionTemplatesPath returns the settings-directory path of the editable
// redaction template library.
func RedactionTemplatesPath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return filepath.Join(dir, RedactionTemplatesFileName)
}

// EffectiveRedactionLibraries resolves the base redaction library: when the
// settings-directory templates file exists it becomes the base instead of the
// embedded library (useEmbedded=false) and configured extra libraries are
// merged over it; otherwise the embedded library is the base and configured
// extra libraries are merged over the embedded library.
func EffectiveRedactionLibraries(c Config, dir string) (useEmbedded bool, libraries []string) {
	if strings.TrimSpace(dir) == "" {
		dir = c.EffectiveAgentDir()
	}
	libraries = append([]string(nil), c.Redaction.Libraries...)
	path := RedactionTemplatesPath(dir)
	if _, err := os.Lstat(path); err == nil {
		return false, append([]string{path}, libraries...)
	}
	return true, libraries
}

// EOF: "redaction_templates.go"
