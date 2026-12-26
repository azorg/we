// File: "cmd.go"

package cmd

import (
	"context"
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
	// Global flags may appear before the command or before the default
	// action (SPEC-D section 2.5): --agent-dir and --tui-mode.
	ctx := context.Background()
	var globalTUIArgs []string
	var globalResumeID string
	var interactive tuiApp
	for len(rest) > 0 {
		if matched, off, err := parseGlobalPrivGuard(rest[0]); matched {
			if err != nil {
				outWritef(streams.Stderr, "we: invalid value for --%s: expected a boolean\n", privGuardOffFlag)
				return 2
			}
			ctx = withPrivGuard(ctx, off)
			rest = rest[1:]
			continue
		}
		if rest[0] == "--resume" || strings.HasPrefix(rest[0], "--resume=") {
			var id string
			if rest[0] == "--resume" {
				if len(rest) < 2 {
					outWriteln(streams.Stderr, "we: --resume requires a session id")
					return 2
				}
				id = strings.TrimSpace(rest[1])
				rest = rest[2:]
			} else {
				id = strings.TrimSpace(strings.TrimPrefix(rest[0], "--resume="))
				rest = rest[1:]
			}
			if id == "" {
				outWriteln(streams.Stderr, "we: --resume requires a session id")
				return 2
			}
			globalResumeID = id
			continue
		}
		if rest[0] == "--workdir" || rest[0] == "-C" || strings.HasPrefix(rest[0], "--workdir=") {
			var dir string
			switch rest[0] {
			case "--workdir", "-C":
				if len(rest) < 2 {
					outWriteln(streams.Stderr, "we: --workdir requires a directory")
					return 2
				}
				dir = rest[1]
				rest = rest[2:]
			default:
				dir = strings.TrimPrefix(rest[0], "--workdir=")
				rest = rest[1:]
			}
			if strings.TrimSpace(dir) == "" {
				outWriteln(streams.Stderr, "we: --workdir requires a directory")
				return 2
			}
			logical, err := chdirWorkDir(dir)
			if err != nil {
				outWritef(streams.Stderr, "we: --workdir: %v\n", err)
				return 2
			}
			interactive.displayWorkDir = logical
			continue
		}
		if rest[0] == "--agent-dir" || strings.HasPrefix(rest[0], "--agent-dir=") {
			var dir string
			if rest[0] == "--agent-dir" {
				if len(rest) < 2 {
					outWriteln(streams.Stderr, "we: --agent-dir requires a directory")
					return 2
				}
				dir = rest[1]
				rest = rest[2:]
			} else {
				dir = strings.TrimPrefix(rest[0], "--agent-dir=")
				rest = rest[1:]
			}
			if strings.TrimSpace(dir) == "" {
				outWriteln(streams.Stderr, "we: --agent-dir requires a directory")
				return 2
			}
			if err := os.Setenv("WE_AGENT_DIR", dir); err != nil {
				outWritef(streams.Stderr, "we: set agent dir: %v\n", err)
				return 1
			}
			continue
		}
		if rest[0] == "--offline" {
			_ = os.Setenv("WE_OFFLINE", "1")
			rest = rest[1:]
			continue
		}
		if rest[0] == "--export" {
			return runExportCommand(context.Background(), streams, rest[1:])
		}
		if strings.HasPrefix(rest[0], "--export=") {
			args := append([]string{strings.TrimPrefix(rest[0], "--export=")}, rest[1:]...)
			return runExportCommand(context.Background(), streams, args)
		}
		if rest[0] == "--verbose" {
			_ = os.Setenv("WE_VERBOSE", "1")
			_ = os.Setenv("WE_LOG_LEVEL", "debug")
			rest = rest[1:]
			continue
		}
		if rest[0] == "--log-level" || strings.HasPrefix(rest[0], "--log-level=") {
			var level string
			if rest[0] == "--log-level" {
				if len(rest) < 2 {
					outWriteln(streams.Stderr, "we: --log-level requires debug, info, warn or error")
					return 2
				}
				level = rest[1]
				rest = rest[2:]
			} else {
				level = strings.TrimPrefix(rest[0], "--log-level=")
				rest = rest[1:]
			}
			if !validLogLevel(level) {
				outWritef(streams.Stderr, "we: invalid --log-level %q (debug|info|warn|error)\n", level)
				return 2
			}
			_ = os.Setenv("WE_LOG_LEVEL", normalizeLogLevel(level))
			continue
		}
		if rest[0] == "--tui-mode" || strings.HasPrefix(rest[0], "--tui-mode=") {
			var mode string
			if rest[0] == "--tui-mode" {
				if len(rest) < 2 {
					outWriteln(streams.Stderr, "we: --tui-mode requires fullscreen or regular")
					return 2
				}
				mode = rest[1]
				rest = rest[2:]
			} else {
				mode = strings.TrimPrefix(rest[0], "--tui-mode=")
				rest = rest[1:]
			}
			mode = strings.ToLower(strings.TrimSpace(mode))
			if mode != "fullscreen" && mode != "regular" {
				outWritef(streams.Stderr, "we: invalid --tui-mode %q (fullscreen|regular)\n", mode)
				return 2
			}
			globalTUIArgs = append(globalTUIArgs, "--tui-mode", mode)
			continue
		}
		break
	}
	if len(rest) == 0 {
		if globalResumeID != "" {
			tuiArgs := append([]string{}, globalTUIArgs...)
			tuiArgs = append(tuiArgs, "--session", globalResumeID)
			return interactive.Run(ctx, streams, tuiArgs)
		}
		if started, code := interactive.maybeStart(ctx, streams, globalTUIArgs); started {
			return code
		}
		printTopHelp(streams.Stdout, "full")
		return 0
	}

	first := rest[0]
	if globalResumeID != "" {
		switch first {
		case "run":
			return runApp{}.Run(ctx, streams, append([]string{"--session", globalResumeID}, rest[1:]...))
		case "tui":
			args := append([]string{}, globalTUIArgs...)
			args = append(args, "--session", globalResumeID)
			args = append(args, rest[1:]...)
			return interactive.Run(ctx, streams, args)
		case "-p", "--print":
			return runApp{}.Run(ctx, streams, append([]string{"--session", globalResumeID}, rest[1:]...))
		case "-h", "--h", "-help", "--help", "help", "-v", "--version", "version", "ls", "session":
			outWritef(streams.Stderr, "we: --resume cannot be combined with %s\n", first)
			return 2
		}
		if _, ok := builtinApplets()[first]; ok {
			outWritef(streams.Stderr, "we: --resume cannot be combined with %s\n", first)
			return 2
		}
		if hint, ok := legacyTopLevelHint(first); ok {
			outWritef(streams.Stderr, "we %s: command removed (ADR-0022); use: %s\n", first, hint)
			return 2
		}
		// Default action: one-shot prompt on the resumed session.
		return runApp{}.Run(ctx, streams, append([]string{"--session", globalResumeID}, rest...))
	}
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
		return runApp{}.Run(ctx, streams, rest[1:])
	}
	if handled, code := handleConfigFlags(streams, rest); handled {
		return code
	}

	apps := builtinApplets()
	if app, ok := apps[first]; ok {
		appArgs := rest[1:]
		if first == "tui" {
			app = interactive
			if len(globalTUIArgs) > 0 {
				appArgs = append(append([]string(nil), globalTUIArgs...), appArgs...)
			}
		}
		return app.Run(ctx, streams, appArgs)
	}
	if hint, ok := legacyTopLevelHint(first); ok {
		outWritef(streams.Stderr, "we %s: command removed (ADR-0022); use: %s\n", first, hint)
		return 2
	}

	// Default command: a first token that is not a registered command is a
	// prompt (or an option for the default run command), matching pi and
	// SPEC-D section 2.1. Arguments are passed through unchanged so that
	// leading run flags and "--" keep their flag-package semantics.
	return runApp{}.Run(ctx, streams, rest)
}

