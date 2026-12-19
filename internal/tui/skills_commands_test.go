// File: "skills_commands_test.go"

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func writeSkillFixture(t *testing.T, root, name, content string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillValidationAndEnableSkillCommands(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeSkillFixture(t, filepath.Join(agentDir, "skills"), "review", "---\nname: review\ndescription: code review\n---\n\nReview $ARGUMENTS\n")
	writeSkillFixture(t, filepath.Join(agentDir, "skills"), "broken", "---\nname: broken\n---\n\nMissing description.\n")
	cfg := config.Default()
	s := &session{opts: Options{WorkDir: ws, Config: cfg}, cfg: cfg}
	s.loadResources()
	if len(s.skills) != 1 || s.skills[0].Name != "review" {
		t.Fatalf("validated skills = %+v, want only review", s.skills)
	}
	if !strings.Contains(strings.Join(s.transcript, "\n"), "skill \"broken\" skipped") {
		t.Errorf("missing invalid skill warning: %q", s.transcript)
	}
	if spec, ok := s.lookupCommand("/skill:review"); !ok || !spec.Dynamic {
		t.Errorf("valid skill command not registered: %+v ok=%v", spec, ok)
	}
	if _, ok := s.lookupCommand("/skill:broken"); ok {
		t.Errorf("invalid skill command registered")
	}
	text, ok := s.expandCustomCommand("/skill:review src")
	if !ok || !strings.Contains(text, "Review $ARGUMENTS") || !strings.Contains(text, "src") {
		t.Errorf("expandCustomCommand = %q ok=%v", text, ok)
	}

	// enable-skill-commands=false disables /skill:<name> registration and
	// execution while the skill resource remains loaded.
	cfgNoSkills := cfg
	cfgNoSkills.EnableSkillCommands = false
	s.cfg = cfgNoSkills
	if _, ok := s.lookupCommand("/skill:review"); ok {
		t.Errorf("skill command registered with enable-skill-commands=false")
	}
	if _, ok := s.expandCustomCommand("/skill:review src"); ok {
		t.Errorf("skill command executed with enable-skill-commands=false")
	}
	out := s.handleCommand("/skill:review src")
	if !strings.Contains(out, "skill commands are disabled") {
		t.Errorf("disabled skill command output = %q", out)
	}
	if !strings.Contains(s.customCommandsHelp(), "none") {
		t.Errorf("custom commands help should be empty when skills disabled: %q", s.customCommandsHelp())
	}
	if len(s.skills) != 1 {
		t.Errorf("skills resource should remain loaded: %+v", s.skills)
	}
}

func TestSettingsMenuSkillCommandsAndScrollLines(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	s := &session{opts: Options{WorkDir: t.TempDir(), Config: cfg}, cfg: cfg}
	menu := s.settingsMenuText()
	if !strings.Contains(menu, "12 Skill commands") || !strings.Contains(menu, "13 Scroll lines") {
		t.Fatalf("settings menu missing new items:\n%s", menu)
	}
	if out := s.handleMenu("12"); !strings.Contains(out, "skill commands: disabled") || s.cfg.EnableSkillCommands {
		t.Fatalf("toggle skill commands = %q cfg=%v", out, s.cfg.EnableSkillCommands)
	}
	loaded, err := config.LoadFile("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.EnableSkillCommands {
		t.Errorf("enable-skill-commands not persisted: %+v", loaded.EnableSkillCommands)
	}
	if out := s.handleMenu("13"); !strings.Contains(out, "select scroll-lines") {
		t.Fatalf("scroll-lines prompt = %q", out)
	}
	if out := s.handleMenu("2"); !strings.Contains(out, "applied: scroll-lines=2") || s.cfg.ScrollLines != 2 {
		t.Fatalf("set scroll-lines = %q cfg=%d", out, s.cfg.ScrollLines)
	}
	if out := s.handleMenu("13"); !strings.Contains(out, "select scroll-lines") {
		t.Fatalf("scroll-lines prompt again = %q", out)
	}
	if out := s.handleMenu("9"); !strings.Contains(out, "error: invalid scroll-lines") {
		t.Fatalf("invalid scroll-lines = %q", out)
	}
}

// EOF: "skills_commands_test.go"
