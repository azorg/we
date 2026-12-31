// File: "main.go"

// Command indexmaps verifies or regenerates the static index maps
// (PACKAGES.txt, DOCS.txt, README.txt) of the workspace tree.
//
// In check mode (default) the maps are rendered in memory and compared
// with the files on disk; the volatile commit/build header line is
// ignored, so only real content drift fails and nothing is written.
// With -write the maps are regenerated in place.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/azorg/we/internal/idxmaps"
)

func main() {
	root := flag.String("root", ".", "repository root")
	write := flag.Bool("write", false, "regenerate the static maps")
	flag.Parse()
	if *write {
		if err := idxmaps.Write(*root); err != nil {
			fmt.Fprintf(os.Stderr, "indexmaps: %v\n", err)
			os.Exit(2)
		}
		fmt.Println("indexmaps: wrote doc/ai/index/{PACKAGES,DOCS,README}.txt")
		return
	}
	drift, err := idxmaps.Check(*root)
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

// EOF: "main.go"
