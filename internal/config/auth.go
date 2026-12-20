// File: "auth.go"

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	yaml "github.com/goccy/go-yaml"
)

type authEntry struct {
	Type string `json:"type" yaml:"type"`
	Key  string `json:"key" yaml:"key"`
}

func authCandidateNames() []string {
	return []string{"auth.yaml", "auth.yml", "auth.json"}
}

// AuthPath returns the existing auth file path in dir (YAML preferred, JSON
// accepted as the second format), or the default auth.yaml path.
func AuthPath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	for _, name := range authCandidateNames() {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return filepath.Join(dir, "auth.yaml")
}

func findAuthPath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	for _, name := range authCandidateNames() {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

func isJSONFile(path string) bool {
	return strings.HasSuffix(strings.ToLower(path), ".json")
}

func readAuth(dir string) (map[string]authEntry, error) {
	path := findAuthPath(dir)
	if path == "" {
		return map[string]authEntry{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]authEntry{}, nil
		}
		return nil, err
	}
	entries := map[string]authEntry{}
	if isJSONFile(path) {
		if err := json.Unmarshal(data, &entries); err != nil {
			return nil, fmt.Errorf("auth: decode %s: %w", path, err)
		}
	} else {
		if err := yaml.Unmarshal(data, &entries); err != nil {
			return nil, fmt.Errorf("auth: decode %s: %w", path, err)
		}
	}
	if entries == nil {
		entries = map[string]authEntry{}
	}
	return entries, nil
}

func writeAuth(dir string, entries map[string]authEntry) error {
	if err := os.MkdirAll(dir, AgentDirPerm); err != nil {
		return err
	}
	path := AuthPath(dir)
	var data []byte
	var err error
	if isJSONFile(path) {
		data, err = json.MarshalIndent(entries, "", "  ")
		if err != nil {
			return err
		}
		data = append(data, '\n')
	} else {
		data, err = yaml.Marshal(entries)
		if err != nil {
			return err
		}
		if len(data) == 0 || data[len(data)-1] != '\n' {
			data = append(data, '\n')
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, SecretFilePerm); err != nil {
		return err
	}
	if err := os.Chmod(tmp, SecretFilePerm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// LoadAPIKey returns the stored API key for provider from auth.yaml/auth.json.
func LoadAPIKey(dir, provider string) (string, error) {
	entries, err := readAuth(dir)
	if err != nil {
		return "", err
	}
	return entries[provider].Key, nil
}

// SaveAPIKey stores a provider API key in the auth file (0600). New stores
// default to YAML; an existing JSON file keeps its format.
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

// SaveOAuthToken stores an MCP/provider OAuth access token (type oauth) in
// the auth store with 0600 permissions, preserving the file format.
func SaveOAuthToken(dir, name, accessToken string) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(accessToken) == "" {
		return errors.New("auth: token name and value are required")
	}
	entries, err := readAuth(dir)
	if err != nil {
		return err
	}
	entries[name] = authEntry{Type: "oauth", Key: strings.TrimSpace(accessToken)}
	return writeAuth(dir, entries)
}

// LoadOAuthToken returns a stored OAuth access token for name.
func LoadOAuthToken(dir, name string) (string, bool, error) {
	entries, err := readAuth(dir)
	if err != nil {
		return "", false, err
	}
	e, ok := entries[name]
	if !ok || e.Type != "oauth" || strings.TrimSpace(e.Key) == "" {
		return "", false, nil
	}
	return e.Key, true, nil
}

// EOF: "auth.go"
