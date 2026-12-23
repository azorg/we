// File: "ext_settings_test.go"

package tui

import (
	"strings"
	"testing"
)

func TestExtensionSettingsCompletion(t *testing.T) {
	s := registryTestSession(t)
	s.opts.ExtensionChoices = func(prior []string) []string { return []string{[]string{"demo", "flag", "true"}[len(prior)]} }
	prior := []string{}
	for _, want := range []string{"config", "demo", "flag", "true"} {
		items := s.completeCommandArgs("/ext", prior, len(prior), want[:1])
		if len(items) != 1 || items[0].Value != want {
			t.Fatalf("%v: %+v", prior, items)
		}
		prior = append(prior, want)
	}
}

func TestExtensionManagementCompletion(t *testing.T) {
	s := registryTestSession(t)
	s.opts.ExtensionNames = func() []string { return []string{"todo", "beep"} }
	values := func(items []completionItem) map[string]bool {
		out := map[string]bool{}
		for _, it := range items {
			out[it.Value] = true
		}
		return out
	}
	subcommands := values(s.completeCommandArgs("/ext", nil, 0, ""))
	for _, want := range []string{"list", "enable", "disable", "uninstall", "config", "new", "lint", "test", "invoke", "pack", "install", "keygen"} {
		if !subcommands[want] {
			t.Errorf("/ext subcommand completion missing %q: %v", want, subcommands)
		}
	}
	for _, prior := range [][]string{{"disable"}, {"enable"}, {"uninstall"}} {
		names := values(s.completeCommandArgs("/ext", prior, 1, ""))
		if !names["todo"] || !names["beep"] {
			t.Errorf("/ext %v names completion = %v", prior, names)
		}
	}
	confirm := values(s.completeCommandArgs("/ext", []string{"uninstall", "todo"}, 2, ""))
	if !confirm["--yes"] {
		t.Errorf("/ext uninstall confirm completion = %v", confirm)
	}
	help := s.commandHelpText("/ext")
	for _, want := range []string{"Usage: /ext <list|enable|disable|uninstall|config", "/ext disable todo", "/ext uninstall todo --yes"} {
		if !strings.Contains(help, want) {
			t.Errorf("/ext help missing %q:\n%s", want, help)
		}
	}
}

func TestExtensionManagementCommandRouting(t *testing.T) {
	s := registryTestSession(t)
	var calls []string
	s.opts.AppletOperation = func(command, op string, args []string) (string, error) {
		calls = append(calls, command+" "+op+" "+strings.Join(args, " "))
		return "ok:" + op, nil
	}
	if out := s.handleCommand("/ext list"); out != "ok:list" {
		t.Errorf("/ext list = %q", out)
	}
	if out := s.handleCommand("/ext disable todo"); out != "ok:disable (applies on next TUI start)" {
		t.Errorf("/ext disable todo = %q", out)
	}
	if out := s.handleCommand("/ext enable todo"); out != "ok:enable (applies on next TUI start)" {
		t.Errorf("/ext enable todo = %q", out)
	}
	if out := s.handleCommand("/ext uninstall todo"); !strings.HasPrefix(out, "confirm: run ") || !strings.Contains(out, "/ext uninstall todo --yes") {
		t.Errorf("/ext uninstall todo = %q", out)
	}
	if out := s.handleCommand("/ext uninstall todo --yes"); out != "ok:uninstall (applies on next TUI start)" {
		t.Errorf("/ext uninstall todo --yes = %q", out)
	}
	if out := s.handleCommand("/ext bogus"); !strings.Contains(out, "unknown /ext subcommand") {
		t.Errorf("/ext bogus = %q", out)
	}
	want := []string{
		"ext list ",
		"ext disable todo",
		"ext enable todo",
		"ext uninstall todo --yes",
	}
	if len(calls) != len(want) {
		t.Fatalf("applet calls = %q, want %q", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("applet call %d = %q, want %q", i, calls[i], want[i])
		}
	}
}

// EOF: "ext_settings_test.go"
