// File: "auth.go"

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type authEntry struct {
	Type string `json:"type"`
	Key  string `json:"key"`
}

// AuthPath returns the auth file path in dir.
func AuthPath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return filepath.Join(dir, "auth.json")
}

func readAuth(dir string) (map[string]authEntry, error) {
	path := AuthPath(dir)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]authEntry{}, nil
		}
		return nil, err
	}
	var entries map[string]authEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("auth: decode %s: %w", path, err)
	}
	if entries == nil {
		entries = map[string]authEntry{}
	}
	return entries, nil
}

func writeAuth(dir string, entries map[string]authEntry) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path := AuthPath(dir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// LoadAPIKey returns the stored API key for provider from auth.json.
func LoadAPIKey(dir, provider string) (string, error) {
	entries, err := readAuth(dir)
	if err != nil {
		return "", err
	}
	return entries[provider].Key, nil
}

// SaveAPIKey stores a provider API key in auth.json (0600).
func SaveAPIKey(dir, provider, key string) error {
	if strings.TrimSpace(provider) == "" {
		return errors.New("auth: provider is required")
	}
	if strings.TrimSpace(key) == "" {
		return errors.New("auth: API key is empty")
	}
	entries, err := readAuth(dir)
	if err != nil {
		return err
	}
	entries[provider] = authEntry{Type: "api_key", Key: key}
	return writeAuth(dir, entries)
}

// DeleteAPIKey removes stored credentials for provider.
func DeleteAPIKey(dir, provider string) error {
	entries, err := readAuth(dir)
	if err != nil {
		return err
	}
	if _, ok := entries[provider]; !ok {
		return nil
	}
	delete(entries, provider)
	return writeAuth(dir, entries)
}

// HasAPIKey reports whether credentials are stored for provider.
func HasAPIKey(dir, provider string) (bool, error) {
	entries, err := readAuth(dir)
	if err != nil {
		return false, err
	}
	_, ok := entries[provider]
	return ok, nil
}

// EOF: "auth.go"
