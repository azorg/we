// File: "main.go"

package main

import (
	"os"

	"github.com/azorg/we/internal/cmd"
)

func main() {
	os.Exit(cmd.Main(os.Args, cmd.IO{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}))
}

// EOF: "main.go"
