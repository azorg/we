// File: "resource_flags.go"

package cmd

import (
	"flag"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tui"
	"github.com/azorg/xlog"
)

// resourceFlags groups shared resource discovery/override CLI options for
// run and tui (SPEC-D section 2.2).
type resourceFlags struct {
	extensionPaths stringListFlag
	noExtensions   bool
	skillPaths     stringListFlag
	noSkills       bool
	promptPaths    stringListFlag
	noPrompts      bool
	themePaths     stringListFlag
	useTheme       string
	noThemes       bool
	verbose        bool
	offline        bool
	logFlags       *xlog.Flags
}

// bind registers the resource flags on fs.
func (r *resourceFlags) bind(fs *flag.FlagSet) {
	fs.Var(&r.extensionPaths, "extension", "load an extension directory or manifest (repeatable)")
	fs.Var(&r.extensionPaths, "e", "alias for --extension")
	fs.BoolVar(&r.noExtensions, "no-extensions", false, "disable extension discovery (explicit --extension paths still load)")
	fs.BoolVar(&r.noExtensions, "ne", false, "alias for --no-extensions")
	fs.Var(&r.skillPaths, "skill", "load a skill file or directory (repeatable)")
	fs.BoolVar(&r.noSkills, "no-skills", false, "disable skill discovery (explicit --skill paths still load)")
	fs.BoolVar(&r.noSkills, "ns", false, "alias for --no-skills")
	fs.Var(&r.promptPaths, "prompt-template", "load a prompt template file or directory (repeatable)")
	fs.BoolVar(&r.noPrompts, "no-prompt-templates", false, "disable prompt template discovery (explicit paths still load)")
	fs.BoolVar(&r.noPrompts, "np", false, "alias for --no-prompt-templates")
	fs.Var(&r.themePaths, "theme", "load a theme file or directory (repeatable; interactive TUI only)")
	fs.StringVar(&r.useTheme, "use-theme", "", "set the initial interactive theme (interactive TUI only)")
	fs.BoolVar(&r.noThemes, "no-themes", false, "disable user theme discovery (interactive TUI only; built-ins and explicit --theme paths still load)")
	fs.BoolVar(&r.verbose, "verbose", false, "force verbose startup diagnostics and debug logging")
	r.logFlags = xlog.FlagSet(fs)
	fs.BoolVar(&r.offline, "offline", false, "disable startup network operations (same as WE_OFFLINE=1)")
}

// offlineMode reports whether --offline or WE_OFFLINE is set.
func offlineMode() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WE_OFFLINE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// verboseMode reports whether --verbose or WE_VERBOSE is set.
func verboseMode() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WE_VERBOSE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// applyProcessFlags exports --offline/--verbose to the process environment so
// subcomponents (MCP startup, logging, nested helpers) observe the same mode.
// It returns a restore callback so the exported state does not outlive the
// command (BUG-0147).
func (r *resourceFlags) applyProcessFlags() func() {
	type saved struct {
		key string
		val string
		had bool
	}
	var restores []saved
	export := func(key, value string) {
		prev, had := os.LookupEnv(key)
		restores = append(restores, saved{key: key, val: prev, had: had})
		_ = os.Setenv(key, value)
	}
	if r.offline && !offlineMode() {
		export("WE_OFFLINE", "1")
	}
	if r.verbose && !verboseMode() {
		export("WE_VERBOSE", "1")
	}
	return func() {
		for i := len(restores) - 1; i >= 0; i-- {
			s := restores[i]
			if s.had {
				_ = os.Setenv(s.key, s.val)
				continue
			}
			_ = os.Unsetenv(s.key)
		}
	}
}

// applyConfigOffline exports config offline mode to the process environment
// for the duration of a run and returns a restore callback.
func applyConfigOffline(cfg config.Config) func() {
	if !cfg.Offline {
		return func() {}
	}
	const key = "WE_OFFLINE"
	prev, had := os.LookupEnv(key)
	_ = os.Setenv(key, "1")
	return func() {
		if had {
			_ = os.Setenv(key, prev)
			return
		}
		_ = os.Unsetenv(key)
	}
}

// printVerboseStartup emits a verbose startup diagnostic to stderr without
// leaking credentials or polluting stdout protocol streams.
func printVerboseStartup(streams IO, cmd, modelRef, workDir string, tools int) {
	if !verboseMode() {
		return
	}
	outWritef(streams.Stderr, "%s: verbose: model=%s workdir=%s tools=%d offline=%v\n", cmd, modelRef, workDir, tools, offlineMode())
}

// themeExists reports whether name resolves to a built-in theme, an explicit
// --theme path, or (unless --no-themes) a discovered user theme.
func (r *resourceFlags) themeExists(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, t := range tui.LoadThemePaths(r.themePaths...) {
		if t.Name == name {
			return true
		}
	}
	for _, b := range tui.BuiltinThemeNames {
		if b == name {
			return true
		}
	}
	if !r.noThemes && tui.IsKnownTheme(name) {
		return true
	}
	return false
}

// validate checks --use-theme against the available themes.
func (r *resourceFlags) validate(prog string, streams IO) bool {
	if r.logFlags != nil && r.logFlags.Level != "" && !validLogLevel(r.logFlags.Level) {
		outWritef(streams.Stderr, "%s: invalid --log-level %q\n", prog, r.logFlags.Level)
		return false
	}
	if strings.TrimSpace(r.useTheme) == "" {
		return true
	}
	if !r.themeExists(r.useTheme) {
		outWritef(streams.Stderr, "%s: unknown --use-theme %q\n", prog, r.useTheme)
		return false
	}
	return true
}

// EOF: "resource_flags.go"
