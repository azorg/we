//go:build !linux

// File: "terminal_other.go"

package cliui

import (
	"bufio"
	"errors"
	"os"
	"time"
)

// IsTerminal reports whether f is connected to a terminal (not implemented on
// this platform; line mode is used).
func IsTerminal(f *os.File) bool { return false }

// MakeRaw is a no-op on platforms without raw terminal support.
func MakeRaw(f *os.File) (func(), error) {
	return func() {}, nil
}

func disableEcho(f *os.File) (func(), error) {
	return nil, errors.New("cliui: terminal echo control is not supported on this platform")
}

// ReadByteTimeout reads one byte without timeout support on this platform.
func ReadByteTimeout(in *bufio.Reader, fd uintptr, timeout time.Duration) (byte, bool, error) {
	b, err := in.ReadByte()
	return b, err == nil, err
}

// NotifyResize is a no-op on platforms without SIGWINCH.
func NotifyResize() (<-chan os.Signal, func()) { return nil, func() {} }

// TermSize returns safe terminal defaults on this platform.
func TermSize(f *os.File) (int, int) { return DefaultTermCols, DefaultTermRows }

// EOF: "terminal_other.go"
