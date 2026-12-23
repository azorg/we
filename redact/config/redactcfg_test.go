// File: "redactcfg_test.go"

package redactcfg

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestOptionsMapping(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfg := config.Default()
	cfg.Redaction.Entities = []string{"EMAIL"}
	cfg.Redaction.Allowlist = []string{"keep@example.com"}
	cfg.Redaction.Tags = map[string]string{"tagme": "CUSTOM"}
	cfg.Redaction.Style = "placeholder"
	cfg.Redaction.SurrogateGuard = "reject"
	cfg.Redaction.Libraries = []string{filepath.Join(dir, "lib.yaml")}
	cfg.Redaction.Dictionaries = map[string][]string{"names": {"Ivan"}}
	opts := Options(cfg)
	if !opts.Enabled || opts.Style != "placeholder" || len(opts.Entities) != 1 ||
		len(opts.Allowlist) != 1 || opts.Tags["tagme"] != "CUSTOM" ||
		len(opts.Libraries) != 1 || opts.SurrogateGuard != "reject" ||
		opts.DisableEmbedded {
		t.Fatalf("Options mapping mismatch: %+v", opts)
	}
	ws := t.TempDir()
	opts = OptionsForWorkspace(cfg, ws)
	if opts.Workspace != ws || opts.Policy == "" {
		t.Fatalf("OptionsForWorkspace mismatch: %+v", opts)
	}
	// A settings template file replaces the embedded library as the base.
	tpl := filepath.Join(dir, "redaction-templates.yaml")
	if err := os.WriteFile(tpl, []byte("version: 1\nname: x\ntemplates: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts = Options(cfg)
	if !opts.DisableEmbedded || len(opts.Libraries) != 2 || opts.Libraries[0] != tpl {
		t.Fatalf("template override mapping mismatch: %+v", opts)
	}
}

// EOF: "redactcfg_test.go"
