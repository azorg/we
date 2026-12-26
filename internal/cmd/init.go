// File: "init.go"

package cmd

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/cterm/pkg/expandhome"
	"github.com/azorg/we/internal/core"
)

// initApp implements `we init`: create project instruction files.
type initApp struct{}

// Name implements App.
func (initApp) Name() string { return "init" }

// Description implements App.
func (initApp) Description() string {
	return "create project instructions (AGENTS.md, optionally CLAUDE.md)"
}

// Run implements App.
func (initApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "init", args); handled {
		return code
	}
	yes := false
	claude := false
	var pos []string
	end := false
	for _, a := range args {
		if !end && a == "--" {
			end = true
			continue
		}
		if !end && strings.HasPrefix(a, "-") && a != "-" {
			name, _, hasValue, ok := splitOption(a)
			if !ok || hasValue {
				outWritef(streams.Stderr, "we init: unknown option %s\n", a)
				return 2
			}
			switch name {
			case "yes", "y":
				yes = true
			case "claude":
				claude = true
			default:
				outWritef(streams.Stderr, "we init: unknown option %s\n", a)
				return 2
			}
			continue
		}
		pos = append(pos, a)
	}
	if len(pos) > 1 {
		outWriteln(streams.Stderr, "usage: we init [dir] [--yes] [--claude]")
		return 2
	}
	dir := "."
	if len(pos) == 1 {
		dir = pos[0]
	}
	expanded, err := expandhome.ExpandHome(dir)
	if err != nil {
		outWritef(streams.Stderr, "we init: %v\n", err)
		return 2
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		outWritef(streams.Stderr, "we init: %v\n", err)
		return 2
	}
	info, err := os.Stat(abs)
	if err != nil {
		outWritef(streams.Stderr, "we: init: %v\n", err)
		return 1
	}
	if !info.IsDir() {
		outWritef(streams.Stderr, "we: init: %s: not a directory\n", abs)
		return 1
	}
	names := []string{"AGENTS.md"}
	if claude {
		names = append(names, "CLAUDE.md")
	}
	if !yes {
		if !streamIsTerminal(streams) {
			outWriteln(streams.Stderr, "we init: pass --yes to create project instructions non-interactively")
			return 2
		}
		outWritef(streams.Stderr, "we init: create %s in %s? [y/N]: ", strings.Join(names, ", "), abs)
		line, _ := bufio.NewReader(streams.Stdin).ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
		default:
			outWriteln(streams.Stderr, "we init: cancelled")
			return 1
		}
	}
	created, err := core.CreateProjectInstructions(abs, names...)
	if err != nil {
		outWritef(streams.Stderr, "we: init: %v\n", err)
		return 1
	}
	for _, path := range created {
		outWritef(streams.Stdout, "created: %s\n", path)
	}
	return 0
}

// EOF: "init.go"
