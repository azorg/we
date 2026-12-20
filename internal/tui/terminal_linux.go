//go:build linux

// File: "terminal_linux.go"

package tui

import (
	"bufio"
	"os"
	"time"

	"github.com/azorg/we/internal/cliui"
)

// IsTerminal reports whether f is connected to a terminal.
func IsTerminal(f *os.File) bool { return cliui.IsTerminal(f) }

// makeRaw switches f into raw mode and returns a restore function.
func makeRaw(f *os.File) (func(), error) { return cliui.MakeRaw(f) }

// readInputByte waits up to timeout for one input byte; ok=false means timeout.
func readInputByte(in *bufio.Reader, fd uintptr, timeout time.Duration) (byte, bool, error) {
	return cliui.ReadByteTimeout(in, fd, timeout)
}

// notifyResize delivers SIGWINCH notifications for terminal redraws.
func notifyResize() (<-chan os.Signal, func()) { return cliui.NotifyResize() }

// termSize returns terminal width/height with safe defaults.
func termSize(f *os.File) (int, int) { return cliui.TermSize(f) }

// EOF: "terminal_linux.go"
