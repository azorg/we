// File: "cmd.go"

package cmd

import (
	"context"
	"flag"
	"io"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/version"
	"github.com/azorg/xlog"
)

// Main runs the we command dispatcher and returns a process exit code.
//
// args includes argv[0]. The dispatcher supports global --help/-h and
// --version/-v, plus the applets registered in builtinApplets. Unknown
// commands and flags return exit code 2 with a diagnostic on stderr.
func Main(args []string, streams IO) int {
	segments, ok := splitThenSegments(args)
	if !ok {
		outWriteln(streams.Stderr, "we: --then requires a command before and after it")
		return 2
	}
	if len(segments) == 1 {
		return mainOnce(segments[0], streams)
	}
	argv0 := "we"
	if len(args) > 0 && args[0] != "" {
		argv0 = args[0]
	}
	prefix := globalFlagPrefix(segments[0][1:])
	code := 0
	for i, segment := range segments {
		if i > 0 {
			full := make([]string, 0, 1+len(prefix)+len(segment))
			full = append(full, argv0)
			full = append(full, prefix...)
			full = append(full, segment...)
			segment = full
		}
		code = mainOnce(segment, streams)
		if code != 0 {
			return code
		}
	}
	return code
}

// splitThenSegments splits argv at the "-then"/"--then" separator, following
// the Go flag package contract where one and two leading dashes are
// equivalent. A "-then=value" form is not a separator; after "--" the token
// is an ordinary operand. The program name stays on the first segment; every
// other segment is a command invocation without one. Empty segments are a
// usage error.
func splitThenSegments(args []string) ([][]string, bool) {
	var segments [][]string
	current := make([]string, 0, len(args))
	endOptions := false
	for _, arg := range args {
		if !endOptions {
			if name, _, hasValue, ok := splitOption(arg); ok && name == "then" && !hasValue {
				if len(current) <= 1 {
					return nil, false
				}
				segments = append(segments, current)
				current = make([]string, 0, len(args))
				endOptions = false
				continue
			}
		}
		if arg == "--" {
			endOptions = true
		}
		current = append(current, arg)
	}
	if len(segments) == 0 {
		return [][]string{args}, true
	}
	if len(current) == 0 {
		return nil, false
	}
	segments = append(segments, current)
	return segments, true
}

// globalFlagPrefix returns leading global options that are repeated for every
// chained command: agent dir, working dir, offline/verbose/log flags, privacy
// guard and the TUI mode. Command options such as -p stop the scan.
func globalFlagPrefix(args []string) []string {
	var prefix []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || !strings.HasPrefix(arg, "-") || arg == "-" {
			break
		}
		name, _, hasValue, ok := splitOption(arg)
		if !ok {
			break
		}
		takesValue := false
		switch name {
		case "agent-dir", "workdir", "C", "tui-mode", "resume":
			takesValue = true
		case "offline", "verbose", privGuardOffFlag:
		case "log-level":
			takesValue = true
		default:
			if strings.HasPrefix(name, "log-") {
				takesValue = true
			} else {
				return prefix
			}
		}
		prefix = append(prefix, arg)
		if takesValue && !hasValue {
			if i+1 >= len(args) {
				break
			}
			i++
			prefix = append(prefix, args[i])
		}
	}
	return prefix
}

