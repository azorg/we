// File: "atomic_windows.go"

//go:build windows

package config

import "os"

// preserveConfigOwner is a no-op on Windows.
func preserveConfigOwner(_ *os.File, _ string) {}

// syncConfigDir is a no-op on Windows.
func syncConfigDir(_ string) {}

// EOF: "atomic_windows.go"
