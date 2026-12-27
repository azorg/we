//go:build !linux

// File: "terminal_other.go"

package tui

import (
	"bufio"
	"os"
	"time"

	"github.com/azorg/we/internal/cliui"
)

// Console event translation may turn query replies into ordinary keystrokes.
func supportsTerminalQueries() bool { return false }

func rawInputReader(f *os.File) *bufio.Reader { return cliui.ConsoleReader(f) }

// IsTerminal reports whether f is connected to a terminal.
func IsTerminal(f *os.File) bool { return cliui.IsTerminal(f) }

func makeRaw(f *os.File) (func(), error) { return cliui.MakeRaw(f) }

func termSize(f *os.File) (int, int) { return cliui.TermSize(f) }

func readInputByte(in *bufio.Reader, fd uintptr, timeout time.Duration) (byte, bool, error) {
	return cliui.ReadByteTimeout(in, fd, timeout)
}

func notifyResize() (<-chan os.Signal, func()) { return cliui.NotifyResize() }

// notifyTerminate is a no-op on platforms without POSIX signals.
func notifyTerminate() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	return ch, func() {}
}

// suspendProcess is a no-op on platforms without POSIX job control.
func suspendProcess() {}

// EOF: "terminal_other.go"
