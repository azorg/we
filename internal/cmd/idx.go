// File: "idx.go"

package cmd

import (
	"context"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/ext-idx"
	"github.com/azorg/we/internal/idx"
	"github.com/azorg/we/version"
)

func init() {
	idx.SetSourceAnalyzer(idxlua.NewBuiltin())
}

// idxApp implements `we idx` (workspace index build and queries).
type idxApp struct{}

// Name implements App.
func (idxApp) Name() string { return "idx" }

// Description implements App.
func (idxApp) Description() string {
	return "build and query the workspace index (search, sym, refs, file, map, docs, mcp)"
}

// idxUsage is the short usage line for the idx command.
const idxUsage = "usage: we idx <build|check|stats|search|sym|refs|file|map|docs|export|mcp> [options]"

// idxRoot resolves the workspace root from an explicit flag or cwd.
func idxRoot(flagValue string) string {
	if strings.TrimSpace(flagValue) != "" {
		return flagValue
	}
	if root, err := idx.FindRoot(""); err == nil {
		return root
	}
	wd, _ := os.Getwd()
	return wd
}

// Run implements App.
func (idxApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "idx", args); handled {
		return code
	}
	if len(args) == 0 {
		outWriteln(streams.Stderr, idxUsage)
		return 2
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch sub {
	case "build", "index", "reindex":
		return runIdxBuild(streams, rest)
	case "check":
		return runIdxCheck(streams, rest)
	case "stats":
		return runIdxStats(streams, rest)
	case "search":
		return runIdxQuery(streams, "search", rest)
	case "sym", "symbol":
		return runIdxQuery(streams, "sym", rest)
	case "refs":
		return runIdxQuery(streams, "refs", rest)
	case "file":
		return runIdxQuery(streams, "file", rest)
	case "map":
		return runIdxQuery(streams, "map", rest)
	case "docs":
		return runIdxQuery(streams, "docs", rest)
	case "export":
		return runIdxExport(ctx, streams, rest)
	case "mcp":
		return runIdxMCP(ctx, streams, rest)
	default:
		outWritef(streams.Stderr, "we idx: unknown subcommand %q\n", args[0])
		outWriteln(streams.Stderr, idxUsage)
		return 2
	}
}