// mainOnce dispatches one CLI invocation without --then chaining.
func mainOnce(args []string, streams IO) int {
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
	logFS := flag.NewFlagSet("we", flag.ContinueOnError)
	logFS.SetOutput(io.Discard)
	globalLog := xlog.FlagSet(logFS)
	ctx = context.WithValue(ctx, logFlagsKey{}, globalLog)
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
		name, value, hasValue, isOption := splitOption(rest[0])
		if !isOption {
			break
		}
		switch {
		case name == "resume":
			var id string
			if hasValue {
				id = strings.TrimSpace(value)
				rest = rest[1:]
			} else {
				if len(rest) < 2 {
					outWriteln(streams.Stderr, "we: --resume requires a session id")
					return 2
				}
				id = strings.TrimSpace(rest[1])
				rest = rest[2:]
			}
			if id == "" {
				outWriteln(streams.Stderr, "we: --resume requires a session id")
				return 2
			}
			globalResumeID = id
			continue
		case name == "workdir" || name == "C":
			var dir string
			if hasValue {
				dir = value
				rest = rest[1:]
			} else {
				if len(rest) < 2 {
					outWriteln(streams.Stderr, "we: --workdir requires a directory")
					return 2
				}
				dir = rest[1]
				rest = rest[2:]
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
		case name == "agent-dir":
			var dir string
			if hasValue {
				dir = value
				rest = rest[1:]
			} else {
				if len(rest) < 2 {
					outWriteln(streams.Stderr, "we: --agent-dir requires a directory")
					return 2
				}
				dir = rest[1]
				rest = rest[2:]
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
		case name == "offline" && !hasValue:
			_ = os.Setenv("WE_OFFLINE", "1")
			rest = rest[1:]
			continue
		case name == "export":
			args := rest[1:]
			if hasValue {
				args = append([]string{value}, args...)
			}
			return runExportCommand(context.Background(), streams, args)
		case name == "verbose" && !hasValue:
			_ = os.Setenv("WE_VERBOSE", "1")
			rest = rest[1:]
			continue
		case logFS.Lookup(name) != nil:
			// Let flag parse only this option, leaving the command to the dispatcher.
			n := 1
			opt, boolean := logFS.Lookup(name).Value.(interface{ IsBoolFlag() bool })
			if !hasValue && (!boolean || !opt.IsBoolFlag()) && len(rest) > 1 {
				n++
			}
			if err := logFS.Parse(rest[:n]); err != nil {
				outWritef(streams.Stderr, "we: %v\n", err)
				return 2
			}
			if name == "log-level" {
				if !validLogLevel(globalLog.Level) {
					outWriteln(streams.Stderr, "we: invalid --log-level")
					return 2
				}
				// Preserve the global level inherited by child processes.
				_ = os.Setenv("WE_LOG_LEVEL", globalLog.Level)
			}
			rest = rest[n:]
			continue
		case name == "tui-mode":
			var mode string
			if hasValue {
				mode = value
				rest = rest[1:]
			} else {
				if len(rest) < 2 {
					outWriteln(streams.Stderr, "we: --tui-mode requires fullscreen or regular")
					return 2
				}
				mode = rest[1]
				rest = rest[2:]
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
		case "-p", "--print", "-print":
			return runApp{}.Run(ctx, streams, append([]string{"--session", globalResumeID}, rest[1:]...))
		case "-h", "--h", "-help", "--help", "help", "-v", "--version", "-version", "version", "ls", "session":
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
	case "-v", "--version", "-version":
		printVersion(streams.Stdout)
		return 0
	case "-p", "--print", "-print":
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
		if first != "run" && first != "tui" && (logFS.NFlag() > 0 || verboseMode() || os.Getenv("WE_LOG_LEVEL") != "" || os.Getenv("WE_LOG_FILE") != "" || os.Getenv("WE_LOG_FORMAT") != "") {
			_, restore, err := startCommandLog(ctx, config.Default(), streams, nil, nil)
			if err != nil {
				outWritef(streams.Stderr, "we: logging: %v\n", err)
				return 2
			}
			defer restore()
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
		"version":                versionApp{},
		"run":                    runApp{},
		"config":                 configApp{},
		"tui":                    tuiApp{},
		"session":                sessionApp{},
		"ls":                     lsApp{},
		"doctor":                 doctorApp{},
		"ext":                    extApp{},
		"pack":                   packApp{},
		"list":                   listApp{},
		"install":                installApp{},
		"remove":                 removeApp{},
		"uninstall":              uninstallApp{},
		"update":                 updateApp{},
		"audit":                  auditApp{},
		"diag":                   diagApp{},
		"snapshot":               snapshotApp{},
		"idx":                    idxApp{},
		"handbook":               handbookApp{},
		"init":                   initApp{},
		"voice":                  flatVoiceApp{name: "voice"},
		"voice-stop":             flatVoiceApp{name: "voice-stop"},
		"voice-level":            flatVoiceApp{name: "voice-level"},
		"voice-lang":             flatVoiceApp{name: "voice-lang"},
		"voice-model":            flatVoiceApp{name: "voice-model"},
		"voice-settings":         flatVoiceApp{name: "voice-settings"},
		"voice-shortcuts":        flatVoiceApp{name: "voice-shortcuts"},
		"voice-shortcuts-wizard": flatVoiceApp{name: "voice-shortcuts-wizard"},
		"say":                    flatVoiceApp{name: "say"},
		"say-test":               flatVoiceApp{name: "say-test"},
		"say-list":               flatVoiceApp{name: "say-list"},
		"say-select":             flatVoiceApp{name: "say-select"},
		"say-read":               flatVoiceApp{name: "say-read"},
		"say-lang":               flatVoiceApp{name: "say-lang"},
		"say-engine":             flatVoiceApp{name: "say-engine"},
		"say-player":             flatVoiceApp{name: "say-player"},
		"say-settings":           flatVoiceApp{name: "say-settings"},
		"say-stop":               flatVoiceApp{name: "say-stop"},
		"transcribe":             flatVoiceApp{name: "transcribe"},
		"minillm":                minillmApp{},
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
