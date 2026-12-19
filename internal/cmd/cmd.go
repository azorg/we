// File: "cmd.go"

package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/azorg/we/version"
)

// Main runs the we command dispatcher and returns a process exit code.
//
// args includes argv[0]. The dispatcher supports global --help/-h and
// --version/-v, plus the applets registered in builtinApplets. Unknown
// commands and flags return exit code 2 with a diagnostic on stderr.
func Main(args []string, streams IO) int {
	if streams.Stdin == nil {
		streams.Stdin = os.Stdin
	}
	if streams.Stdout == nil {
		streams.Stdout = io.Discard
	}
	if streams.Stderr == nil {
		streams.Stderr = io.Discard
	}

	rest := args
	if len(args) > 0 && args[0] != "" {
		rest = args[1:]
	}
	if len(rest) == 0 {
		if started, code := maybeStartTUI(context.Background(), streams); started {
			return code
		}
		printTopHelp(streams.Stdout, "full")
		return 0
	}

	first := rest[0]
	switch first {
	case "-h", "--h":
		printTopHelp(streams.Stdout, "short")
		return 0
	case "-help", "--help":
		printTopHelp(streams.Stdout, "full")
		return 0
	case "help":
		return runHelpApplet(streams, rest[1:])
	case "-v", "--version":
		printVersion(streams.Stdout)
		return 0
	case "-p", "--print":
		return runApp{}.Run(context.Background(), streams, rest[1:])
	}
	if handled, code := handleConfigFlags(streams, rest); handled {
		return code
	}

	apps := builtinApplets()
	if app, ok := apps[first]; ok {
		ctx := context.Background()
		return app.Run(ctx, streams, rest[1:])
	}

	// Default command: a first token that is not a registered command is a
	// prompt (or an option for the default run command), matching pi and
	// SPEC-D section 2.1. Arguments are passed through unchanged so that
	// leading run flags and "--" keep their flag-package semantics.
	return runApp{}.Run(context.Background(), streams, rest)
}

// printVersion writes the build metadata line.
func printVersion(w io.Writer) {
	fmt.Fprintf(w, "we %s\n", version.BuildInfo())
}

// runHelpApplet handles "we help [command [subcommand...]]".
func runHelpApplet(streams IO, args []string) int {
	if len(args) == 0 {
		printTopHelp(streams.Stdout, "full")
		return 0
	}
	if mode := helpMode(args); mode == "short" {
		printTopHelp(streams.Stdout, "short")
		return 0
	}
	if args[0] == "we" {
		printTopHelp(streams.Stdout, "full")
		return 0
	}
	target := resolveHelpTarget("", args[1:])
	if target != "" {
		target = strings.TrimSpace(target)
	}
	name := strings.Join(args, " ")
	if _, ok := lookupHelp(name); !ok {
		// Fall back to the longest known prefix (for example
		// "help config provider add" -> "config provider").
		name = ""
		for i := len(args); i > 0; i-- {
			cand := strings.Join(args[:i], " ")
			if _, ok := lookupHelp(cand); ok {
				name = cand
				break
			}
		}
	}
	if name == "" {
		fmt.Fprintf(streams.Stderr, "we help: unknown command %q\n", args[0])
		return 2
	}
	printHelp(streams.Stdout, name, "full")
	return 0
}

// builtinApplets returns the currently registered built-in applets.
func builtinApplets() map[string]App {
	return map[string]App{
		"version":     versionApp{},
		"run":         runApp{},
		"config":      configApp{},
		"models":      modelsApp{},
		"permissions": permissionsApp{},
		"redaction":   redactionApp{},
		"tui":         tuiApp{},
		"session":     sessionApp{},
		"doctor":      doctorApp{},
		"mcp":         mcpApp{},
		"ext":         extApp{},
		"trust":       trustApp{},
		"auth":        authApp{},
	}
}

// versionApp prints the build version.
type versionApp struct{}

// Name implements App.
func (versionApp) Name() string { return "version" }

// Description implements App.
func (versionApp) Description() string { return "print version and build metadata" }

// Run implements App.
func (versionApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "version", args); handled {
		return code
	}
	if len(args) > 0 {
		fmt.Fprintf(streams.Stderr, "we version: unexpected argument %q\n", args[0])
		return 2
	}
	printVersion(streams.Stdout)
	return 0
}

// EOF: "cmd.go"
