// File: "wsl.go"

package config

import (
	"os"
	"regexp"
)

// wslRelease matches the kernel release of a WSL guest (pi's /proc/version
// fallback when the WSL environment markers are unset).
var wslRelease = regexp.MustCompile(`(?i)microsoft|wsl`)

// readProcVersion reads the kernel release used for WSL detection.
func readProcVersion() ([]byte, error) {
	return os.ReadFile("/proc/version")
}

// IsWSL reports whether the process runs inside Windows Subsystem for Linux.
// The WSL environment markers are only set in shells started through wsl.exe;
// systemd services and other launchers lack them, so the kernel release is
// the fallback (same rule as pi's isWSL()).
func IsWSL(goos string, getenv func(string) string, procVersion func() ([]byte, error)) bool {
	if goos != "linux" {
		return false
	}
	if getenv("WSL_DISTRO_NAME") != "" || getenv("WSL_INTEROP") != "" || getenv("WSLENV") != "" {
		return true
	}
	if procVersion == nil {
		procVersion = readProcVersion
	}
	release, err := procVersion()
	if err != nil {
		return false
	}
	return wslRelease.Match(release)
}

// UseWindowsKeybindings reports whether the Windows default key bindings
// apply: native Windows or WSL (pi useWindowsKeybindings()).
func UseWindowsKeybindings(goos string, getenv func(string) string, procVersion func() ([]byte, error)) bool {
	return goos == "windows" || IsWSL(goos, getenv, procVersion)
}

// EOF: "wsl.go"
