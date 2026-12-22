// File: "resolve.go"

package mcp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// mcpServerDirName is the MCP server binary directory inside the agent
// directory (user: ~/.we/mcp) and inside the data directory (system install:
// share/we/mcp).
const mcpServerDirName = "mcp"

// ResolveCommand returns the executable path for a stdio MCP server command.
// A command containing a path separator is returned unchanged. A bare name is
// looked up in PATH first, then in the user MCP directory (<agent dir>/mcp)
// and in the system MCP directory (share/we/mcp next to the we executable,
// where `make install` places the external we-mcp-* servers); a name that is
// not found anywhere is returned unchanged so the start error reports the
// configured command.
func ResolveCommand(command string) string {
	name := strings.TrimSpace(command)
	if name == "" || strings.ContainsAny(name, `/\`) {
		return command
	}
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	for _, dir := range mcpServerDirs() {
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return candidate
		}
	}
	return command
}

// mcpServerDirs returns the directories searched for bare MCP server command
// names after PATH: the user directory (<agent dir>/mcp) and the system
// directory (share/we/mcp relative to the we executable).
func mcpServerDirs() []string {
	dirs := []string{filepath.Join(defaultAgentDir(), mcpServerDirName)}
	if exe, err := os.Executable(); err == nil && exe != "" {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "..", "share", "we", mcpServerDirName))
	}
	return dirs
}

// EOF: "resolve.go"
