// File: "cmd.go"

package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"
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

	name := "we"
	rest := args
	if len(args) > 0 && args[0] != "" {
		rest = args[1:]
	}
	if len(rest) == 0 {
		printUsage(streams.Stdout, name)
		return 0
	}
	if handled, code := handleConfigFlags(streams, rest); handled {
		return code
	}

	first := rest[0]
	switch first {
	case "-h", "--help":
		printUsage(streams.Stdout, name)
		return 0
	case "help":
		return runHelpApplet(streams, rest[1:])
	case "-v", "--version":
		printVersion(streams.Stdout)
		return 0
	case "-p", "--print":
		return runApp{}.Run(context.Background(), streams, rest[1:])
	}

	if strings.HasPrefix(first, "-") {
		fmt.Fprintf(streams.Stderr, "we: unknown option %q (try --help)\n", first)
		return 2
	}

	apps := builtinApplets()
	if app, ok := apps[first]; ok {
		ctx := context.Background()
		return app.Run(ctx, streams, rest[1:])
	}

	fmt.Fprintf(streams.Stderr, "we: unknown command %q (try --help)\n", first)
	return 2
}

// printUsage writes the top-level help text.
func printUsage(w io.Writer, name string) {
	fmt.Fprintf(w, "%s %s\n\n", name, version.BuildInfo())
	fmt.Fprintf(w, "Usage:\n  %s [--help|-h] [--version|-v] <command> [args...]\n\n", name)
	fmt.Fprintln(w, "Commands:")
	apps := builtinApplets()
	names := make([]string, 0, len(apps))
	for n := range apps {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(w, "  %-10s %s\n", n, apps[n].Description())
	}
	fmt.Fprintln(w, "  help       show this help")
}

// printVersion writes the build metadata line.
func printVersion(w io.Writer) {
	fmt.Fprintf(w, "we %s\n", version.BuildInfo())
}

// runHelpApplet handles "we help [args]".
func runHelpApplet(streams IO, args []string) int {
	if len(args) > 0 {
		fmt.Fprintf(streams.Stderr, "we help: unexpected argument %q\n", args[0])
		return 2
	}
	printUsage(streams.Stdout, "we")
	return 0
}

// builtinApplets returns the currently registered built-in applets.
func builtinApplets() map[string]App {
	return map[string]App{
		"version": versionApp{},
		"run":     runApp{},
		"config":  configApp{},
		"models":  modelsApp{},
		"auth":    authApp{},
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
	if len(args) > 0 {
		fmt.Fprintf(streams.Stderr, "we version: unexpected argument %q\n", args[0])
		return 2
	}
	printVersion(streams.Stdout)
	return 0
}

// EOF: "cmd.go"
