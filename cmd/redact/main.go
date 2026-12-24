// File: "main.go"

package main

import (
	"os"

	redactcli "github.com/azorg/we/redact/cli"
)

func main() {
	os.Exit(redactcli.Main(os.Args, redactcli.IO{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}))
}

// EOF: "main.go"
