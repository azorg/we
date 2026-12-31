// File: "resources_test.go"

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/trust"
)

func writeResourceFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStartupResourceSections(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	if err := trust.Set(agentDir, ws, trust.Trusted); err != nil {
		t.Fatal(err)
	}
	writeResourceFile(t, filepath.Join(ws, "AGENTS.md"), "SECRET_TOKEN_123\n")
	writeResourceFile(t, filepath.Join(agentDir, "agents", "helper.md"), "---\nname: helper\n---\nHelper prompt.\n")
	writeResourceFile(t, filepath.Join(ws, "agents", "reviewer.md"), "---\nname: reviewer\n---\nReviewer prompt.\n")
	if _, err := ext.New(filepath.Join(agentDir, "ext"), "demoext", "lua"); err != nil {
		t.Fatal(err)
	}
	writeResourceFile(t, filepath.Join(agentDir, "skills", "user-skill", "SKILL.md"), "---\nname: user-skill\ndescription: user skill\n---\nUser skill.\n")
	writeResourceFile(t, filepath.Join(ws, ".we", "skills", "proj-skill", "SKILL.md"), "---\nname: proj-skill\ndescription: project skill\n---\nProject skill.\n")

	cfg := config.Default()
	s := &session{opts: Options{WorkDir: ws, Config: cfg, MCPResources: []string{"user mcp:remote"}}, cfg: cfg}
	s.loadResources()
	lines := s.startupWelcomeLines(false)
	joined := strings.Join(lines, "\n")
	if strings.Contains(joined, "SECRET_TOKEN_123") {
		t.Fatalf("startup sections leaked context file content:\n%s", joined)
	}
	var contextLine, extLine, skillLine string
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "[Context]"):
			contextLine = l
		case strings.HasPrefix(l, "[Extensions]"):
			extLine = l
		case strings.HasPrefix(l, "[Skill]"):
			skillLine = l
		}
	}
	if contextLine == "" || extLine == "" || skillLine == "" {
		t.Fatalf("missing resource sections:\n%s", joined)
	}
	iCtx := strings.Index(joined, "[Context]")
	iExt := strings.Index(joined, "[Extensions]")
	iSkill := strings.Index(joined, "[Skill]")
	iVer := strings.Index(joined, " v")
	iHelp := strings.Index(joined, "Type /help")
	if iVer >= iHelp || iHelp >= iCtx || iCtx >= iExt || iExt >= iSkill {
		t.Errorf("startup block order wrong ver=%d help=%d ctx=%d ext=%d skill=%d:\n%s", iVer, iHelp, iCtx, iExt, iSkill, joined)
	}
	// Blocks are separated by blank lines.
	idxOf := func(pred func(string) bool) int {
		for i, l := range lines {
			if pred(l) {
				return i
			}
		}
		return -1
	}
	for _, check := range []struct {
		name string
		idx  int
	}{
		{"help", idxOf(func(l string) bool { return strings.HasPrefix(l, "Type /help") })},
		{"[Context]", idxOf(func(l string) bool { return strings.HasPrefix(l, "[Context]") })},
		{"[Extensions]", idxOf(func(l string) bool { return strings.HasPrefix(l, "[Extensions]") })},
		{"[Skill]", idxOf(func(l string) bool { return strings.HasPrefix(l, "[Skill]") })},
	} {
		if check.idx <= 0 || lines[check.idx-1] != "" {
			t.Errorf("startup block %s is not preceded by a blank line: %q", check.name, lines)
		}
	}
	for _, want := range []string{"project AGENTS.md", "user role:helper", "project role:reviewer"} {
		if !strings.Contains(contextLine, want) {
			t.Errorf("[Context] missing %q: %q", want, contextLine)
		}
	}
	for _, want := range []string{"user demoext (lua)", "user mcp:remote"} {
		if !strings.Contains(extLine, want) {
			t.Errorf("[Extensions] missing %q: %q", want, extLine)
		}
	}
	for _, want := range []string{"user user-skill", "project proj-skill"} {
		if !strings.Contains(skillLine, want) {
			t.Errorf("[Skill] missing %q: %q", want, skillLine)
		}
	}

	// quietStartup modes hide the sections together with the full header.
	cfgTrue := cfg
	cfgTrue.QuietStartup = "true"
	s.cfg = cfgTrue
	if lines := s.startupWelcomeLines(false); len(lines) != 0 {
		t.Errorf("quietStartup=true lines = %v, want none", lines)
	}
	cfgHeader := cfg
	cfgHeader.QuietStartup = "header"
	s.cfg = cfgHeader
	lines = s.startupWelcomeLines(false)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "v") || strings.Contains(strings.Join(lines, "\n"), "[Context]") {
		t.Errorf("quietStartup=header lines = %q", lines)
	}

	// --no-context-files/--no-mcp/--no-tools hide their resource groups.
	s.cfg = cfg
	s.opts.NoContextFiles = true
	s.opts.NoMCP = true
	s.opts.NoTools = true
	lines = s.startupWelcomeLines(false)
	joined = strings.Join(lines, "\n")
	for _, unwanted := range []string{"AGENTS.md", "mcp:remote", "demoext"} {
		if strings.Contains(joined, unwanted) {
			t.Errorf("disabled resource %q still listed:\n%s", unwanted, joined)
		}
	}
	if !strings.Contains(joined, "project proj-skill") {
		t.Errorf("skills should remain loaded:\n%s", joined)
	}
}

func TestWelcomeSeparatorBeforeFirstMessage(t *testing.T) {
	s := &session{rawMode: true, transcript: startupWelcomeLines(false), welcomeSeparator: true}
	s.say("> hello")
	n := len(s.transcript)
	if n < 2 || s.transcript[n-2] != "" || s.transcript[n-1] != "> hello" {
		t.Fatalf("welcome not separated from first message: %q", s.transcript[n-3:])
	}
	// Subsequent messages do not add another blank separator.
	s.say("second")
	if s.transcript[len(s.transcript)-2] != "> hello" {
		t.Fatalf("unexpected extra separator: %q", s.transcript[len(s.transcript)-3:])
	}
}

// EOF: "resources_test.go"

func TestExtensionResourcesDeduplicateSymlinkAlias(t *testing.T) {
	base := t.TempDir()
	agentDir := filepath.Join(base, "real-we")
	ws := filepath.Join(base, "home")
	for _, dir := range []string{agentDir, ws} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(agentDir, filepath.Join(ws, ".we")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_AGENT_DIR", agentDir)
	if err := trust.Set(agentDir, ws, trust.Trusted); err != nil {
		t.Fatal(err)
	}
	if _, err := ext.New(filepath.Join(agentDir, "ext"), "voicedemo", "lua"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	s := &session{opts: Options{WorkDir: ws, Config: cfg}, cfg: cfg}
	items := s.extensionResourceItems()
	count := 0
	for _, item := range items {
		if strings.Contains(item, "voicedemo (lua)") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("voicedemo listed %d times across symlink aliases: %v", count, items)
	}
}
