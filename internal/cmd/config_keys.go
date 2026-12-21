// File: "config_keys.go"

package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
)

func keybindingsListText(kb *config.Keybindings) string {
	var b strings.Builder
	b.WriteString("Active keybindings (edit with we config keys <action> <keys|default|disable> or ~/.we/keybindings.yaml):")
	for _, action := range config.KeyActions() {
		fmt.Fprintf(&b, "\n  %-34s %-34s %s", action, kb.KeysText(action), config.KeyActionDesc(action))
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

func cloneKeybindingsDefaults(kb *config.Keybindings) *config.Keybindings {
	out := &config.Keybindings{Bindings: config.DefaultKeybindings(), Path: kb.Path}
	for action, keys := range kb.Bindings {
		if config.IsKeyAction(action) {
			out.Bindings[action] = append([]string(nil), keys...)
		}
	}
	return out
}

func runConfigKeysDefaults(streams IO) int {
	kbPath := config.KeybindingsPathForDir(config.DefaultDir())
	kb := config.LoadKeybindings(kbPath)
	kb.Path = kbPath
	kb.Bindings = config.DefaultKeybindings()
	if err := kb.Save(); err != nil {
		fmt.Fprintf(streams.Stderr, "we config keys: %v\n", err)
		return 1
	}
	fmt.Fprintf(streams.Stdout, "keybindings defaults written: %s\n", kb.Path)
	return 0
}

func runConfigKeysInteractive(streams IO, p *cliPrompter, requireTTY bool) int {
	if requireTTY && !streamIsTerminal(streams) {
		fmt.Fprintln(streams.Stderr, "we config keys: interactive keybindings editor requires a TTY; use: we config keys <action> <keys|default|disable>")
		return 2
	}
	if p == nil {
		p = newCLIPrompter(streams)
	}
	kbPath := config.KeybindingsPathForDir(config.DefaultDir())
	kb := config.LoadKeybindings(kbPath)
	kb.Path = kbPath
	created := false
	if _, err := os.Stat(kb.Path); err != nil {
		created = true
		if err := kb.Save(); err != nil {
			fmt.Fprintf(streams.Stderr, "we config keys: %v\n", err)
			return 1
		}
	}
	if created {
		fmt.Fprintf(streams.Stdout, "keybindings created: %s\n\n", kb.Path)
	}
	fmt.Fprintln(streams.Stdout, keybindingsListText(kb))
	clone := cloneKeybindingsDefaults(kb)
	changed := 0
	for _, action := range config.KeyActions() {
		current := clone.Bindings[action]
		def := "(disabled)"
		if len(current) > 0 {
			def = strings.Join(current, ", ")
		}
		prompt := fmt.Sprintf("%s (%s; type keys, default, disable) [%s]:", action, config.KeyActionDesc(action), def)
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
			keys, perr := config.ParseKeybindingList(action, trimmed)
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
		fmt.Fprintf(streams.Stderr, "we config keys: %v\n", err)
		return 1
	}
	fmt.Fprintf(streams.Stdout, "applied: keybindings changed=%d path=%s\n", changed, clone.Path)
	return 0
}

// EOF: "config_keys.go"
