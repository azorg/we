// File: "index_command_test.go"

package tui

import (
	"errors"
	"strings"
	"testing"
)

func TestIndexCommandUnavailable(t *testing.T) {
	s := setupTestSession(t)
	if out := s.handleCommand("/idx stats"); out != "error: workspace index is not available in this session" {
		t.Fatalf("/idx without hook = %q", out)
	}
}

func TestIndexCommandUsageAndMCP(t *testing.T) {
	s := setupTestSession(t)
	called := false
	s.opts.IndexOperation = func(args []string) (string, error) {
		called = true
		return "unexpected", nil
	}
	out := s.handleCommand("/idx")
	if !strings.HasPrefix(out, "usage: /idx <build|check|stats|search|sym|refs|file|map|docs|export> [args]") {
		t.Fatalf("/idx usage = %q", out)
	}
	if called {
		t.Fatal("/idx without args called the operation")
	}
	for _, line := range []string{"/idx mcp", "/idx MCP", "/idx mcp --root /tmp"} {
		out = s.handleCommand(line)
		if out != "error: /idx mcp is not available in the TUI; run `we idx mcp`" {
			t.Fatalf("%q = %q", line, out)
		}
	}
	if called {
		t.Fatal("/idx mcp called the operation")
	}
}

func TestIndexCommandRouting(t *testing.T) {
	var got []string
	s := setupTestSession(t)
	s.opts.IndexOperation = func(args []string) (string, error) {
		got = append([]string(nil), args...)
		return "  build: providers=1 files=2  \n", nil
	}
	out := s.handleCommand(`/idx search "index provider" --language go`)
	if out != "build: providers=1 files=2" {
		t.Fatalf("/idx search output = %q", out)
	}
	want := []string{"search", "index provider", "--language", "go"}
	if len(got) != len(want) {
		t.Fatalf("/idx args = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("/idx args = %q, want %q", got, want)
		}
	}

	s.opts.IndexOperation = func(args []string) (string, error) {
		return "", errors.New("we idx: no index provider available")
	}
	if out := s.handleCommand("/idx stats"); out != "error: we idx: no index provider available" {
		t.Fatalf("/idx error = %q", out)
	}
}

func TestIndexCommandHelpAndCompletions(t *testing.T) {
	s := setupTestSession(t)
	spec, ok := s.lookupCommand("/idx")
	if !ok {
		t.Fatal("registry missing /idx")
	}
	if spec.Category != "General" {
		t.Fatalf("/idx category = %q", spec.Category)
	}
	for _, line := range []string{"/help /idx", "/idx --help", "/idx -h"} {
		out := s.handleCommand(line)
		for _, token := range []string{"Command: /idx", "Usage: /idx <build|", "Description:", "Arguments:", "Examples:"} {
			if !strings.Contains(out, token) {
				t.Errorf("%s missing %q:\n%s", line, token, out)
			}
		}
	}
	has := func(items []completionItem, value string) bool {
		for _, it := range items {
			if it.Value == value {
				return true
			}
		}
		return false
	}
	subs := s.completeCommandArgs("/idx", nil, 1, "")
	for _, sub := range indexSubcommands {
		if !has(subs, sub) {
			t.Errorf("first-arg completion missing %q: %+v", sub, subs)
		}
	}
	if len(subs) != len(indexSubcommands) {
		t.Errorf("first-arg completion count = %d, want %d", len(subs), len(indexSubcommands))
	}
	flags := s.completeCommandArgs("/idx", []string{"search"}, 2, "")
	for _, flag := range []string{"--root", "--json", "--limit", "--language", "--provider", "--path"} {
		if !has(flags, flag) {
			t.Errorf("flag completion missing %q: %+v", flag, flags)
		}
	}
	if has(flags, "--maps") {
		t.Errorf("--maps offered outside build: %+v", flags)
	}
	buildFlags := s.completeCommandArgs("/idx", []string{"build"}, 2, "")
	if !has(buildFlags, "--maps") {
		t.Errorf("build completion missing --maps: %+v", buildFlags)
	}
}

// EOF: "index_command_test.go"
