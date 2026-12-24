// File: "main.go"

// Command luadoc generates or checks both READMEs in one Lua directory.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/azorg/we/internal/luadoc"
)

func main() {
	check := flag.Bool("check", false, "compare both files without writing")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: luadoc [-check] DIR")
		os.Exit(2)
	}
	if err := luadoc.Generate(flag.Arg(0), *check); err != nil {
		fmt.Fprintln(os.Stderr, "luadoc:", err)
		os.Exit(1)
	}
}

// EOF: "main.go"
