// File: "keymigrate_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMigrateLegacyKeysPreservesCommentsAndValues verifies the one-shot YAML
// key migration rewrites legacy camelCase keys to canonical kebab-case while
// preserving comments, order and values.
func TestMigrateLegacyKeysPreservesCommentsAndValues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	body := `# user comment
theme: dracula
defaultProvider: local
# keep this comment
branchSummary:
  reserveTokens: 8000
  skipPrompt: true
paths:
  extensionDir: /e
  agentDir: /a
  sessionDir: /s
retry:
  maxRetries: 4
  provider:
    timeoutMs: 5000
tools:
  defaultTools: [read]
  expandHome: false
sessions:
  compaction:
    reserveTokens: 2048
  branchSummary:
    skipPrompt: false
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyKeys(path); err != nil {
		t.Fatalf("MigrateLegacyKeys: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, unwanted := range []string{"defaultProvider", "reserveTokens", "skipPrompt", "extensionDir", "maxRetries", "timeoutMs", "defaultTools", "expandHome", "branchSummary"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("migrated config still contains legacy key %q:\n%s", unwanted, text)
		}
	}
	for _, want := range []string{
		"# user comment", "# keep this comment", "default-provider: local",
		"branch-summary:", "reserve-tokens: 8000", "skip-prompt: true",
		"extension-dir: /e", "agent-dir: /a", "session-dir: /s",
		"max-retries: 4", "timeout-ms: 5000", "default-tools: [read]", "expand-home: false",
		"compaction:", "reserve-tokens: 2048",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("migrated config missing %q:\n%s", want, text)
		}
	}
	// Migrated file loads with canonical values.
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile after migration: %v", err)
	}
	if cfg.DefaultProvider != "local" || cfg.BranchSummary.ReserveTokens != 8000 || !cfg.BranchSummary.SkipPrompt ||
		cfg.Paths.ExtensionDir != "/e" || cfg.Paths.AgentDir != "/a" || cfg.SessionDir != "/s" ||
		cfg.Retry.MaxRetries != 4 || cfg.Retry.Provider == nil || cfg.Retry.Provider.TimeoutMs != 5000 ||
		len(cfg.Tools.DefaultTools) != 1 || cfg.Tools.ExpandHome || cfg.Compaction.ReserveTokens != 2048 {
		t.Errorf("migrated values = %+v", cfg)
	}
}

// TestLegacyAliasesLoadAndSaveCanonical verifies legacy JSON camelCase keys
// load and writing the config produces only kebab-case keys.
func TestLegacyAliasesLoadAndSaveCanonical(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	legacy := `theme: dark
defaultProvider: local
defaultThinkingLevel: high
enabledModels: [local/*]
tools:
  defaultTools: [read]
  expandHome: false
retry:
  maxRetries: 3
timeout:
  requestMs: 1500
fullscreenExitOutput: resume-hint
`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile legacy: %v", err)
	}
	if cfg.DefaultProvider != "local" || cfg.DefaultThinkingLevel != "high" || len(cfg.EnabledModels) != 1 ||
		len(cfg.Tools.DefaultTools) != 1 || cfg.Retry.MaxRetries != 3 || cfg.Timeout.RequestMs != 1500 ||
		cfg.FullscreenExitOutput != "resume-hint" {
		t.Fatalf("legacy aliases loaded = %+v", cfg)
	}
	svg := &Service{Dir: dir, Path: path}
	if _, err := svg.Update(func(c *Config) error { c.Theme = "gost"; return nil }); err != nil {
		t.Fatalf("Update: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, legacyKey := range []string{"defaultProvider", "enabledModels", "defaultTools", "maxRetries", "requestMs", "fullscreenExitOutput"} {
		if strings.Contains(text, legacyKey) {
			t.Errorf("saved config still contains legacy key %q:\n%s", legacyKey, text)
		}
	}
	for _, canonical := range []string{"default-provider: local", "enabled-models:", "default-tools:", "max-retries: 3", "request-ms: 1500", "fullscreen-exit-output: resume-hint"} {
		if !strings.Contains(text, canonical) {
			t.Errorf("saved config missing canonical key %q:\n%s", canonical, text)
		}
	}
}

// TestMigrateLegacyKeysJSON verifies JSON migration rewrites nested legacy
// keys and section moves.
func TestMigrateLegacyKeysJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body := `{"theme":"dark","defaultProvider":"local","branchSummary":{"reserveTokens":8000,"skipPrompt":true},"tools":{"defaultTools":["read"],"expandHome":false},"sessions":{"compaction":{"reserveTokens":2048},"branchSummary":{"skipPrompt":false}},"retry":{"maxRetries":3}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyKeys(path); err != nil {
		t.Fatalf("MigrateLegacyKeys: %v", err)
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	for _, unwanted := range []string{"defaultProvider", "reserveTokens", "skipPrompt", "defaultTools", "expandHome", "maxRetries", "branchSummary"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("migrated JSON still contains %q: %s", unwanted, text)
		}
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile after JSON migration: %v", err)
	}
	if cfg.DefaultProvider != "local" || cfg.BranchSummary.ReserveTokens != 8000 || !cfg.BranchSummary.SkipPrompt ||
		len(cfg.Tools.DefaultTools) != 1 || cfg.Tools.ExpandHome || cfg.Compaction.ReserveTokens != 2048 || cfg.Retry.MaxRetries != 3 {
		t.Errorf("migrated JSON values = %+v", cfg)
	}
}

// TestMigrateLegacyKeysPreservesDottedMapKeys verifies key migration does not
// treat dots inside user map keys (for example provider/model ids) as path
// separators and corrupt the config into nested mappings.
func TestMigrateLegacyKeysPreservesDottedMapKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	body := `theme: dark
model-thinking-levels:
  opencode-go/deepseek-v4.1-flash: high
thinking-budgets:
  medium: 12000
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyKeys(path); err != nil {
		t.Fatalf("MigrateLegacyKeys: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "opencode-go/deepseek-v4.1-flash: high") {
		t.Fatalf("dotted map key was rewritten:\n%s", data)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile after migration: %v", err)
	}
	if got := cfg.ModelThinkingLevels["opencode-go/deepseek-v4.1-flash"]; got != "high" {
		t.Fatalf("model-thinking-levels = %v, want dotted key preserved", cfg.ModelThinkingLevels)
	}
}

// TestMigrateLegacyKeysJSONPreservesDottedMapKeys verifies the JSON migration
// keeps dotted user map keys as single keys instead of nested objects.
func TestMigrateLegacyKeysJSONPreservesDottedMapKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body := `{"theme":"dark","model-thinking-levels":{"opencode-go/deepseek-v4.1-flash":"high"}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyKeys(path); err != nil {
		t.Fatalf("MigrateLegacyKeys: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"opencode-go/deepseek-v4.1-flash"`) {
		t.Fatalf("dotted JSON map key was rewritten: %s", data)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile after JSON migration: %v", err)
	}
	if got := cfg.ModelThinkingLevels["opencode-go/deepseek-v4.1-flash"]; got != "high" {
		t.Fatalf("model-thinking-levels = %v, want dotted key preserved", cfg.ModelThinkingLevels)
	}
}

// EOF: "keymigrate_test.go"
