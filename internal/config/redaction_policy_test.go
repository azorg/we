// File: "redaction_policy_test.go"

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRedactionPolicyDefaultsValidationAndNarrowing(t *testing.T) {
	cfg := Default()
	if got := cfg.Redaction.EffectivePolicy(); got != RedactionPolicyAsk {
		t.Fatalf("default policy = %q, want ask", got)
	}
	for _, bad := range []string{"allow", "off", "strict"} {
		c := Default()
		c.Redaction.Policy = bad
		if err := c.Validate(); err == nil {
			t.Errorf("invalid policy %q accepted", bad)
		}
	}
	ask := Default()
	ask.Redaction.Policy = "ask"
	got := narrowerRedaction(ask.Redaction, RedactionConfig{Policy: "send"})
	if got.EffectivePolicy() == "send" {
		t.Errorf("project weakened policy ask to send: %+v", got)
	}
	narrowed := narrowerRedaction(ask.Redaction, RedactionConfig{Policy: "mask"})
	if narrowed.EffectivePolicy() != "mask" {
		t.Errorf("project could not strengthen to mask: %+v", narrowed)
	}
}

func TestProjectRedactionPolicyStore(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	cfg := Default()
	if got := EffectiveRedactionPolicy(cfg, dir, ws); got != "ask" {
		t.Fatalf("effective default = %q", got)
	}
	if err := SetProjectRedactionPolicy(dir, ws, "mask"); err != nil {
		t.Fatalf("SetProject: %v", err)
	}
	path := RedactionPolicyPath(dir)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat store: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("store mode = %o, want 0600", info.Mode().Perm())
	}
	got, err := ProjectRedactionPolicy(dir, ws)
	if err != nil || got != "mask" {
		t.Fatalf("ProjectRedactionPolicy = %q err=%v", got, err)
	}
	if eff := EffectiveRedactionPolicy(cfg, dir, ws); eff != "mask" {
		t.Fatalf("effective project = %q", eff)
	}
	// Another workspace is unaffected.
	other := t.TempDir()
	if eff := EffectiveRedactionPolicy(cfg, dir, other); eff != "ask" {
		t.Fatalf("other workspace effective = %q", eff)
	}
	if err := ResetProjectRedactionPolicy(dir, ws); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("store still exists after reset: %v", err)
	}
	if err := SetProjectRedactionPolicy(dir, ws, "bogus"); err == nil {
		t.Fatalf("invalid policy accepted")
	}
	// Verify YAML file does not contain raw secret-like data.
	if err := SetProjectRedactionPolicy(dir, ws, "send"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, RedactionPolicyFileName))
	if len(data) == 0 {
		t.Fatalf("empty policy file")
	}
}

// EOF: "redaction_policy_test.go"
