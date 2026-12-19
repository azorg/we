// File: "ext.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/ext"
)

type extApp struct{}

func (extApp) Name() string { return "ext" }
func (extApp) Description() string {
	return "scaffold, lint and list extensions (prompt/skill/lua/go/python/mcp)"
}

func extRoots(extra string) []string {
	var roots []string
	if strings.TrimSpace(extra) != "" {
		roots = append(roots, extra)
	} else {
		roots = append(roots, filepath.Join(config.DefaultDir(), "ext"))
		if wd, err := os.Getwd(); err == nil {
			roots = append(roots, filepath.Join(wd, ".we", "ext"))
		}
	}
	return roots
}

func (extApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "ext", args); handled {
		return code
	}
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we ext <new|lint|list|test> [options]")
		return 2
	}
	sub := args[0]
	switch sub {
	case "new":
		return runExtNew(streams, args[1:])
	case "lint":
		return runExtLint(streams, args[1:])
	case "list", "ls":
		return runExtList(streams, args[1:])
	case "test":
		return runExtLint(streams, append([]string{"--test"}, args[1:]...))
	case "pack", "install", "uninstall", "enable", "disable", "export", "import":
		fmt.Fprintf(streams.Stderr, "we ext %s: not implemented yet (planned in SPEC-D §5.7)\n", sub)
		return 1
	default:
		fmt.Fprintf(streams.Stderr, "we ext: unknown subcommand %q\n", sub)
		return 2
	}
}

func runExtNew(streams IO, args []string) int {
	fs := flag.NewFlagSet("ext new", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var runtime, dir string
	fs.StringVar(&runtime, "runtime", "prompt", "runtime: prompt|skill|lua|go|python|mcp")
	fs.StringVar(&dir, "dir", "", "extensions root directory (default ~/.we/ext)")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we ext new: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(streams.Stderr, "we ext new: extension name is required")
		return 2
	}
	base := dir
	if base == "" {
		base = filepath.Join(config.DefaultDir(), "ext")
	}
	path, err := ext.New(base, rest[0], runtime)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we ext new: %v\n", err)
		return 1
	}
	fmt.Fprintf(streams.Stdout, "extension created: %s\n", path)
	return 0
}

func runExtLint(streams IO, args []string) int {
	fs := flag.NewFlagSet("ext lint", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asJSON, test bool
	fs.BoolVar(&asJSON, "json", false, "print JSON diagnostics")
	fs.BoolVar(&test, "test", false, "also run basic entry checks (smoke)")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we ext lint: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(streams.Stderr, "we ext lint: path is required")
		return 2
	}
	dir := rest[0]
	m, ds, err := ext.Lint(dir)
	if err != nil {
		if asJSON {
			return writeJSON(streams, map[string]any{"ok": false, "path": dir, "error": err.Error()})
		}
		fmt.Fprintf(streams.Stderr, "we ext lint: %v\n", err)
		return 1
	}
	// Basic smoke checks: entry must be readable/non-empty.
	if test && len(ds) == 0 && strings.TrimSpace(m.Entry) != "" {
		entry := filepath.Join(dir, filepath.FromSlash(m.Entry))
		if info, err := os.Stat(entry); err == nil && info.Size() == 0 {
			ds = append(ds, ext.Diagnostic{Field: "entry", Message: "entry file is empty"})
		}
	}
	ok := len(ds) == 0
	if asJSON {
		payload := map[string]any{"ok": ok, "path": dir, "name": m.Name, "version": m.Version, "runtime": m.Runtime, "diagnostics": ds}
		code := writeJSON(streams, payload)
		if code != 0 {
			return code
		}
		if !ok {
			return 1
		}
		return 0
	}
	if ok {
		fmt.Fprintf(streams.Stdout, "ext ok: %s %s (%s)\n", m.Name, m.Version, m.Runtime)
		return 0
	}
	for _, d := range ds {
		if d.Field != "" {
			fmt.Fprintf(streams.Stderr, "%s: %s\n", d.Field, d.Message)
		} else {
			fmt.Fprintln(streams.Stderr, d.Message)
		}
	}
	return 1
}

func runExtList(streams IO, args []string) int {
	fs := flag.NewFlagSet("ext list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dir string
	var asJSON bool
	fs.StringVar(&dir, "dir", "", "extensions root directory")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we ext list: %v\n", err)
		return 2
	}
	items := ext.List(extRoots(dir)...)
	if asJSON {
		return writeJSON(streams, items)
	}
	if len(items) == 0 {
		fmt.Fprintln(streams.Stdout, "no extensions found")
		return 0
	}
	for _, it := range items {
		state := "ok"
		if !it.Valid {
			state = "invalid: " + it.ErrorText
		}
		fmt.Fprintf(streams.Stdout, "%s\t%s\t%s\t%s\t%s\n", it.Name, it.Version, it.Runtime, state, it.Path)
	}
	return 0
}

// EOF: "ext.go"
