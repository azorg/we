// File: "main_windows.go"

// Package main runs the shared We Extend CLI on Windows.
package main

import (
	"os"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/cmd"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/windows/internal/process"
	"github.com/azorg/we/windows/internal/terminal"
)

func installPlatform() {
	tools.InstallShellRunner(process.Run)
}

func main() {
	installPlatform()
	cliui.InstallConsole(terminal.New())
	os.Exit(cmd.Main(os.Args, cmd.IO{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}))
}

// EOF: "main_windows.go"
