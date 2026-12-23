// File: "settings_store.go"

package ext

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/azorg/cterm/pkg/yconf"
	yaml "github.com/goccy/go-yaml"
)

// Settings owns a validated schema and its overrides, never the host configuration.
type Settings struct {
	mu        sync.Mutex
	dir, name string
	schema    SettingSchema
	memory    map[string]any
}

// NewSettings uses in-memory overrides when agentDir is empty.
func NewSettings(agentDir string, m Manifest) (*Settings, error) {
	if !nameRe.MatchString(m.Name) || !filepath.IsLocal(m.Name+".yaml") {
		return nil, errors.New("invalid extension name")
	}
	if err := m.Config.validate(); err != nil {
		return nil, err
	}
	return &Settings{dir: agentDir, name: m.Name, schema: m.Config, memory: map[string]any{}}, nil
}

func settingsDir(path string, create bool) (*os.Root, error) {
	if create {
		if err := os.MkdirAll(path, stateDirPerm); err != nil {
			return nil, err
		}
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, errors.New("settings: expected a real directory")
	}
	return os.OpenRoot(path)
}

func readSettings(root *os.Root, name string) (map[string]any, error) {
	fi, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, errors.New("settings: expected regular file")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	if opened, err := f.Stat(); err != nil || !os.SameFile(fi, opened) {
		return nil, errors.New("settings: file changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(f, DefaultMaxResultBytes+1))
	if err != nil || len(data) > DefaultMaxResultBytes {
		return nil, errors.New("settings: unreadable or oversized file")
	}
	var values map[string]any
	if strings.HasSuffix(name, ".json") {
		if err = checkJSONKeys(data); err == nil {
			err = json.Unmarshal(data, &values)
		}
	} else {
		err = yaml.Unmarshal(data, &values)
	}
	if err != nil || values == nil {
		return nil, errors.New("settings: invalid file")
	}
	return values, nil
}

func (s *Settings) load(root *os.Root) (map[string]any, string, error) {
	values := map[string]any{}
	path := ""
	for _, suffix := range []string{".yaml", ".json"} {
		candidate := s.name + suffix
		data, err := readSettings(root, candidate)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		if path != "" {
			return nil, "", errors.New("settings: ambiguous YAML and JSON files")
		}
		path = candidate
		values = data
	}
	if path == "" {
		path = s.name + ".yaml"
	}
	for key, v := range values {
		if key == volumeMigrated && s.name == "beep" && v == true {
			continue
		}
		normalized, err := s.schema.value(key, v)
		if err != nil {
			return nil, "", err
		}
		values[key] = normalized
	}
	return values, path, nil
}

// Get returns a scalar and its source: user, temporary, legacy or default.
func (s *Settings) Get(key string) (any, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rule, ok := s.schema[key]
	if !ok {
		return nil, "", fmt.Errorf("unknown setting %q", key)
	}
	values := s.memory
	source := "temporary"
	if s.dir != "" {
		source = "user"
		root, err := settingsDir(filepath.Join(s.dir, "ext-config"), false)
		if err == nil {
			defer func() { _ = root.Close() }()
			values, _, err = s.load(root)
			if err != nil {
				return nil, "", err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, "", err
		}
	}
	if v, ok := values[key]; ok {
		return v, source, nil
	}
	if s.dir != "" && s.name == "beep" && key == "volume" && values[volumeMigrated] != true {
		root, err := settingsDir(filepath.Join(s.dir, "ext-state"), false)
		if err == nil {
			defer func() { _ = root.Close() }()
			legacy, err := readSettings(root, "beep.json")
			if err == nil {
				if v, err := s.schema.value(key, legacy[key]); err == nil {
					return v, "legacy", nil
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				return nil, "", err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, "", err
		}
	}
	if s.dir == "" {
		source = "temporary"
	} else {
		source = "default"
	}
	v, err := s.schema.value(key, rule["default"])
	return v, source, err
}

// Set validates the value before writing. A nil value resets the override.
func (s *Settings) Set(key string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.schema[key]; !ok {
		return fmt.Errorf("unknown setting %q", key)
	}
	if value != nil {
		v, err := s.schema.value(key, value)
		if err != nil {
			return err
		}
		value = v
	}
	apply := func(values map[string]any) {
		if value == nil {
			delete(values, key)
		} else {
			values[key] = value
		}
		if s.name == "beep" && key == "volume" {
			values[volumeMigrated] = true
		}
	}
	if s.dir == "" {
		apply(s.memory)
		return nil
	}
	dir := filepath.Join(s.dir, "ext-config")
	root, err := settingsDir(dir, true)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	lock := s.name + ".lock"
	if fi, err := root.Lstat(lock); err == nil && !fi.Mode().IsRegular() {
		return errors.New("settings: unsafe lock file")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return yconf.WithLock(filepath.Join(dir, s.name), func() error {
		values, path, err := s.load(root)
		if err != nil {
			return err
		}
		apply(values)
		var data []byte
		if strings.HasSuffix(path, ".json") {
			data, err = json.MarshalIndent(values, "", "  ")
		} else {
			data, err = yaml.Marshal(values)
		}
		if err != nil {
			return err
		}
		if len(data) > DefaultMaxResultBytes {
			return errors.New("settings: file too large")
		}
		tmp := "." + rand.Text() + ".tmp"
		f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, stateFilePerm)
		if err != nil {
			return err
		}
		defer func() { _ = root.Remove(tmp) }()
		if _, err = f.Write(data); err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		return root.Rename(tmp, path)
	})
}

// EOF: "settings_store.go"
