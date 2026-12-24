// File: "lua_exec_other.go"

//go:build !linux

package ext

import "os/exec"

// Keep CommandContext's direct child cancellation on other platforms.
func configureLuaProcess(_ *exec.Cmd) {}

// EOF: "lua_exec_other.go"
