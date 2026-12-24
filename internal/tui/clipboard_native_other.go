// File: "clipboard_native_other.go"

//go:build !linux && !windows

package tui

func nativeClipboard(clipboardPlatform) clipboardBackend { return nil }

// EOF: "clipboard_native_other.go"
