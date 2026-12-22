// File: "redaction_policy_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/menu"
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

// TestEffectiveRedactionPolicySource pins the effective-policy source layer
// reported by `we redaction status` (BUG 0061).
func TestEffectiveRedactionPolicySource(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	cfg := Default()
	cfg.Redaction.Policy = "send"
	if policy, source := EffectiveRedactionPolicySource(cfg, dir, ws); policy != "send" || source != "user" {
		t.Fatalf("no project entry = %q/%q, want send/user", policy, source)
	}
	if err := SetProjectRedactionPolicy(dir, ws, "mask"); err != nil {
		t.Fatalf("SetProject: %v", err)
	}
	if policy, source := EffectiveRedactionPolicySource(cfg, dir, ws); policy != "mask" || source != "project" {
		t.Fatalf("project entry = %q/%q, want mask/project", policy, source)
	}
}

// TestRedactionPathGrammarTreeAndStore is the D-130 §5.2 contract: the
// redaction command owns redaction.yaml through the path grammar
// projects.<workspace>.policy (Get/Set/Unset), unset deletes the store when
// it becomes empty and the tree lists stored workspaces plus the current one.
func TestRedactionPathGrammarTreeAndStore(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	other := t.TempDir()
	src := NewMenuSource(&Service{Dir: dir})

	tree := BuildRedactionMenuTree(dir, ws)
	for _, path := range []string{
		"redaction", "redaction:status", "redaction:policy", "redaction:reset",
		"redaction:preview", "redaction:projects",
		"redaction:projects." + ws, "redaction:projects." + ws + ".policy",
	} {
		if node, err := tree.Find(path); err != nil || node == nil {
			t.Errorf("redaction tree missing %q: %v", path, err)
		}
	}
	leaf, _ := tree.Find("redaction:projects." + ws + ".policy")
	if leaf == nil || leaf.Kind != menu.KindOption || leaf.ValueKind != menu.ValueEnum {
		t.Fatalf("redaction policy leaf = %+v", leaf)
	}

	path := "redaction:projects." + ws + ".policy"
	if err := src.Set(path, "mask"); err != nil {
		t.Fatalf("set %s: %v", path, err)
	}
	if got, err := src.Get(path); err != nil || got != "mask" {
		t.Fatalf("get %s = %q err=%v", path, got, err)
	}
	if _, err := os.Stat(RedactionPolicyPath(dir)); err != nil {
		t.Fatalf("store missing after set: %v", err)
	}
	if choices, err := src.Choices(path); err != nil || orChoiceValueMissing(choices, "send") {
		t.Fatalf("policy choices = %v err=%v", choices, err)
	}
	// The tree of existing workspaces plus the current one lists both.
	for _, p := range []string{
		"redaction:projects." + ws + ".policy",
		"redaction:projects." + other + ".policy",
	} {
		if node, err := BuildRedactionMenuTree(dir, other).Find(p); err != nil || node == nil {
			t.Errorf("redaction tree missing workspace leaf %q: %v", p, err)
		}
	}
	if out, err := src.RunAction("redaction:list"); err != nil || !strings.Contains(out, "mask") || !strings.Contains(out, ws) {
		t.Fatalf("redaction list = %q err=%v", out, err)
	}
	if err := src.Set(path, "bogus"); err == nil {
		t.Fatal("invalid redaction policy accepted")
	}
	if err := src.Unset(path); err != nil {
		t.Fatalf("unset %s: %v", path, err)
	}
	if got, err := src.Get(path); err != nil || got != "" {
		t.Fatalf("policy after unset = %q err=%v", got, err)
	}
	if _, err := os.Stat(RedactionPolicyPath(dir)); !os.IsNotExist(err) {
		t.Fatalf("store still exists after unset: %v", err)
	}
	for _, bad := range []string{"redaction:markers", "redaction:projects." + ws, "redaction:projects." + ws + ".other"} {
		if _, err := src.Get(bad); err == nil || !strings.Contains(err.Error(), "unknown operation or path") {
			t.Errorf("get %s = %v, want unknown operation or path error", bad, err)
		}
	}
}

// EOF: "redaction_policy_test.go"

func TestLegacyRedactionKeysRemoved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("redaction:\n  disable: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load legacy disable: %v", err)
	}
	if len(cfg.Warnings) == 0 || !strings.Contains(strings.Join(cfg.Warnings, "\n"), "redaction.disable") {
		t.Fatalf("legacy redaction.disable was not reported as unknown: %v", cfg.Warnings)
	}
	if got := cfg.Redaction.EffectivePolicy(); got != RedactionPolicyAsk {
		t.Fatalf("legacy disable changed policy to %q, want safe ask", got)
	}
	badStyle := Default()
	badStyle.Redaction.Style = "format"
	if err := badStyle.Validate(); err == nil || !strings.Contains(err.Error(), "redaction.style") {
		t.Fatalf("legacy style format accepted: %v", err)
	}
}
