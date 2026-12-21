// File: "redaction_policy.go"

package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/perm"
	yaml "github.com/goccy/go-yaml"
)

// RedactionPolicyFileName stores user-owned project-scope redaction policies.
const RedactionPolicyFileName = "redaction.yaml"

// redactionPolicyFile is the persisted project-scope policy store.
type redactionPolicyFile struct {
	Projects map[string]redactionProjectPolicy `yaml:"projects,omitempty" json:"projects,omitempty"`
}

type redactionProjectPolicy struct {
	Policy string `yaml:"policy,omitempty" json:"policy,omitempty"`
}

// RedactionPolicyPath returns the user-owned project policy store path.
func RedactionPolicyPath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return filepath.Join(dir, RedactionPolicyFileName)
}

func canonicalRedactionWorkspace(workspace string) string {
	if strings.TrimSpace(workspace) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return ""
		}
		workspace = wd
	}
	if ws, err := perm.CanonicalWorkspace(workspace); err == nil && ws != "" {
		return ws
	}
	if abs, err := filepath.Abs(workspace); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(workspace)
}

func loadRedactionPolicyFile(dir string) (redactionPolicyFile, error) {
	path := RedactionPolicyPath(dir)
	var out redactionPolicyFile
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return out, nil
		}
		return out, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return out, nil
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("config: decode %s: %w", path, err)
	}
	if out.Projects == nil {
		out.Projects = map[string]redactionProjectPolicy{}
	}
	return out, nil
}

func saveRedactionPolicyFile(dir string, store redactionPolicyFile) error {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := RedactionPolicyPath(dir)
	if len(store.Projects) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := yaml.Marshal(store)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func normalizeRedactionPolicyValue(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case string(RedactionPolicyAsk), "":
		return string(RedactionPolicyAsk), nil
	case string(RedactionPolicyMask):
		return string(RedactionPolicyMask), nil
	case string(RedactionPolicySend):
		return string(RedactionPolicySend), nil
	default:
		return "", fmt.Errorf("invalid redaction policy %q (ask|mask|send)", value)
	}
}

// EffectiveRedactionPolicy resolves the effective policy for workspace: the
// user configuration is narrowed by the project config (already loaded) and
// then overridden by the user-owned project-scope decision, if present.
func EffectiveRedactionPolicy(cfg Config, dir, workspace string) string {
	base := cfg.Redaction.EffectivePolicy()
	ws := canonicalRedactionWorkspace(workspace)
	if ws == "" {
		return base
	}
	store, err := loadRedactionPolicyFile(dir)
	if err != nil {
		return base
	}
	if entry, ok := store.Projects[ws]; ok && strings.TrimSpace(entry.Policy) != "" {
		return string(RedactionPolicy(strings.ToLower(strings.TrimSpace(entry.Policy))))
	}
	return base
}

// EffectiveRedactionPolicySource resolves the effective policy for workspace
// and reports the layer it came from: "project" when the user-owned project
// store overrides the base policy, otherwise "user".
func EffectiveRedactionPolicySource(cfg Config, dir, workspace string) (string, string) {
	policy := EffectiveRedactionPolicy(cfg, dir, workspace)
	ws := canonicalRedactionWorkspace(workspace)
	if ws == "" {
		return policy, "user"
	}
	store, err := loadRedactionPolicyFile(dir)
	if err != nil {
		return policy, "user"
	}
	if entry, ok := store.Projects[ws]; ok && strings.TrimSpace(entry.Policy) != "" {
		return policy, "project"
	}
	return policy, "user"
}

// ProjectRedactionPolicy returns the user-owned project policy for workspace or "".
func ProjectRedactionPolicy(dir, workspace string) (string, error) {
	ws := canonicalRedactionWorkspace(workspace)
	if ws == "" {
		return "", nil
	}
	store, err := loadRedactionPolicyFile(dir)
	if err != nil {
		return "", err
	}
	if entry, ok := store.Projects[ws]; ok {
		return string(RedactionPolicy(strings.ToLower(strings.TrimSpace(entry.Policy)))), nil
	}
	return "", nil
}

// SetProjectRedactionPolicy stores a project-scope decision for workspace.
func SetProjectRedactionPolicy(dir, workspace, policy string) error {
	ws := canonicalRedactionWorkspace(workspace)
	if ws == "" {
		return errors.New("config: cannot resolve workspace")
	}
	p, err := normalizeRedactionPolicyValue(policy)
	if err != nil {
		return err
	}
	store, err := loadRedactionPolicyFile(dir)
	if err != nil {
		return err
	}
	if store.Projects == nil {
		store.Projects = map[string]redactionProjectPolicy{}
	}
	store.Projects[ws] = redactionProjectPolicy{Policy: p}
	return saveRedactionPolicyFile(dir, store)
}

// ResetProjectRedactionPolicy removes the project-scope decision for workspace.
func ResetProjectRedactionPolicy(dir, workspace string) error {
	ws := canonicalRedactionWorkspace(workspace)
	if ws == "" {
		return nil
	}
	store, err := loadRedactionPolicyFile(dir)
	if err != nil {
		return err
	}
	if _, ok := store.Projects[ws]; !ok {
		return nil
	}
	delete(store.Projects, ws)
	return saveRedactionPolicyFile(dir, store)
}

// RedactionPolicy is a local alias to keep policy values typed in this file.
type RedactionPolicy = string

// EOF: "redaction_policy.go"
