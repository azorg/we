// File: "extension_subcommands_test.go"

package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/ext"
)

func TestExtensionSubcommandCompletionDoesNotInvoke(t *testing.T) {
	s := goldenBaseSession()
	var calls [][]string
	s.opts.ExtensionCommands = []ExtensionCommand{{
		Name: "todo", Description: "Manage todos",
		Subcommands: []ext.CommandSubcommand{{Name: "list"}, {Name: "clear", Description: "Clear the task list"}},
		Run: func(args []string) (string, error) {
			calls = append(calls, slices.Clone(args))
			return "cleared", nil
		},
	}}
	if got := atValues(atItems(t, s, "/todo ")); !slices.Equal(got, []string{"list", "clear"}) {
		t.Fatalf("all choices = %v", got)
	}
	if got := atValues(atItems(t, s, "/todo clear ")); len(got) != 0 {
		t.Fatalf("later argument choices = %v", got)
	}
	if got := s.handleCommand("/help todo"); !strings.Contains(got, "clear — Clear the task list") {
		t.Fatalf("help missing declared metadata: %s", got)
	}
	atItems(t, s, "/todo cle")
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if got := strings.TrimSpace(string(s.editBuffer)); got != "/todo clear" || len(calls) != 0 {
		t.Fatalf("Tab: editor=%q, calls=%v", got, calls)
	}
	s.handleKeyName(context.Background(), "enter", 0, nil)
	if len(calls) != 1 || !slices.Equal(calls[0], []string{"clear"}) {
		t.Fatalf("Enter calls = %v", calls)
	}
}

// EOF: "extension_subcommands_test.go"