// printVersion writes the build metadata line.
func printVersion(w io.Writer) {
	outWritef(w, "we %s\n", version.BuildInfo())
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
	name := strings.Join(args, " ")
	if _, ok := lookupHelp(name); !ok {
		// Fall back to the longest known prefix (for example
		// "help config models add" -> "config models").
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
		outWritef(streams.Stderr, "we help: unknown command %q\n", args[0])
		return 2
	}
	printHelp(streams.Stdout, name, "full")
	return 0
}

// legacyTopLevelHint maps removed top-level commands to their canonical
// replacements; removed commands never execute. The per-file configuration
// commands (models, keys, mcp, permissions, trust, auth, redaction) are
// first-class commands since ADR-0034 and are not listed here.
func legacyTopLevelHint(name string) (string, bool) {
	switch name {
	case "perm":
		return "we permissions (in the TUI: /permissions)", true
	}
	return "", false
}

// builtinApplets returns the currently registered built-in applets.
func builtinApplets() map[string]App {
	applets := map[string]App{
		"version":   versionApp{},
		"run":       runApp{},
		"config":    configApp{},
		"tui":       tuiApp{},
		"session":   sessionApp{},
		"ls":        lsApp{},
		"doctor":    doctorApp{},
		"ext":       extApp{},
		"pack":      packApp{},
		"list":      listApp{},
		"install":   installApp{},
		"remove":    removeApp{},
		"uninstall": uninstallApp{},
		"update":    updateApp{},
		"audit":     auditApp{},
		"diag":      diagApp{},
		"snapshot":  snapshotApp{},
		"idx":       idxApp{},
		"handbook":  handbookApp{},
	}
	for name, app := range fileCommandApplets() {
		applets[name] = app
	}
	return applets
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
		outWritef(streams.Stderr, "we version: unexpected argument %q\n", args[0])
		return 2
	}
	printVersion(streams.Stdout)
	return 0
}

// EOF: "cmd.go"
