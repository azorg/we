//go:build !linux

// File: "terminal_other.go"

package tui

import "os"

// IsTerminal reports whether f is connected to a terminal (not implemented on
// this platform; line mode is used).
func IsTerminal(f *os.File) bool { return false }

func makeRaw(f *os.File) (func(), error) {
	return func() {}, nil
}

func termSize(f *os.File) (int, int) { return 80, 24 }

// EOF: "terminal_other.go"
