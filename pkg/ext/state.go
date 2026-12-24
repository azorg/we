// File: "state.go"

package ext

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	yaml "github.com/goccy/go-yaml"
)

// StatePath returns the extension state store path in dir (extensions.yaml
// default; extensions.json is the second/legacy format when present).
func StatePath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = defaultAgentDir()
	}
	for _, name := range []string{DefaultStateFileName, stateAltYAMLFile, stateJSONFile} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return filepath.Join(dir, DefaultStateFileName)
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

// ExtensionState stores per-extension enabled flags by name (default true).
type ExtensionState struct {
	// Extensions maps extension name to enabled state.
	Extensions map[string]bool `yaml:"extensions,omitempty" json:"extensions,omitempty"`
}

// LoadState reads extension state (missing file => empty/default states).
func LoadState(dir string) (ExtensionState, error) {
	st := ExtensionState{Extensions: map[string]bool{}}
	path := StatePath(dir)
	// #nosec G304 -- extension state path under the fixed agent state directory
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return st, nil
		}
		return st, fmt.Errorf("ext: read state: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return st, nil
	}
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		if err := json.Unmarshal(data, &st); err != nil {
			return st, fmt.Errorf("ext: decode state: %w", err)
		}
	} else {
		if err := yaml.Unmarshal(data, &st); err != nil {
			return st, fmt.Errorf("ext: decode state: %w", err)
		}
	}
	if st.Extensions == nil {
		st.Extensions = map[string]bool{}
	}
	return st, nil
}

// SaveState writes extension state atomically with 0600 permissions.
func SaveState(dir string, st ExtensionState) error {
	if st.Extensions == nil {
		st.Extensions = map[string]bool{}
	}
	path := StatePath(dir)
	if err := os.MkdirAll(filepath.Dir(path), stateDirPerm); err != nil {
		return err
	}
	var data []byte
	var err error
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		data, err = json.MarshalIndent(st, "", "  ")
		if err == nil {
			data = append(data, '\n')
		}
	} else {
		data, err = yaml.Marshal(st)
	}
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, stateFilePerm); err != nil {
		return err
	}
	if err := os.Chmod(tmp, stateFilePerm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ValidateName checks an extension identifier against the manifest rules.
func ValidateName(name string) error {
	if !nameRe.MatchString(strings.TrimSpace(name)) {
		return fmt.Errorf("ext: invalid extension name %q (lowercase letters, digits, . _ -)", name)
	}
	return nil
}

// SetEnabled persists the enabled flag for name.
func SetEnabled(dir, name string, enabled bool) error {
	name = strings.TrimSpace(name)
	if err := ValidateName(name); err != nil {
		return err
	}
	st, err := LoadState(dir)
	if err != nil {
		return err
	}
	st.Extensions[name] = enabled
	return SaveState(dir, st)
}

// IsEnabled reports whether name is enabled (unset defaults to true).
func IsEnabled(dir, name string) bool {
	st, err := LoadState(dir)
	if err != nil {
		return false
	}
	v, ok := st.Extensions[strings.TrimSpace(name)]
	if !ok {
		return true
	}
	return v
}

// ExtensionEnabled reports the effective enabled state for name with
// config-level enabled/disabled lists merged over persisted state: an entry
// in disabled wins, a non-empty enabled list enables only listed extensions,
// and otherwise the persisted state applies (default true).
func ExtensionEnabled(dir, name string, enabled, disabled []string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, raw := range disabled {
		if strings.TrimSpace(raw) == name {
			return false
		}
	}
	if len(enabled) > 0 {
		for _, raw := range enabled {
			if strings.TrimSpace(raw) == name {
				return true
			}
		}
		return false
	}
	return IsEnabled(dir, name)
}

// Uninstall removes an installed extension directory under root after
// validating its name and manifest. It refuses symlinks and paths outside root.
func Uninstall(root, name string) error {
	name = strings.TrimSpace(name)
	if err := ValidateName(name); err != nil {
		return err
	}
	if strings.TrimSpace(root) == "" {
		root = filepath.Join(defaultAgentDir(), "ext")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	dir := filepath.Join(absRoot, name)
	if filepath.Dir(filepath.Clean(dir)) != filepath.Clean(absRoot) {
		return fmt.Errorf("ext: invalid uninstall path for %q", name)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("ext: extension %q is not installed in %s", name, absRoot)
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("ext: refusal to uninstall non-directory/symlink: %s", dir)
	}
	if _, err := os.Stat(ManifestPath(dir)); err != nil {
		return fmt.Errorf("ext: refusal to uninstall without manifest: %s", dir)
	}
	m, err := LoadManifest(ManifestPath(dir))
	if err != nil {
		return err
	}
	if m.Name != "" && m.Name != name {
		return fmt.Errorf("ext: manifest name %q does not match directory %q", m.Name, name)
	}
	return os.RemoveAll(dir)
}

// EOF: "state.go"
