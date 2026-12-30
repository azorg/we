// File: "main.go"

// Command we-minillm runs a compact local LLM (Qwen3-0.6B) on the CPU behind
// an OpenAI-compatible loopback HTTP API, and downloads the model weights.
package main

import (
	"os"

	minicli "github.com/azorg/we-minillm/internal/cli"
)

// buildVersion is set by the linker (see the Makefile).
var buildVersion = "dev"

func main() {
	os.Exit(minicli.Main(os.Args, minicli.IO{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}, buildVersion))
}

// EOF: "main.go"
