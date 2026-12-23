// File: "redaction_options_shared_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/redact"
)

func TestRedactionOptionsSharedMapping(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfg := config.Default()
	cfg.Redaction.Entities = []string{"EMAIL", "PHONE"}
	cfg.Redaction.Allowlist = []string{"keep@example.com"}
	cfg.Redaction.Tags = map[string]string{"secret-word": "CUSTOM"}
	cfg.Redaction.Style = "placeholder"
	cfg.Redaction.Libraries = []string{filepath.Join(dir, "extra.yaml")}
	cfg.Redaction.Dictionaries = map[string][]string{"names": {"Ivan"}}
	cfg.Redaction.SurrogateGuard = "reject"
	opts := redactionOptions(cfg)
	if !opts.Enabled || opts.Style != "placeholder" || len(opts.Entities) != 2 ||
		len(opts.Allowlist) != 1 || opts.Tags["secret-word"] != "CUSTOM" ||
		len(opts.Libraries) != 1 || opts.SurrogateGuard != "reject" {
		t.Fatalf("redactionOptions mapping mismatch: %+v", opts)
	}
	ws := t.TempDir()
	opts = redactionOptionsForWorkspace(cfg, ws)
	if opts.Workspace != ws || opts.Policy != redact.PolicyAsk {
		t.Fatalf("workspace options mismatch: workspace=%q policy=%q", opts.Workspace, opts.Policy)
	}
}

func TestConfigPathHelpersCoverage(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !fileExists(file) || fileExists(filepath.Join(dir, "missing.yaml")) {
		t.Error("fileExists mismatch")
	}
	if !hasConfigFileExt("A.YAML") || !hasConfigFileExt("x.yml") || !hasConfigFileExt("x.json") || hasConfigFileExt("x.txt") {
		t.Error("hasConfigFileExt mismatch")
	}
	if !isConfigBranchName("redaction") || isConfigBranchName("unknown") {
		t.Error("isConfigBranchName mismatch")
	}
	if trimLastRune("abc") != "ab" || trimLastRune("") != "" {
		t.Error("trimLastRune mismatch")
	}
}

// EOF: "redaction_options_shared_test.go"
