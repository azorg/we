// File: "quiet_startup_test.go"

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQuietStartupConfigYAMLJSONAndEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_QUIET_STARTUP", "")
	yamlPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(yamlPath, []byte("quiet-startup: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(yamlPath)
	if err != nil {
		t.Fatalf("Load yaml bool: %v", err)
	}
	if cfg.QuietStartup != "true" {
		t.Fatalf("quiet-startup bool = %q, want true", cfg.QuietStartup)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate true: %v", err)
	}

	jsonPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(jsonPath, []byte(`{"quiet-startup":"header"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(jsonPath)
	if err != nil || cfg.QuietStartup != "header" {
		t.Fatalf("Load json header = %q err=%v", cfg.QuietStartup, err)
	}

	t.Setenv("WE_QUIET_STARTUP", "header")
	cfg, err = Load("")
	if err != nil || cfg.QuietStartup != "header" {
		t.Fatalf("env quiet-startup = %q err=%v", cfg.QuietStartup, err)
	}

	bad := Default()
	bad.QuietStartup = "sometimes"
	if err := bad.Validate(); err == nil {
		t.Fatalf("invalid quiet-startup accepted")
	}
}

func TestEnableSkillCommandsConfigYAMLJSONAndEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_ENABLE_SKILL_COMMANDS", "")
	if !Default().EnableSkillCommands {
		t.Fatalf("EnableSkillCommands default = false, want true")
	}
	yamlPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(yamlPath, []byte("enable-skill-commands: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(yamlPath)
	if err != nil || cfg.EnableSkillCommands {
		t.Fatalf("YAML enable-skill-commands=false -> %v err=%v", cfg.EnableSkillCommands, err)
	}
	jsonPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(jsonPath, []byte(`{"enable-skill-commands":false}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(jsonPath)
	if err != nil || cfg.EnableSkillCommands {
		t.Fatalf("JSON enable-skill-commands=false -> %v err=%v", cfg.EnableSkillCommands, err)
	}
	t.Setenv("WE_ENABLE_SKILL_COMMANDS", "false")
	cfg, err = Load("")
	if err != nil || cfg.EnableSkillCommands {
		t.Fatalf("env WE_ENABLE_SKILL_COMMANDS=false -> %v err=%v", cfg.EnableSkillCommands, err)
	}
}

// EOF: "quiet_startup_test.go"
