// File: "resource_flags.go"

package cmd

import (
	"flag"
	"fmt"
	"strings"

	"github.com/azorg/we/internal/tui"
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
	fs.Var(&r.themePaths, "theme", "load a theme file or directory (repeatable)")
	fs.StringVar(&r.useTheme, "use-theme", "", "set the initial interactive theme for this run")
	fs.BoolVar(&r.noThemes, "no-themes", false, "disable user theme discovery (built-ins and explicit --theme paths still load)")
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
	if strings.TrimSpace(r.useTheme) == "" {
		return true
	}
	if !r.themeExists(r.useTheme) {
		fmt.Fprintf(streams.Stderr, "%s: unknown --use-theme %q\n", prog, r.useTheme)
		return false
	}
	return true
}

// EOF: "resource_flags.go"
