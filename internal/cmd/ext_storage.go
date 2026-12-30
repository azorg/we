// File: "ext_storage.go"

package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/azorg/cterm/pkg/yconf"
	"github.com/azorg/we/pkg/ext"
)

// extensionStorage is the per-extension key/value file store. Every operation
// reads the current file instead of a process-local cache, so separate we
// processes (TUI and CLI) observe writes and deletes immediately. Mutations
// hold the inter-process lock in <agentDir>/lock.
type extensionStorage struct {
	path     string
	lockBase string
}

func newExtensionStorage(agentDir, extName string) (*extensionStorage, error) {
	if err := ext.ValidateName(extName); err != nil {
		return nil, err
	}
	if strings.TrimSpace(agentDir) == "" {
		return nil, errors.New("storage: agent directory unavailable")
	}
	return &extensionStorage{
		path:     filepath.Join(agentDir, "ext-state", extName+".json"),
		lockBase: filepath.Join(agentDir, "lock", "ext-state-"+extName),
	}, nil
}

func (s *extensionStorage) readValues() (map[string]any, error) {
	values := map[string]any{}
	// #nosec G304 -- extension storage path is derived from the validated agent directory and extension name
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return values, nil
		}
		return nil, fmt.Errorf("storage: read: %w", err)
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &values); err != nil {
			return nil, fmt.Errorf("storage: decode: %w", err)
		}
		if values == nil {
			values = map[string]any{}
		}
	}
	return values, nil
}

func (s *extensionStorage) writeValues(values map[string]any) error {
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return fmt.Errorf("storage: encode: %w", err)
	}
	data = append(data, '\n')
	if len(data) > DefaultExtensionMaxResponseBytes {
		return errors.New("storage: data too large")
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("storage: mkdir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(s.path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("storage: write: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("storage: chmod: %w", err)
	}
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("storage: write: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return fmt.Errorf("storage: save: %w", err)
	}
	return nil
}

func (s *extensionStorage) withLock(fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(s.lockBase), 0o700); err != nil {
		return fmt.Errorf("storage: lock: %w", err)
	}
	return yconf.WithLock(s.lockBase, fn)
}

func (s *extensionStorage) get(key string) (any, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, false, errors.New("storage.get: key is required")
	}
	values, err := s.readValues()
	if err != nil {
		return nil, false, err
	}
	v, ok := values[key]
	return v, ok, nil
}

func (s *extensionStorage) set(key string, value any) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("storage.set: key is required")
	}
	return s.withLock(func() error {
		values, err := s.readValues()
		if err != nil {
			return err
		}
		values[key] = value
		return s.writeValues(values)
	})
}

func (s *extensionStorage) delete(key string) (bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return false, errors.New("storage.delete: key is required")
	}
	var deleted bool
	err := s.withLock(func() error {
		values, err := s.readValues()
		if err != nil {
			return err
		}
		if _, ok := values[key]; !ok {
			return nil
		}
		delete(values, key)
		deleted = true
		if len(values) == 0 {
			if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("storage: save: %w", err)
			}
			return nil
		}
		return s.writeValues(values)
	})
	return deleted, err
}

func (s *extensionStorage) list(prefix string) ([]string, error) {
	values, err := s.readValues()
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		if prefix == "" || strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys, nil
}

// EOF: "ext_storage.go"
