// File: "config_keys.go"

package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/azorg/we/internal/tui"
)

func keybindingsListText(kb *tui.Keybindings) string {
	var b strings.Builder
	b.WriteString("Active keybindings (edit in CLI setup keys or ~/.we/keybindings.yaml):")
	for _, action := range tui.KeyActions() {
		keys := "(disabled)"
		if len(kb.Bindings[action]) > 0 {
			keys = strings.Join(kb.Bindings[action], ", ")
		}
		fmt.Fprintf(&b, "\n  %-34s %-34s %s", action, keys, tui.KeyActionDesc(action))
	}
	return b.String()
}

func keysEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func cloneKeybindingsDefaults(kb *tui.Keybindings) *tui.Keybindings {
	out := &tui.Keybindings{Bindings: tui.DefaultKeybindings(), Path: kb.Path}
	for action, keys := range kb.Bindings {
		if tui.IsKeyAction(action) {
			out.Bindings[action] = append([]string(nil), keys...)
		}
	}
	return out
}

func runConfigSetupKeys(streams IO, p *cliPrompter, args []string, interactive, tty bool) int {
	if len(args) > 0 && args[0] == "--defaults" {
		if len(args) > 1 {
			fmt.Fprintln(streams.Stderr, "we config setup keys: --defaults takes no arguments")
			return 2
		}
		kb := tui.LoadKeybindings("")
		kb.Bindings = tui.DefaultKeybindings()
		if err := kb.Save(); err != nil {
			fmt.Fprintf(streams.Stderr, "we config setup keys: %v\n", err)
			return 1
		}
		fmt.Fprintf(streams.Stdout, "keybindings defaults written: %s\n", kb.Path)
		return 0
	}
	if len(args) >= 2 {
		action := strings.TrimSpace(args[0])
		if !tui.IsKeyAction(action) {
			fmt.Fprintf(streams.Stderr, "we config setup keys: error: unknown keybinding action %q (use TUI /hotkeys to list actions)\n", action)
			return 2
		}
		keys, err := tui.ParseKeybindingList(action, strings.Join(args[1:], " "))
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config setup keys: error: %v\n", err)
			return 1
		}
		kb := tui.LoadKeybindings("")
		kb.Bindings[action] = keys
		if err := kb.Save(); err != nil {
			fmt.Fprintf(streams.Stderr, "we config setup keys: %v\n", err)
			return 1
		}
		text := "(disabled)"
		if len(keys) > 0 {
			text = strings.Join(keys, ", ")
		}
		fmt.Fprintf(streams.Stdout, "applied: keybindings %s=%s\n", action, text)
		return 0
	}
	if len(args) == 1 {
		if !tui.IsKeyAction(strings.TrimSpace(args[0])) {
			fmt.Fprintf(streams.Stderr, "we config setup keys: error: unknown keybinding action %q\n", args[0])
			return 2
		}
		fmt.Fprintln(streams.Stderr, "we config setup keys: error: missing keys for action; usage: we config setup keys <action> <keys|default|disable>")
		return 2
	}
	if !interactive && !tty {
		fmt.Fprintln(streams.Stderr, "we config setup keys: interactive keybindings wizard requires a TTY; use --interactive or we config setup keys <action> <keys|default|disable>")
		return 2
	}
	if p == nil {
		p = newCLIPrompter(streams)
	}
	kb := tui.LoadKeybindings("")
	created := false
	if _, err := os.Stat(kb.Path); err != nil {
		created = true
		if err := kb.Save(); err != nil {
			fmt.Fprintf(streams.Stderr, "we config setup keys: %v\n", err)
			return 1
		}
	}
	if created {
		fmt.Fprintf(streams.Stdout, "keybindings created: %s\n\n", kb.Path)
	}
	fmt.Fprintln(streams.Stdout, keybindingsListText(kb))
	clone := cloneKeybindingsDefaults(kb)
	changed := 0
	for _, action := range tui.KeyActions() {
		current := clone.Bindings[action]
		def := "(disabled)"
		if len(current) > 0 {
			def = strings.Join(current, ", ")
		}
		prompt := fmt.Sprintf("%s (%s; type keys, default, disable) [%s]:", action, tui.KeyActionDesc(action), def)
		for {
			line, err := p.Line(prompt, []string{"default", "disable"})
			if err != nil {
				return flowInputError(streams, "config", err)
			}
			trimmed := strings.TrimSpace(line)
			if strings.EqualFold(trimmed, "cancel") || trimmed == "/cancel" {
				fmt.Fprintln(streams.Stdout, "config cancelled")
				return 0
			}
			if trimmed == "" {
				break
			}
			keys, perr := tui.ParseKeybindingList(action, trimmed)
			if perr != nil {
				fmt.Fprintf(streams.Stderr, "error: %v\n", perr)
				continue
			}
			if !keysEqual(keys, clone.Bindings[action]) {
				clone.Bindings[action] = keys
				changed++
			}
			break
		}
	}
	if changed == 0 {
		fmt.Fprintln(streams.Stdout, "applied: keybindings unchanged")
		return 0
	}
	if err := clone.Save(); err != nil {
		fmt.Fprintf(streams.Stderr, "we config setup keys: %v\n", err)
		return 1
	}
	fmt.Fprintf(streams.Stdout, "applied: keybindings changed=%d path=%s\n", changed, clone.Path)
	return 0
}

// EOF: "config_keys.go"
