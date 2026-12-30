// File: "terminal_other.go"

//go:build !linux

package cliui

import (
	"bufio"
	"errors"
	"os"
	"time"
)

// Console supplies terminal operations installed at startup by the executable.
type Console interface {
	Reader(*os.File) *bufio.Reader
	IsTerminal(*os.File) bool
	MakeRaw(*os.File) (func(), error)
	DisableEcho(*os.File) (func(), error)
	ReadByteTimeout(*bufio.Reader, uintptr, time.Duration) (byte, bool, error)
	NotifyResize() (<-chan os.Signal, func())
	TermSize(*os.File) (int, int)
}

var console Console

// InstallConsole connects the native console before CLI dispatch.
func InstallConsole(c Console) { console = c }

// ConsoleReader returns a reader for the raw input loop.
func ConsoleReader(f *os.File) *bufio.Reader {
	if console != nil {
		return console.Reader(f)
	}
	return bufio.NewReader(f)
}

// IsTerminal reports whether f is connected to a terminal.
func IsTerminal(f *os.File) bool { return console != nil && console.IsTerminal(f) }

// MakeRaw switches the console to raw input and returns a restore function.
func MakeRaw(f *os.File) (func(), error) {
	if console != nil {
		return console.MakeRaw(f)
	}
	return func() {}, nil
}

func disableEcho(f *os.File) (func(), error) {
	if console != nil {
		return console.DisableEcho(f)
	}
	return nil, errors.New("cliui: terminal echo control is not supported on this platform")
}

// MakeCbreak disables canonical input and echo while keeping signals enabled.
// Without a native console it reports unsupported input control.
func MakeCbreak(f *os.File) (func(), error) {
	if console != nil {
		return console.MakeRaw(f)
	}
	return nil, errors.New("cliui: terminal cbreak control is not supported on this platform")
}

// ReadByteTimeout reads a byte with a timeout when supported.
func ReadByteTimeout(in *bufio.Reader, fd uintptr, timeout time.Duration) (byte, bool, error) {
	if console != nil {
		return console.ReadByteTimeout(in, fd, timeout)
	}
	b, err := in.ReadByte()
	return b, err == nil, err
}

// NotifyResize subscribes to terminal size changes.
func NotifyResize() (<-chan os.Signal, func()) {
	if console != nil {
		return console.NotifyResize()
	}
	return nil, func() {}
}

// TermSize reports terminal dimensions or conservative defaults.
func TermSize(f *os.File) (int, int) {
	if console != nil {
		return console.TermSize(f)
	}
	return DefaultTermCols, DefaultTermRows
}

// EOF: "terminal_other.go"
