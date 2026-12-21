// File: "config_output_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestConfigOutputTopLevelCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	run := func(args ...string) (int, string, string) {
		return runMainWithIO(t, "", args...)
	}
	if code, out, errOut := run("config", "output.level", "verbose"); code != 0 {
		t.Fatalf("set output.level code=%d out=%q err=%q", code, out, errOut)
	} else if !strings.Contains(out, "config:output.level: verbose") {
		t.Errorf("set output = %q", out)
	}
	if code, out, errOut := run("config", "output.level"); code != 0 || strings.TrimSpace(out) != "verbose" {
		t.Fatalf("get output.level code=%d out=%q err=%q", code, out, errOut)
	}
	for _, tc := range [][2]string{
		{"output.thinking", "hidden"},
		{"output.tools", "head"},
		{"output.timings", "full"},
		{"output.preview-lines", "12"},
		{"output.thinking-lines", "6"},
		{"output.expand-all", "true"},
	} {
		if code, out, errOut := run("config", tc[0], tc[1]); code != 0 {
			t.Fatalf("set %s=%s code=%d out=%q err=%q", tc[0], tc[1], code, out, errOut)
		}
	}
	path := filepath.Join(dir, "config.yaml")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Output.Level != "verbose" || cfg.Output.Thinking != "hidden" || cfg.Output.Tools != "head" ||
		cfg.Output.Timings != "full" || cfg.Output.PreviewLines != 12 || cfg.Output.ThinkingLines != 6 || !cfg.Output.ExpandAll {
		t.Fatalf("saved output = %+v", cfg.Output)
	}
	// Invalid values fail closed and do not rewrite the file.
	before, _ := os.ReadFile(path)
	if code, _, errOut := run("config", "output.level", "loud"); code == 0 {
		t.Fatalf("invalid output.level accepted")
	} else if !strings.Contains(errOut, "output.level") {
		t.Errorf("error does not name output.level: %q", errOut)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Errorf("invalid set rewrote config file")
	}
	if code, out, errOut := run("config", "unset", "output.level"); code != 0 {
		t.Fatalf("unset output.level code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err = config.Load(path)
	if err != nil || cfg.Output.Level != config.DefaultOutputLevel {
		t.Fatalf("unset level = %q err=%v", cfg.Output.Level, err)
	}
	// Legacy hide-thinking-block stays accepted through the same canonical path.
	if code, _, errOut := run("config", "hide-thinking-block", "true"); code != 0 {
		t.Fatalf("set hide-thinking-block code=%d err=%q", code, errOut)
	}
	cfg, err = config.Load(path)
	if err != nil || !cfg.HideThinkingBlock || cfg.EffectiveThinkingMode() != "hidden" {
		t.Fatalf("legacy hide-thinking-block = %+v err=%v", cfg, err)
	}
}

// EOF: "config_output_test.go"
