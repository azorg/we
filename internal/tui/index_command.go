// File: "index_command.go"

package tui

import "strings"

// indexSubcommands lists /idx subcommands mirrored from the we idx CLI applet.
var indexSubcommands = []string{
	"build", "check", "stats", "search", "sym", "refs", "file", "map", "docs", "export",
}

// indexSubcommandHints holds the short completion descriptions of /idx subcommands.
var indexSubcommandHints = map[string]string{
	"build":  "build the provider index",
	"check":  "check index freshness",
	"stats":  "show provider state and counters",
	"search": "search declarations and documents",
	"sym":    "find declarations by name",
	"refs":   "find literal references",
	"file":   "list records of one file",
	"map":    "show the package map",
	"docs":   "list indexed documents",
	"export": "print a JSON snapshot",
}

// handleIndexCommand runs one `we idx` subcommand through the CLI facade
// applet. The stdio MCP bridge stays CLI-only so the TUI is never blocked.
func (s *session) handleIndexCommand(args []string) string {
	if s == nil || s.opts.IndexOperation == nil {
		return "error: workspace index is not available in this session"
	}
	if len(args) == 0 {
		return "usage: /idx <" + strings.Join(indexSubcommands, "|") + "> [args]"
	}
	if strings.EqualFold(strings.TrimSpace(args[0]), "mcp") {
		return "error: /idx mcp is not available in the TUI; run `we idx mcp`"
	}
	out, err := s.opts.IndexOperation(args)
	if err != nil {
		return "error: " + err.Error()
	}
	return strings.TrimSpace(out)
}

// EOF: "index_command.go"
