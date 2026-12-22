// File: "clipboard_native_linux.go"

package tui

func nativeClipboard(p clipboardPlatform) clipboardBackend {
	if p.GOOS != "linux" || p.env("TERMUX_VERSION") != "" {
		return nil
	}
	if w := waylandClipboard(p); w != nil {
		return w
	}
	return x11Clipboard(p)
}

// EOF: "clipboard_native_linux.go"
