// File: "output_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOutputConfigDefaultsLoadValidateAndEnv(t *testing.T) {
	def := Default()
	if def.Output.Level != "normal" || def.Output.Thinking != "inherit" || def.Output.Tools != "inherit" ||
		def.Output.Timings != "steps+tools" || def.Output.PreviewLines != 8 || def.Output.ThinkingLines != 4 || def.Output.ExpandAll {
		t.Fatalf("default output = %+v", def.Output)
	}
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	for _, key := range []string{"WE_OUTPUT_LEVEL", "WE_OUTPUT_THINKING", "WE_OUTPUT_TOOLS", "WE_OUTPUT_TIMINGS", "WE_OUTPUT_PREVIEW_LINES", "WE_OUTPUT_THINKING_LINES", "WE_OUTPUT_EXPAND_ALL"} {
		t.Setenv(key, "")
	}
	yamlPath := filepath.Join(dir, "config.yaml")
	body := `output:
  level: verbose
  thinking: hidden
  tools: head
  timings: full
  preview-lines: 12
  thinking-lines: 6
  expand-all: true
hide-thinking-block: true
`
	if err := os.WriteFile(yamlPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(yamlPath)
	if err != nil {
		t.Fatalf("Load output: %v", err)
	}
	if cfg.Output.Level != "verbose" || cfg.Output.Thinking != "hidden" || cfg.Output.Tools != "head" ||
		cfg.Output.Timings != "full" || cfg.Output.PreviewLines != 12 || cfg.Output.ThinkingLines != 6 || !cfg.Output.ExpandAll {
		t.Fatalf("loaded output = %+v", cfg.Output)
	}
	// Explicit output.thinking wins over legacy hide-thinking-block.
	cfg.Output.Thinking = "head"
	cfg.HideThinkingBlock = true
	if got := cfg.EffectiveThinkingMode(); got != "head" {
		t.Fatalf("explicit thinking won? got %q", got)
	}
	cfg.Output.Thinking = "inherit"
	if got := cfg.EffectiveThinkingMode(); got != "hidden" {
		t.Fatalf("legacy hide-thinking-block should map to hidden, got %q", got)
	}
	// camelCase aliases normalize to canonical keys.
	aliasPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(aliasPath, []byte(`{"output":{"previewLines":5,"thinkingLines":7,"expandAll":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(aliasPath)
	if err != nil || cfg.Output.PreviewLines != 5 || cfg.Output.ThinkingLines != 7 || !cfg.Output.ExpandAll {
		t.Fatalf("alias output = %+v err=%v", cfg.Output, err)
	}
	// Environment overrides.
	_ = os.Remove(aliasPath)
	t.Setenv("WE_OUTPUT_LEVEL", "quiet")
	t.Setenv("WE_OUTPUT_PREVIEW_LINES", "9")
	t.Setenv("WE_OUTPUT_THINKING_LINES", "3")
	t.Setenv("WE_OUTPUT_EXPAND_ALL", "true")
	cfg, err = Load("")
	if err != nil || cfg.Output.Level != "quiet" || cfg.Output.PreviewLines != 9 || cfg.Output.ThinkingLines != 3 || !cfg.Output.ExpandAll {
		t.Fatalf("env output = %+v err=%v", cfg.Output, err)
	}
	// Invalid values fail closed.
	bad := []func(*Config){
		func(c *Config) { c.Output.Level = "loud" },
		func(c *Config) { c.Output.Thinking = "sometimes" },
		func(c *Config) { c.Output.Tools = "all" },
		func(c *Config) { c.Output.Timings = "lots" },
		func(c *Config) { c.Output.PreviewLines = 0 },
		func(c *Config) { c.Output.PreviewLines = 101 },
		func(c *Config) { c.Output.ThinkingLines = 0 },
		func(c *Config) { c.Output.ThinkingLines = 101 },
	}
	for i, mutate := range bad {
		c := Default()
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("bad output case %d accepted: %+v", i, c.Output)
		}
	}
}

func TestOutputSetupKeyValueUnsetAndSaveRoundTrip(t *testing.T) {
	cfg := Default()
	for _, tc := range [][2]string{
		{"output.level", "debug"},
		{"output.thinking", "full"},
		{"output.tools", "hidden"},
		{"output.timings", "off"},
		{"output.preview-lines", "15"},
		{"output.thinking-lines", "9"},
		{"output.expand-all", "true"},
	} {
		if err := ApplySetupKey(&cfg, tc[0], tc[1], nil); err != nil {
			t.Fatalf("ApplySetupKey %s=%s: %v", tc[0], tc[1], err)
		}
		if got := SetupConfigValue(cfg, tc[0]); got != tc[1] {
			t.Errorf("SetupConfigValue %s=%q, want %q", tc[0], got, tc[1])
		}
	}
	if err := ApplySetupKey(&cfg, "output.level", "bogus", nil); err == nil {
		t.Fatalf("invalid output.level accepted")
	}
	if err := ApplySetupKey(&cfg, "output.preview-lines", "0", nil); err == nil {
		t.Fatalf("invalid output.preview-lines accepted")
	}
	for _, key := range []string{"output.level", "output.preview-lines", "output.expand-all"} {
		if err := UnsetSetupKey(&cfg, key); err != nil {
			t.Fatalf("UnsetSetupKey %s: %v", key, err)
		}
	}
	if cfg.Output.Level != DefaultOutputLevel || cfg.Output.PreviewLines != DefaultOutputPreviewLines || cfg.Output.ExpandAll != DefaultOutputExpandAll {
		t.Fatalf("unset output = %+v", cfg.Output)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	cfg.Output.Level = "verbose"
	cfg.Output.ThinkingLines = 11
	if err := Save(path, cfg, false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "output:") || !strings.Contains(string(data), "level: verbose") {
		t.Fatalf("saved config missing output section:\n%s", data)
	}
	loaded, err := Load(path)
	if err != nil || loaded.Output.Level != "verbose" || loaded.Output.ThinkingLines != 11 {
		t.Fatalf("round-trip output = %+v err=%v", loaded.Output, err)
	}
}

// EOF: "output_test.go"
