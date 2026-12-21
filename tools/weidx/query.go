// File: "query.go"

package main

// Query commands: search, sym, refs, file, map, docs, stats, check.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// timeLayout is the index build timestamp format.
const timeLayout = "2006.01.02 15:04"

// modulePath is the we module path.
const modulePath = "github.com/azorg/we"

// cmdSearch searches declarations and documents by substring.
func cmdSearch(w io.Writer, idx *Index, query string) int {
	q := strings.ToLower(query)
	n := 0
	for _, d := range idx.Decls {
		if strings.Contains(strings.ToLower(d.Name), q) ||
			strings.Contains(strings.ToLower(d.Doc), q) {
			fmt.Fprintf(w, "%s:%d: %-6s %s%s%s\n", d.File, d.Line,
				d.Kind, recvPrefix(d.Recv), d.Name, docSuffix(d.Doc))
			n++
		}
	}
	for _, d := range idx.Docs {
		if strings.Contains(strings.ToLower(d.Path), q) ||
			strings.Contains(strings.ToLower(d.Title), q) {
			fmt.Fprintf(w, "%s: %d lines: %s\n", d.Path, d.Lines, d.Title)
			n++
		}
	}
	return n
}

// cmdSym prints declarations of a symbol (exact name or substring).
func cmdSym(w io.Writer, idx *Index, name string) int {
	n := 0
	exact := false
	for _, d := range idx.Decls {
		if d.Name == name {
			exact = true
		}
	}
	for _, d := range idx.Decls {
		if d.Name != name && (exact || !strings.Contains(d.Name, name)) {
			continue
		}
		fmt.Fprintf(w, "%s:%d: %-6s %s%s%s\n", d.File, d.Line, d.Kind,
			recvPrefix(d.Recv), d.Name, docSuffix(d.Doc))
		n++
	}
	return n
}

// cmdRefs searches all mentions of a name in indexed files.
func cmdRefs(w io.Writer, root string, idx *Index, name string) int {
	files := indexFiles(root, idx)
	n := 0
	for _, rel := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		data, err := readRegularFile(path, maxSourceBytes)
		if err != nil {
			continue
		}
		for i, line := range strings.Split(string(data), "\n") {
			if !strings.Contains(line, name) {
				continue
			}
			fmt.Fprintf(w, "%s:%d: %s\n", rel, i+1,
				redactLine(strings.TrimSpace(line)))
			n++
		}
	}
	return n
}

// cmdFile prints declarations and the document entry of a file.
func cmdFile(w io.Writer, idx *Index, filter string) int {
	n := 0
	for _, d := range idx.Decls {
		if !strings.Contains(d.File, filter) {
			continue
		}
		fmt.Fprintf(w, "%s:%d: %-6s %s%s%s\n", d.File, d.Line, d.Kind,
			recvPrefix(d.Recv), d.Name, docSuffix(d.Doc))
		n++
	}
	for _, d := range idx.Docs {
		if !strings.Contains(d.Path, filter) {
			continue
		}
		fmt.Fprintf(w, "%s: %d lines: %s\n", d.Path, d.Lines, d.Title)
		n++
	}
	return n
}

// cmdMap prints the package map (optionally filtered by substring).
func cmdMap(w io.Writer, idx *Index, filter string) int {
	n := 0
	for _, p := range idx.Pkgs {
		short := strings.TrimPrefix(p.Path, modulePath)
		short = strings.TrimPrefix(short, "/")
		if short == "" {
			short = "."
		}
		if filter != "" && !strings.Contains(short, filter) &&
			!strings.Contains(p.Path, filter) {
			continue
		}
		fmt.Fprintf(w, "%-40s files=%-3d tests=%-3d lines=%d\n",
			short, p.Files, p.Tests, p.Lines)
		n++
	}
	return n
}

// cmdDocs prints the document index.
func cmdDocs(w io.Writer, idx *Index, filter string) int {
	n := 0
	for _, d := range idx.Docs {
		if filter != "" && !strings.Contains(d.Path, filter) &&
			!strings.Contains(strings.ToLower(d.Title),
				strings.ToLower(filter)) {
			continue
		}
		fmt.Fprintf(w, "%-58s %6d  %s\n", d.Path, d.Lines, d.Title)
		n++
	}
	return n
}

// cmdStats prints the index state.
func cmdStats(w io.Writer, idx *Index) {
	path, _ := cachePath()
	fmt.Fprintf(w, "root:    %s\n", idx.Root)
	fmt.Fprintf(w, "commit:  %s\n", idx.Commit)
	fmt.Fprintf(w, "built:   %s\n", idx.Built.Format(timeLayout))
	fmt.Fprintf(w, "cache:   %s\n", path)
	fmt.Fprintf(w, "decls:   %d\n", len(idx.Decls))
	fmt.Fprintf(w, "docs:    %d\n", len(idx.Docs))
	fmt.Fprintf(w, "packages:%d\n", len(idx.Pkgs))
}

// cmdCheck reports whether the index exists and matches HEAD.
func cmdCheck(w io.Writer, root string) int {
	path, err := cachePath()
	if err != nil {
		fmt.Fprintf(w, "weidx: %v\n", err)
		return 2
	}
	if _, err := os.Stat(path); err != nil {
		fmt.Fprintf(w, "weidx: index missing: %s (run: go run ./tools/weidx index)\n",
			path)
		return 2
	}
	idx, err := loadIndex()
	if err != nil {
		fmt.Fprintf(w, "weidx: %v\n", err)
		return 1
	}
	if len(idx.Files) > 0 {
		cur, werr := collectFileMeta(root)
		if werr != nil {
			fmt.Fprintf(w, "weidx: walk: %v\n", werr)
			return 1
		}
		if !equalMeta(idx.Files, cur) {
			fmt.Fprintf(w, "weidx: index stale: indexed files changed (run: go run ./tools/weidx index)\n")
			return 1
		}
		fmt.Fprintf(w, "weidx: index ok (%d files)\n", len(idx.Files))
		return 0
	}
	cur := gitCommit(root)
	if cur != "" && idx.Commit != "" && idx.Commit != cur {
		fmt.Fprintf(w, "weidx: index stale: built at %s, HEAD %s\n",
			idx.Commit, cur)
		return 1
	}
	fmt.Fprintf(w, "weidx: index ok (%s)\n", idx.Commit)
	return 0
}

// equalMeta compares two file snapshots.
func equalMeta(a, b []FileMeta) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// indexFiles lists files for refs (sources and documents).
func indexFiles(root string, idx *Index) []string {
	seen := make(map[string]bool)
	for _, d := range idx.Decls {
		seen[d.File] = true
	}
	for _, d := range idx.Docs {
		seen[d.Path] = true
	}
	files := make([]string, 0, len(seen))
	for f := range seen {
		files = append(files, f)
	}
	sort.Strings(files)
	return files
}

// recvPrefix is the method receiver prefix for output.
func recvPrefix(recv string) string {
	if recv == "" {
		return ""
	}
	return "(" + recv + ")."
}

// docSuffix is a short doc comment for output.
func docSuffix(doc string) string {
	if doc == "" {
		return ""
	}
	if len(doc) > 70 {
		doc = doc[:70] + "..."
	}
	return "  // " + doc
}
