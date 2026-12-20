// File: "hints_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

func TestPrependWelcomeSeparatesExistingMessages(t *testing.T) {
	got := prependWelcome([]string{"welcome", "[Skill] none"}, []string{"hint"})
	if len(got) != 4 || got[0] != "welcome" || got[1] != "[Skill] none" || got[2] != "" || got[3] != "hint" {
		t.Fatalf("prependWelcome = %#v", got)
	}
	if got := prependWelcome([]string{"welcome"}, nil); len(got) != 1 {
		t.Fatalf("empty existing = %#v", got)
	}
	if got := prependWelcome(nil, []string{"hint"}); len(got) != 1 || got[0] != "hint" {
		t.Fatalf("empty welcome = %#v", got)
	}
}

func TestTrustPromptExplicitKeysAndHighlight(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	if err := os.WriteFile(filepath.Join(ws, "AGENTS.md"), []byte("project rules"), 0o644); err != nil {
		t.Fatal(err)
	}
	input := "y\n/quit\n"
	var out strings.Builder
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), ModelRef: "m", Mode: core.PermissionChat,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"Project resources found in " + ws + ":",
		".we/, AGENTS.md/CLAUDE.md, agents/",
		"Trust this project? Type y<ENTER> to allow, or n<ENTER> to deny.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("trust output missing %q:\n%s", want, text)
		}
	}
	theme, _ := LookupTheme("dark")
	s := &session{colors: true, theme: theme}
	line := s.highlightHintLine("Trust this project? Type y<ENTER> to allow, or n<ENTER> to deny.")
	if !strings.Contains(line, Paint("y", theme.Success, true)+"<ENTER>") {
		t.Errorf("y key not highlighted: %q", line)
	}
	if !strings.Contains(line, Paint("n", theme.Error, true)+"<ENTER>") {
		t.Errorf("n key not highlighted: %q", line)
	}
}

func TestSetupHintListsExplicitCommands(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("OPENCODE_API_KEY", "")
	executor := func(context.Context, string, []llm.ContentBlock, []llm.Message, core.PermissionMode, string, core.Approver, func(core.Event)) (core.Result, error) {
		return core.Result{Text: "ok"}, nil
	}
	input := "cancel\n/quit\n"
	var out strings.Builder
	if err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), ModelRef: "opencode-go/deepseek-v4.1-flash",
		Mode: core.PermissionChat, Executor: executor,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"No provider/model credential is configured.",
		"TUI: /wizard",
		"CLI: we config wizard --provider opencode-go --model deepseek-v4.1-flash",
		"--api-key-stdin",
		"CLI: we auth set --provider opencode-go --api-key-stdin",
		"Opening the setup wizard now; type cancel to skip.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("setup hint missing %q:\n%s", want, text)
		}
	}
	theme, _ := LookupTheme("dark")
	s := &session{colors: true, theme: theme}
	line := s.highlightHintLine("  TUI: /wizard — interactive provider/model wizard (type cancel to skip)")
	if !strings.Contains(line, Paint("/wizard", theme.Prompt, true)) {
		t.Errorf("/wizard not highlighted: %q", line)
	}
	line = s.highlightHintLine("  CLI: we config wizard --provider opencode-go --model deepseek-v4.1-flash")
	if !strings.Contains(line, Paint("we config wizard", theme.Accent, true)) {
		t.Errorf("CLI wizard command not highlighted: %q", line)
	}
}

func TestHelpCommandsHighlightedWithThemeColor(t *testing.T) {
	theme, _ := LookupTheme("dark")
	s := &session{colors: true, theme: theme, opts: Options{WorkDir: t.TempDir()}}
	s.sayHighlightedCommands(s.helpText())
	text := strings.Join(s.transcript, "\n")
	for _, cmd := range []string{"/help", "/hotkeys", "/model", "/wizard", "/energy"} {
		if !strings.Contains(text, Paint(cmd, theme.Accent, true)) {
			t.Errorf("help output missing highlighted command %s:\n%s", cmd, text)
		}
	}
	plain := &session{colors: false, theme: theme, opts: Options{WorkDir: t.TempDir()}}
	plain.sayHighlightedCommands(plain.helpText())
	if strings.Contains(strings.Join(plain.transcript, "\n"), "\x1b[") {
		t.Errorf("plain help must not contain ANSI escapes")
	}
}

// EOF: "hints_test.go"
