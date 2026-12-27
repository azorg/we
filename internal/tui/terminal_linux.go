//go:build linux

// File: "terminal_linux.go"

package tui

import (
	"bufio"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/azorg/we/internal/cliui"
)

func supportsTerminalQueries() bool { return true }

func rawInputReader(f *os.File) *bufio.Reader { return bufio.NewReader(f) }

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

// notifyTerminate delivers termination signals so the TUI restores the
// terminal: SIGTERM/SIGHUP/SIGINT/SIGQUIT. In raw mode Ctrl+C arrives as a
// byte, so SIGINT/SIGQUIT come from an external kill or the process group;
// without a handler the process would die with the terminal left raw.
func notifyTerminate() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT)
	return ch, func() { signal.Stop(ch) }
}

// suspendProcess stops the current process until it is continued (SIGCONT).
func suspendProcess() {
	_ = syscall.Kill(os.Getpid(), syscall.SIGTSTP)
}

// EOF: "terminal_linux.go"
