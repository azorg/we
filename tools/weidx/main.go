// File: "main.go"

package main

// Entry point for weidx: command parsing and output.

import (
	"fmt"
	"os"
	"strings"
)

// usage prints short help.
func usage() {
	fmt.Print(`weidx - code and documentation index of we

Usage:
  weidx [index]            build the index and doc/ai/index/*.txt
  weidx reindex            same (explicit)
  weidx search <text>      search declarations and documents
  weidx sym <name>         declarations of a symbol
  weidx refs <name>        all mentions (code and documents)
  weidx file <path>        declarations/document of one file
  weidx map [filter]       package map
  weidx docs [filter]      document index
  weidx stats              index state
  weidx check              exit 1 when the index is stale/missing

Index: ${XDG_CACHE_HOME:-~/.cache}/we-idx/index.json (mode 0600, outside git).
`)
}

func main() {
	os.Exit(run(os.Args[1:]))
}

// run executes a command and returns an exit code.
func run(args []string) int {
	cmd := "index"
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}

	switch cmd {
	case "-h", "--help", "help":
		usage()
		return 0
	}

	root, err := findRoot()
	if err != nil {
		fmt.Fprintf(os.Stderr, "weidx: %v\n", err)
		return 2
	}

	switch cmd {
	case "index", "reindex":
		idx, err := buildIndex(root)
		if err != nil {
			fmt.Fprintf(os.Stderr, "weidx: build: %v\n", err)
			return 1
		}
		path, err := saveIndex(idx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "weidx: save: %v\n", err)
			return 1
		}
		if err := writeIndexDocs(root, idx); err != nil {
			fmt.Fprintf(os.Stderr, "weidx: docs: %v\n", err)
			return 1
		}
		fmt.Printf(">>> index: %d decls, %d docs, %d packages\n",
			len(idx.Decls), len(idx.Docs), len(idx.Pkgs))
		fmt.Printf(">>> cache: %s\n", path)
		return 0
	case "check":
		return cmdCheck(os.Stdout, root)
	case "stats":
		idx, err := loadIndex()
		if err != nil {
			fmt.Fprintf(os.Stderr, "weidx: %v\n", err)
			return 1
		}
		cmdStats(os.Stdout, idx)
		return 0
	}

	idx, err := loadIndex()
	if err != nil {
		fmt.Fprintf(os.Stderr, "weidx: %v\n", err)
		return 1
	}

	arg := strings.Join(args, " ")
	var n int
	switch cmd {
	case "search":
		n = cmdSearch(os.Stdout, idx, arg)
	case "sym":
		n = cmdSym(os.Stdout, idx, arg)
	case "refs":
		n = cmdRefs(os.Stdout, root, idx, arg)
	case "file":
		n = cmdFile(os.Stdout, idx, arg)
	case "map":
		n = cmdMap(os.Stdout, idx, arg)
	case "docs":
		n = cmdDocs(os.Stdout, idx, arg)
	default:
		fmt.Fprintf(os.Stderr, "weidx: unknown command %q\n", cmd)
		return 2
	}
	if n == 0 {
		return 1 // nothing found: like grep
	}
	return 0
}
