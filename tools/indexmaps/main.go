// File: "main.go"

// Command indexmaps verifies that the static index maps in doc/ai/index
// (PACKAGES.txt, DOCS.txt, README.txt) match the workspace tree.
//
// The maps are rendered in memory from a fresh index build and compared
// with the files on disk; the volatile commit/build header line is
// ignored, so only real content drift fails. Nothing is written: refresh
// the maps with `make index`.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/azorg/we/internal/ext-idx"
	"github.com/azorg/we/internal/idx"
)

func init() {
	idx.SetSourceAnalyzer(idxlua.NewBuiltin())
}

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	drift, err := check(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "indexmaps-check: %v\n", err)
		os.Exit(2)
	}
	for _, d := range drift {
		fmt.Println(d)
	}
	if len(drift) > 0 {
		fmt.Fprintf(os.Stderr, "indexmaps-check: %d map file(s) out of date (run: make index)\n", len(drift))
		os.Exit(1)
	}
	fmt.Println("indexmaps-check: ok (static maps match the tree)")
}

// check builds the workspace index and returns the drifted map files.
func check(root string) ([]string, error) {
	ind, err := idx.Build(root)
	if err != nil {
		return nil, err
	}
	return idx.CheckMaps(ind.Root, ind)
}

// EOF: "main.go"
