// File: "idx.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/idxmaps"
	"github.com/azorg/we/internal/idxsvc"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/version"
)

// idxApp implements `we idx` through the index facade and extension providers.
type idxApp struct{}

// Name implements App.
func (idxApp) Name() string { return "idx" }

// Description implements App.
func (idxApp) Description() string {
	return "build and query the workspace index (search, sym, refs, file, map, docs, mcp)"
}

// idxUsage is the short usage line for the idx command.
const idxUsage = "usage: we idx <build|check|stats|search|sym|refs|file|map|docs|export|mcp> [options]"

// idxRoot resolves the workspace root from an explicit flag or the nearest
// repository marker starting at cwd.
func idxRoot(flagValue string) string {
	if root := strings.TrimSpace(flagValue); root != "" {
		return root
	}
	return idxFindRoot("")
}

// idxFindRoot walks up from start (cwd when empty) for .git or go.mod and
// falls back to cwd when no marker is found.
func idxFindRoot(start string) string {
	if strings.TrimSpace(start) == "" {
		if wd, err := os.Getwd(); err == nil {
			start = wd
		}
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		dir = start
	}
	for probe := dir; probe != ""; {
		if _, err := os.Stat(filepath.Join(probe, ".git")); err == nil {
			return probe
		}
		if _, err := os.Stat(filepath.Join(probe, "go.mod")); err == nil {
			return probe
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return dir
}

// idxLoadFacade loads the enabled extensions for root and returns the index
// provider registry backed by them. The caller must run cleanup and print
// warnings to stderr. No provider scan, model call or cache access happens
// here.
func idxLoadFacade(root string) (reg *idxsvc.Registry, cleanup func(), warnings []string, err error) {
	trusted := projectTrusted(root)
	timeout := DefaultExtensionTimeout
	host := newExtHost(root, trusted, timeout, nil)
	res, lerr := registerExtensionToolsFullHost(tools.NewRegistry(), root, trusted, nil, false, timeout, host)
	if lerr != nil {
		return nil, func() {}, nil, lerr
	}
	cleanup = func() {}
	if res != nil {
		if res.cleanup != nil {
			cleanup = res.cleanup
		}
		warnings = append(warnings, res.warnings...)
		if res.indexRegistry != nil {
			reg = res.indexRegistry
		}
	}
	if reg == nil {
		reg = host.IndexRegistry()
	}
	if reg != nil {
		reg.SetRoot(root)
	}
	return reg, cleanup, warnings, nil
}

// idxCommonFlags are the options shared by every idx subcommand.
type idxCommonFlags struct {
	root     string
	asJSON   bool
	limit    int
	language string
	provider string
	path     string
	maps     bool
}

// addIdxFlags registers the common idx options on fs.
func addIdxFlags(fs *flag.FlagSet, f *idxCommonFlags, withMaps bool) {
	fs.StringVar(&f.root, "root", "", "workspace root directory (default: nearest go.mod/.git or cwd)")
	fs.BoolVar(&f.asJSON, "json", false, "print JSON")
	fs.IntVar(&f.limit, "limit", idxsvc.DefaultLimit, "maximum number of hits (max 500)")
	fs.StringVar(&f.language, "language", "", "restrict to providers declaring this language")
	fs.StringVar(&f.provider, "provider", "", "restrict to one provider id")
	fs.StringVar(&f.path, "path", "", "restrict to providers owning this path extension")
	if withMaps {
		fs.BoolVar(&f.maps, "maps", false, "with build: regenerate static index maps")
	}
}

// parseInterspersedIdx parses the subcommand flags and rejects a negative
// limit as a usage error.
func parseInterspersedIdx(streams IO, fs *flag.FlagSet, args []string, f *idxCommonFlags, action string) bool {
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we idx %s: %v\n", action, err)
		return false
	}
	if f.limit < 0 {
		outWritef(streams.Stderr, "we idx %s: limit must not be negative\n", action)
		return false
	}
	return true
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
	action := ""
	switch sub {
	case "build", "index", "reindex":
		action = "build"
	case "check":
		action = "check"
	case "stats":
		action = "stats"
	case "search":
		action = "search"
	case "sym", "symbol":
		action = "sym"
	case "refs":
		action = "refs"
	case "file":
		action = "file"
	case "map":
		action = "map"
	case "docs":
		action = "docs"
	case "export":
		action = "export"
	case "mcp":
		return runIdxMCP(ctx, streams, rest)
	default:
		outWritef(streams.Stderr, "we idx: unknown subcommand %q\n", args[0])
		outWriteln(streams.Stderr, idxUsage)
		return 2
	}
	return runIdxAction(ctx, streams, action, rest)
}

// runIdxAction parses the common flags of one subcommand and executes the
// facade action.
func runIdxAction(ctx context.Context, streams IO, action string, args []string) int {
	fs := flag.NewFlagSet("idx "+action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var f idxCommonFlags
	addIdxFlags(fs, &f, action == "build")
	if !parseInterspersedIdx(streams, fs, args, &f, action) {
		return 2
	}
	query := strings.Join(fs.Args(), " ")
	switch action {
	case "build", "check", "stats", "export":
		if fs.NArg() > 0 {
			outWritef(streams.Stderr, "we idx %s: unexpected argument %q\n", action, fs.Arg(0))
			return 2
		}
	case "search", "sym", "refs":
		if strings.TrimSpace(query) == "" {
			outWritef(streams.Stderr, "we idx %s: query is required\n", action)
			return 2
		}
	case "file":
		if strings.TrimSpace(query) == "" {
			outWriteln(streams.Stderr, "we idx file: path is required")
			return 2
		}
		f.path = strings.TrimSpace(query)
	}
	root := idxRoot(f.root)
	reg, cleanup, warnings, err := idxLoadFacade(root)
	if cleanup != nil {
		defer cleanup()
	}
	for _, w := range warnings {
		outWritef(streams.Stderr, "warning: %s\n", w)
	}
	if err != nil {
		outWritef(streams.Stderr, "we idx %s: %v\n", action, err)
		return 1
	}
	if reg == nil || !reg.HasActive() {
		outWritef(streams.Stderr, "we idx: %s\n", idxsvc.NoProviderDiagnostic)
		return 1
	}
	req := idxsvc.Request{
		Action:   action,
		Query:    query,
		Path:     strings.TrimSpace(f.path),
		Language: strings.TrimSpace(f.language),
		Provider: strings.TrimSpace(f.provider),
		Limit:    f.limit,
	}
	res, runErr := reg.Run(ctx, req)
	if runErr != nil {
		outWritef(streams.Stderr, "we idx %s: %v\n", action, runErr)
		return 1
	}
	if action == "build" && f.maps {
		if merr := idxmaps.Write(root); merr != nil {
			outWritef(streams.Stderr, "we idx build: maps: %v\n", merr)
			return 1
		}
	}
	if err := writeIdxResult(streams, action, f.asJSON, res, f.maps, root); err != nil {
		outWritef(streams.Stderr, "we idx %s: %v\n", action, err)
		return 1
	}
	switch action {
	case "check":
		if idxResultStale(res) {
			return 1
		}
	case "search", "sym", "refs", "file", "map", "docs":
		if len(res.Records) == 0 {
			return 1
		}
	}
	return 0
}

// idxResultStale reports whether a check result is stale or incomplete.
func idxResultStale(res idxsvc.Result) bool {
	var summary idxsvc.BuildSummary
	if len(res.JSON) > 0 && json.Unmarshal(res.JSON, &summary) == nil {
		return summary.Stale
	}
	for _, st := range res.Providers {
		if st.Status != idxsvc.StatusComplete || st.State != "fresh" {
			return true
		}
	}
	return false
}

// writeIdxResult prints a facade result as text or JSON.
func writeIdxResult(streams IO, action string, asJSON bool, res idxsvc.Result, maps bool, root string) error {
	if asJSON {
		data := res.JSON
		if len(data) == 0 {
			var err error
			data, err = json.Marshal(res)
			if err != nil {
				return err
			}
		}
		_, err := streams.Stdout.Write(append(data, '\n'))
		return err
	}
	if res.Text != "" {
		if _, err := io.WriteString(streams.Stdout, res.Text+"\n"); err != nil {
			return err
		}
	}
	if action == "build" && maps {
		outWritef(streams.Stdout, "maps: %s\n", filepath.Join(root, "doc", "ai", "index"))
	}
	return nil
}

// runIdxMCP runs the stdio JSON-RPC 2.0 MCP bridge for other agents. The
// bridge starts even without an active index provider; tool calls then fail
// with the explicit no-provider diagnostic.
func runIdxMCP(ctx context.Context, streams IO, args []string) int {
	fs := flag.NewFlagSet("idx mcp", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var f idxCommonFlags
	addIdxFlags(fs, &f, false)
	if !parseInterspersedIdx(streams, fs, args, &f, "mcp") {
		return 2
	}
	if fs.NArg() > 0 {
		outWritef(streams.Stderr, "we idx mcp: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	root := idxRoot(f.root)
	reg, cleanup, warnings, err := idxLoadFacade(root)
	if cleanup != nil {
		defer cleanup()
	}
	for _, w := range warnings {
		outWritef(streams.Stderr, "warning: %s\n", w)
	}
	if err != nil {
		outWritef(streams.Stderr, "we idx mcp: %v\n", err)
		return 1
	}
	if err := idxsvc.ServeMCP(ctx, reg, version.BuildInfo(), streams.Stdin, streams.Stdout); err != nil {
		outWritef(streams.Stderr, "we idx mcp: %v\n", err)
		return 1
	}
	return 0
}

// runTUIIndexOperation runs one `we idx` subcommand for the TUI through the
// same CLI applet and facade. A non-zero exit is returned as an error with
// the captured diagnostic; help requests return their printed text.
func runTUIIndexOperation(ctx context.Context, args []string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var out, errOut bytes.Buffer
	streams := IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut}
	code := idxApp{}.Run(ctx, streams, args)
	if code != 0 {
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		if msg == "" {
			msg = fmt.Sprintf("idx failed (exit %d)", code)
		}
		return "", errors.New(msg)
	}
	return strings.TrimSpace(out.String()), nil
}

// EOF: "idx.go"
