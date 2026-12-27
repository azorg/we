// File: "main_windows.go"

// Package main runs the shared We Extend CLI on Windows.
package main

import (
	"os"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/cmd"
	"github.com/azorg/we/windows/internal/terminal"
)

func main() {
	cliui.InstallConsole(terminal.New())
	os.Exit(cmd.Main(os.Args, cmd.IO{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}))
}

// EOF: "main_windows.go"