// runIdxBuild rebuilds the index cache and optionally the static maps.
func runIdxBuild(streams IO, args []string) int {
	fs := flag.NewFlagSet("idx build", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var root string
	var asJSON, writeMaps bool
	fs.StringVar(&root, "root", "", "workspace root directory")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	fs.BoolVar(&writeMaps, "maps", false, "regenerate static index maps")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we idx build: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		outWritef(streams.Stderr, "we idx build: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	resolved := idxRoot(root)
	ind, err := idx.Build(resolved)
	if err != nil {
		outWritef(streams.Stderr, "we idx build: %v\n", err)
		return 1
	}
	if writeMaps {
		if err := idx.WriteMaps(ind.Root, ind); err != nil {
			outWritef(streams.Stderr, "we idx build: maps: %v\n", err)
			return 1
		}
	}
	cache, _ := idx.CachePath(ind.Root)
	if asJSON {
		rep := struct {
			Root          string `json:"root"`
			Cache         string `json:"cache"`
			SchemaVersion int    `json:"schema-version"`
			Files         int    `json:"files"`
			Decls         int    `json:"decls"`
			Docs          int    `json:"docs"`
			Packages      int    `json:"packages"`
			Maps          bool   `json:"maps,omitempty"`
		}{
			Root: ind.Root, Cache: cache, SchemaVersion: ind.SchemaVersion,
			Files: len(ind.Files), Decls: len(ind.Decls), Docs: len(ind.Docs),
			Packages: len(ind.Pkgs), Maps: writeMaps,
		}
		return writeJSON(streams, rep)
	}
	outWritef(streams.Stdout, ">>> idx: %d files, %d decls, %d docs, %d packages\n",
		len(ind.Files), len(ind.Decls), len(ind.Docs), len(ind.Pkgs))
	outWritef(streams.Stdout, ">>> cache: %s\n", cache)
	if writeMaps {
		outWritef(streams.Stdout, ">>> maps: %s\n",
			filepath.Join(ind.Root, "doc", "ai", "index"))
	}
	return 0
}

// runIdxCheck reports whether the cache is present and fresh.
func runIdxCheck(streams IO, args []string) int {
	fs := flag.NewFlagSet("idx check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var root string
	var asJSON bool
	fs.StringVar(&root, "root", "", "workspace root directory")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we idx check: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		outWritef(streams.Stderr, "we idx check: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	fresh, msg, err := idx.Check(idxRoot(root))
	if err != nil {
		outWritef(streams.Stderr, "we idx check: %v\n", err)
		return 1
	}
	if asJSON {
		code := writeJSON(streams, map[string]any{"fresh": fresh, "message": msg})
		if code != 0 {
			return code
		}
		if !fresh {
			return 1
		}
		return 0
	}
	outWriteln(streams.Stdout, msg)
	if !fresh {
		return 1
	}
	return 0
}

// runIdxStats prints the cache state without rebuilding it.
func runIdxStats(streams IO, args []string) int {
	fs := flag.NewFlagSet("idx stats", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var root string
	var asJSON bool
	fs.StringVar(&root, "root", "", "workspace root directory")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we idx stats: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		outWritef(streams.Stderr, "we idx stats: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	resolved := idxRoot(root)
	st := idx.Stats(resolved)
	if st.State == "fresh" {
		if ind, lerr := idx.Load(resolved); lerr == nil {
			for _, f := range ind.Files {
				if f.Partial {
					outWritef(streams.Stderr, "we idx stats: %v\n", idx.ErrPartial)
					return 1
				}
			}
		}
	}
	if asJSON {
		if code := writeJSON(streams, st); code != 0 {
			return code
		}
	} else {
		outWriteln(streams.Stdout, st.Text())
	}
	if st.State == "missing" || st.State == "error" {
		return 1
	}
	return 0
}

// runIdxQuery executes one query subcommand.
func runIdxQuery(streams IO, action string, args []string) int {
	fs := flag.NewFlagSet("idx "+action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var root string
	var asJSON bool
	var limit int
	fs.StringVar(&root, "root", "", "workspace root directory")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	fs.IntVar(&limit, "limit", idx.DefaultLimit, "maximum number of hits")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we idx %s: %v\n", action, err)
		return 2
	}
	query := strings.Join(fs.Args(), " ")
	if strings.TrimSpace(query) == "" && (action == "search" || action == "sym" || action == "refs" || action == "file") {
		outWritef(streams.Stderr, "we idx %s: query is required\n", action)
		return 2
	}
	if limit <= 0 {
		limit = idx.DefaultLimit
	}
	resp, err := idx.Run(idxRoot(root), action, query, limit)
	if err != nil {
		outWritef(streams.Stderr, "we idx %s: %v\n", action, err)
		return 1
	}
	if asJSON {
		if code := writeJSON(streams, resp); code != 0 {
			return code
		}
		if resp.Count == 0 && resp.Stats == nil {
			return 1
		}
		return 0
	}
	outWriteln(streams.Stdout, resp.Text())
	if resp.Count == 0 && resp.Stats == nil {
		return 1
	}
	return 0
}

// runIdxExport writes the v2-compatible snapshot JSON to stdout atomically.
func runIdxExport(ctx context.Context, streams IO, args []string) int {
	fs := flag.NewFlagSet("idx export", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var root string
	fs.StringVar(&root, "root", "", "workspace root directory")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we idx export: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		outWritef(streams.Stderr, "we idx export: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	data, err := idx.ExportJSONContext(ctx, idxRoot(root))
	if err != nil {
		outWritef(streams.Stderr, "we idx export: %v\n", err)
		return 1
	}
	data = append(data, '\n')
	if _, err := streams.Stdout.Write(data); err != nil {
		outWritef(streams.Stderr, "we idx export: %v\n", err)
		return 1
	}
	return 0
}

// runIdxMCP runs the stdio JSON-RPC 2.0 MCP bridge for other agents.
func runIdxMCP(ctx context.Context, streams IO, args []string) int {
	fs := flag.NewFlagSet("idx mcp", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var root string
	fs.StringVar(&root, "root", "", "workspace root directory")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we idx mcp: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		outWritef(streams.Stderr, "we idx mcp: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	resolved := idxRoot(root)
	if err := idx.ServeMCP(ctx, resolved, version.BuildInfo(), streams.Stdin, streams.Stdout); err != nil {
		outWritef(streams.Stderr, "we idx mcp: %v\n", err)
		return 1
	}
	return 0
}

// EOF: "idx.go"
