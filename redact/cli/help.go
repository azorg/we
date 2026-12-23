// File: "help.go"

package redactcli

import (
	"fmt"
	"io"

	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/version"
)

// helpOption describes one option row in help output.
type helpOption struct {
	// Syntax is the flag spelling.
	Syntax string

	// Desc is the English description.
	Desc string
}

var commonHelpOptions = []helpOption{
	{"-h, --h", "show the short option list"},
	{"-help, --help", "show full help with description, environment, flags and examples"},
	{"-v, --version", "print version and build metadata"},
	{"-o, --output FILE", "write output to FILE ('-' = stdout; atomic 0600, symlinks refused)"},
	{"-d, --dictionary FILE", "reversible dictionary file (YAML primary, JSON fallback); required for mask/restore"},
	{"--dict-format yaml|json", "dictionary format (default: json for .json paths, otherwise yaml)"},
	{"--config FILE", "we-compatible configuration file (redaction section)"},
	{"--agent-dir DIR", "we agent settings directory (same as WE_AGENT_DIR; default ~/.we)"},
	{"-C, --workdir DIR", "change working directory before reading files and project config"},
	{"--strict", "restore only: unresolved placeholder tokens are an error (exit 2)"},
	{"--render", "enable Markdown rendering only when explicitly set (never automatic)"},
	{"--color WHEN", "render color: auto (default), always, never; requires --render"},
	{"--no-color", "alias for --color=never; requires --render"},
	{"-w, --width N", "render width in cells (default TTY width or 80; 0 = unbounded); requires --render"},
	{"--mermaid MODE", "Mermaid mode: off, final (default), streaming; requires --render"},
	{"--style STYLE", "mask style: surrogate (default) or placeholder"},
	{"--entities LIST", "comma-separated entity kinds to mask (empty = all defaults)"},
	{"--allow VALUE", "repeatable literal value to keep unmasked"},
	{"--tag VALUE=KIND", "repeatable literal value to mask with a custom kind tag"},
	{"--markers, --no-markers", "enable or disable inline masking markers and the inverse marker"},
	{"--marker-prefix STR", "opening inline marker prefix (overrides redaction.markers.prefix)"},
	{"--marker-close STR", "closing inline marker (overrides redaction.markers.close)"},
	{"--marker-escape STR", "marker escape sequence (overrides redaction.markers.escape)"},
	{"-log-level LEVEL", "xlog logger level (default info; e.g. debug, warn, error)"},
	{"-log-format FMT", "xlog format (default tint with ANSI colors off; json, logfmt)"},
	{"-log-pipe PIPE", "xlog output pipe: stderr (default), stdout, null"},
	{"-log-file FILE", "optional xlog log file path (with rotation support)"},
	{"-log-*", "any xlog logger flag (for example -log-color off, -log-time on)"},
	{"--", "end options; following arguments are file operands"},
}

var helpEnv = [][2]string{
	{"WE_AGENT_DIR", "agent settings directory (default ~/.we)"},
	{"WE_REDACT_CONFIG", "default redaction configuration file path"},
	{"WE_REDACT_DICTIONARY", "default dictionary file path"},
	{"NO_COLOR", "disable ANSI color in auto mode"},
	{"TERM", "dumb disables ANSI color in auto mode"},
	{"LOG_LEVEL", "xlog logger level (default info)"},
	{"LOG_PIPE", "xlog output pipe (default stderr)"},
	{"LOG_FILE", "optional xlog log file path"},
	{"LOG_FORMAT", "xlog format (default tint, colors off)"},
	{"LOG_COLOR", "xlog tint color on/off (default off)"},
}

var helpExamples = []string{
	"redact mask -d map.yaml document.md -o document.masked.md",
	"cat letter.txt | redact -d map.yaml > letter.masked.txt",
	"redact restore -d map.yaml --render answer.masked.md",
	"redact --render --color=auto --width=100 README.md",
	"redact mask --style placeholder -d map.yaml input.txt > masked.txt",
	"redact restore --strict -d map.yaml masked.txt",
	"redact -h",
	"redact --help",
}

const helpShortUsage = "redact [options] [--] [file...] | redact <mask|restore> [options] [file...]"

const helpLongUsage = "redact [MODE] [OPTIONS] [FILE...]"

const helpDescription = "redact is a local reversible text and Markdown redaction filter from the We Extend (we) distribution. It reads stdin or files, masks sensitive data with reversible substitutions (mask), restores original values from a saved dictionary (restore), and renders Markdown for UTF-8 terminals only when the separate --render option is given. It uses the same pkg/redact engine, templates, parameters and zero-config we-embedded library as we; redact mask is equivalent to we --redaction-policy mask. No network requests or telemetry are performed, and raw sensitive values are never written to stderr, logs or help."

// printHelp renders short or full help for an optional command name.
func printHelp(w io.Writer, command, mode string) {
	if mode == "short" {
		fmt.Fprintf(w, "redact %s\n\nUsage:\n  %s\n\nFlags:\n", version.BuildInfo(), helpShortUsage)
		for _, opt := range commonHelpOptions {
			fmt.Fprintf(w, "  %-28s %s\n", opt.Syntax, opt.Desc)
		}
		return
	}
	fmt.Fprintf(w, "redact %s\n\n", version.BuildInfo())
	for _, line := range markdown.Wrap(helpDescription, 100) {
		fmt.Fprintln(w, line)
	}
	fmt.Fprintf(w, "\nUsage:\n  %s\n", helpLongUsage)
	if command != "" {
		fmt.Fprintf(w, "  redact %s [options] [file...]\n", command)
	}
	fmt.Fprintln(w, "\nCommands:")
	for _, cmd := range [][2]string{
		{"mask", "forward transformation (default when no mode is given)"},
		{"restore", "inverse transformation using the dictionary"},
		{"help [COMMAND]", "show full help (or help for a command)"},
		{"version", "print version and build metadata"},
	} {
		fmt.Fprintf(w, "  %-14s %s\n", cmd[0], cmd[1])
	}
	fmt.Fprintln(w, "\nEnvironment:")
	for _, env := range helpEnv {
		fmt.Fprintf(w, "  %-20s %s\n", env[0], env[1])
	}
	fmt.Fprintln(w, "\nFlags:")
	for _, opt := range commonHelpOptions {
		fmt.Fprintf(w, "  %-28s %s\n", opt.Syntax, opt.Desc)
	}
	fmt.Fprintln(w, "\nExamples:")
	for _, ex := range helpExamples {
		for _, line := range markdown.Wrap(ex, 100) {
			fmt.Fprintf(w, "  %s\n", line)
		}
	}
	fmt.Fprintln(w, "\nRendering is opt-in: use --render; without it output is not rendered.")
}

// helpCommandKnown reports whether name is a documented help command.
func helpCommandKnown(name string) bool {
	switch name {
	case "", "mask", "restore", "help", "version":
		return true
	}
	return false
}

// EOF: "help.go"
