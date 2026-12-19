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
	"time"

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
	case "pack", "export":
		return runExtPack(streams, sub, args[1:])
	case "install", "import":
		return runExtInstall(streams, sub, args[1:])
	case "enable", "disable":
		return runExtToggle(streams, sub, args[1:])
	case "uninstall":
		return runExtUninstall(streams, args[1:])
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
		} else if strings.EqualFold(m.Runtime, "lua") {
			rt, lerr := ext.StartLua(dir, m, ext.LuaOptions{Timeout: 2 * time.Second})
			if lerr != nil {
				ds = append(ds, ext.Diagnostic{Field: "runtime", Message: lerr.Error()})
			} else {
				rt.Close()
			}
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
	state, _ := ext.LoadState(config.DefaultDir())
	if asJSON {
		return writeJSON(streams, items)
	}
	if len(items) == 0 {
		fmt.Fprintln(streams.Stdout, "no extensions found")
		return 0
	}
	for _, it := range items {
		status := "ok"
		if !it.Valid {
			status = "invalid: " + it.ErrorText
		}
		if en, ok := state.Extensions[it.Name]; ok && !en {
			status = "disabled"
		}
		fmt.Fprintf(streams.Stdout, "%s\t%s\t%s\t%s\t%s\n", it.Name, it.Version, it.Runtime, status, it.Path)
	}
	return 0
}

func runExtPack(streams IO, sub string, args []string) int {
	fs := flag.NewFlagSet("ext "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var out string
	fs.StringVar(&out, "out", "", "output .we-pack path")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintf(streams.Stderr, "we ext %s: path is required\n", sub)
		return 2
	}
	if out == "" && len(rest) > 1 {
		out = rest[1]
	}
	path, m, err := ext.Pack(rest[0], out)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 1
	}
	fmt.Fprintf(streams.Stdout, "extension packed: %s (%s %s)\n", path, m.Name, m.Version)
	return 0
}

func runExtInstall(streams IO, sub string, args []string) int {
	fs := flag.NewFlagSet("ext "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dir string
	var yes, overwrite bool
	fs.StringVar(&dir, "dir", "", "destination extensions root (default ~/.we/ext)")
	fs.BoolVar(&yes, "yes", false, "confirm install after reviewing permissions")
	fs.BoolVar(&overwrite, "overwrite", false, "overwrite an existing extension")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintf(streams.Stderr, "we ext %s: .we-pack path is required\n", sub)
		return 2
	}
	root := dir
	if root == "" {
		root = filepath.Join(config.DefaultDir(), "ext")
	}
	// Review first without extracting? Install requires --yes after review.
	if !yes {
		fmt.Fprintf(streams.Stderr, "we ext %s: review the package and pass --yes to install (no code is executed on install)\n", sub)
		return 2
	}
	info, m, err := ext.Install(rest[0], root, overwrite)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 1
	}
	fmt.Fprintf(streams.Stdout, "extension installed: %s %s (%s) -> %s\n", info.Name, info.Version, info.Runtime, info.Path)
	if len(m.Permissions) > 0 {
		fmt.Fprintf(streams.Stdout, "permissions declared: %d (review manifest)\n", len(m.Permissions))
	} else {
		fmt.Fprintln(streams.Stdout, "permissions: none declared (deny-by-default)")
	}
	return 0
}

func runExtToggle(streams IO, sub string, args []string) int {
	fs := flag.NewFlagSet("ext "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintf(streams.Stderr, "we ext %s: extension name is required\n", sub)
		return 2
	}
	name := strings.TrimSpace(rest[0])
	enable := sub == "enable"
	if err := ext.SetEnabled(config.DefaultDir(), name, enable); err != nil {
		fmt.Fprintf(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 1
	}
	if enable {
		fmt.Fprintf(streams.Stdout, "extension enabled: %s\n", name)
	} else {
		fmt.Fprintf(streams.Stdout, "extension disabled: %s\n", name)
	}
	return 0
}

func runExtUninstall(streams IO, args []string) int {
	fs := flag.NewFlagSet("ext uninstall", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dir string
	var yes bool
	fs.StringVar(&dir, "dir", "", "extensions root directory (default ~/.we/ext)")
	fs.BoolVar(&yes, "yes", false, "confirm removing the extension directory")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we ext uninstall: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(streams.Stderr, "we ext uninstall: extension name is required")
		return 2
	}
	name := strings.TrimSpace(rest[0])
	if !yes {
		fmt.Fprintln(streams.Stderr, "we ext uninstall: pass --yes to remove the installed extension directory")
		return 2
	}
	root := dir
	if root == "" {
		root = filepath.Join(config.DefaultDir(), "ext")
	}
	if err := ext.Uninstall(root, name); err != nil {
		fmt.Fprintf(streams.Stderr, "we ext uninstall: %v\n", err)
		return 1
	}
	// Drop any leftover enabled/disabled state for a removed extension.
	if st, err := ext.LoadState(config.DefaultDir()); err == nil {
		if _, ok := st.Extensions[name]; ok {
			delete(st.Extensions, name)
			_ = ext.SaveState(config.DefaultDir(), st)
		}
	}
	fmt.Fprintf(streams.Stdout, "extension uninstalled: %s\n", name)
	return 0
}

// EOF: "ext.go"
