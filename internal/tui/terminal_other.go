//go:build !linux

// File: "terminal_other.go"

package tui

import (
	"bufio"
	"os"
	"time"
)

// IsTerminal reports whether f is connected to a terminal (not implemented on
// this platform; line mode is used).
func IsTerminal(f *os.File) bool { return false }

func makeRaw(f *os.File) (func(), error) {
	return func() {}, nil
}

func termSize(f *os.File) (int, int) { return 80, 24 }

func readInputByte(in *bufio.Reader, fd uintptr, timeout time.Duration) (byte, bool, error) {
	b, err := in.ReadByte()
	return b, err == nil, err
}

func notifyResize() (<-chan os.Signal, func()) { return nil, func() {} }

// EOF: "terminal_other.go"
