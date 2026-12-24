// File: "trust.go"

package trust

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	yaml "github.com/goccy/go-yaml"
)

type file struct {
	Version   int              `json:"version" yaml:"version"`
	Decisions map[string]Entry `json:"decisions" yaml:"decisions"`
}

// DefaultDir returns the agent directory.
func DefaultDir() string {
	if dir := strings.TrimSpace(os.Getenv("WE_AGENT_DIR")); dir != "" {
		return dir
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, DefaultAgentDirName)
	}
	return DefaultAgentDirName
}

// Path returns the trust store path in dir (trust.yaml default, trust.json
// second/legacy).
func Path(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	for _, name := range []string{DefaultTrustFile, trustAltYAMLFile, trustJSONFile} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return filepath.Join(dir, DefaultTrustFile)
}

// Canonical resolves a workspace path to a canonical absolute path.
func Canonical(workspace string) (string, error) {
	if strings.TrimSpace(workspace) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		workspace = wd
	}
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	} else if parent, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		abs = filepath.Join(parent, filepath.Base(abs))
	}
	return filepath.Clean(abs), nil
}

func load(dir string) (file, error) {
	path := Path(dir)
	// #nosec G304 -- trust store path under the fixed user config directory
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return file{Version: trustVersion, Decisions: map[string]Entry{}}, nil
		}
		return file{}, err
	}
	var f file
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		if err := json.Unmarshal(data, &f); err != nil {
			return file{}, fmt.Errorf("trust: decode %s: %w", path, err)
		}
	} else {
		if err := yaml.Unmarshal(data, &f); err != nil {
			return file{}, fmt.Errorf("trust: decode %s: %w", path, err)
		}
	}
	if f.Decisions == nil {
		f.Decisions = map[string]Entry{}
	}
	if f.Version == 0 {
		f.Version = trustVersion
	}
	return f, nil
}

func save(dir string, f file) error {
	path := Path(dir)
	if err := os.MkdirAll(filepath.Dir(path), trustDirPerm); err != nil {
		return err
	}
	var data []byte
	var err error
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		data, err = json.MarshalIndent(f, "", "  ")
		if err == nil {
			data = append(data, '\n')
		}
	} else {
		data, err = yaml.Marshal(f)
		if err == nil {
			data = append([]byte("# we project trust decisions\n"), data...)
		}
	}
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, trustFilePerm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Get returns the decision for workspace (Ask when none saved).
func Get(dir, workspace string) (Decision, error) {
	ws, err := Canonical(workspace)
	if err != nil {
		return Ask, err
	}
	f, err := load(dir)
	if err != nil {
		return Ask, err
	}
	if e, ok := f.Decisions[ws]; ok && (e.Decision == Trusted || e.Decision == Denied) {
		return e.Decision, nil
	}
	return Ask, nil
}

// Set saves a trusted/denied decision for workspace.
func Set(dir, workspace string, d Decision) error {
	if d != Trusted && d != Denied {
		return fmt.Errorf("trust: invalid decision %q (trusted|denied)", d)
	}
	ws, err := Canonical(workspace)
	if err != nil {
		return err
	}
	f, err := load(dir)
	if err != nil {
		return err
	}
	f.Decisions[ws] = Entry{Path: ws, Decision: d, Updated: time.Now().UTC().Format(time.RFC3339)}
	return save(dir, f)
}

// Reset removes a saved decision for workspace.
func Reset(dir, workspace string) error {
	ws, err := Canonical(workspace)
	if err != nil {
		return err
	}
	f, err := load(dir)
	if err != nil {
		return err
	}
	delete(f.Decisions, ws)
	return save(dir, f)
}

// List returns all decisions sorted by path.
func List(dir string) ([]Entry, error) {
	f, err := load(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(f.Decisions))
	for _, e := range f.Decisions {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// EOF: "trust.go"
