// File: "sandbox.go"

package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
)

var (
	sandboxOnce   sync.Once
	sandboxPath   string
	sandboxUsable bool
)

// SandboxKind reports the active OS sandbox backend ("linux-bwrap" or "none").
func SandboxKind() string {
	initSandbox()
	if sandboxUsable {
		return "linux-bwrap"
	}
	return "none"
}

func initSandbox() {
	sandboxOnce.Do(func() {
		if runtime.GOOS != "linux" {
			return
		}
		path := "/usr/bin/bwrap"
		if info, err := os.Stat(path); err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			return
		}
		// Probe that bubblewrap can actually create namespaces on this host.
		cmd := exec.CommandContext(context.Background(), path, "--unshare-all", "--ro-bind", "/", "/",
			"--dev", "/dev", "--proc", "/proc", "--tmpfs", "/tmp", "--", "/bin/true")
		if err := cmd.Run(); err != nil {
			return
		}
		sandboxPath = path
		sandboxUsable = true
	})
}

// sandboxedCommand returns the command/args wrapped in bubblewrap for strict
// policies. Approved and full-access calls run without the wrapper so an
// explicit user approval can grant outside/network/destructive operations.
func sandboxedCommand(workDir, command string, pol Policy) (string, []string) {
	if runtime.GOOS != "linux" || pol.allOtherChecksOff() ||
		(pol.AllowOutsideWorkspace && pol.AllowDestructive && pol.AllowNetwork) {
		return "bash", []string{"-lc", command}
	}
	initSandbox()
	if !sandboxUsable {
		return "bash", []string{"-lc", command}
	}
	absWork, err := filepath.Abs(workDir)
	if err != nil {
		absWork = workDir
	}
	canon := canonicalPath(absWork)
	bwrapArgs := []string{
		"--unshare-all", "--die-with-parent",
		"--ro-bind", "/", "/",
		"--dev", "/dev",
		"--proc", "/proc",
		"--tmpfs", "/tmp",
		"--bind", canon, canon,
		"--chdir", canon,
		"--dir", "/tmp/we-home",
		"--setenv", "HOME", "/tmp/we-home",
		"--setenv", "TMPDIR", "/tmp",
		"--setenv", "GOCACHE", "/tmp/we-gocache",
		"--setenv", "GOTMPDIR", "/tmp",
	}
	// Mask sensitive host directories so shell commands cannot read credentials
	// even though the root filesystem is read-only.
	masked := map[string]bool{}
	addTmpfs := func(path string) {
		path = sandboxMaskPath(path)
		if masked[path] {
			return
		}
		masked[path] = true
		bwrapArgs = append(bwrapArgs, "--tmpfs", path)
	}
	for _, p := range []string{".ssh", ".aws", ".gnupg", ".kube", ".we", ".config/gcloud"} {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			mask := filepath.Join(home, p)
			if info, err := os.Stat(mask); err == nil && info.IsDir() {
				addTmpfs(mask)
			}
		}
	}
	if agentDir := os.Getenv("WE_AGENT_DIR"); agentDir != "" {
		// #nosec G703 -- WE_AGENT_DIR is an explicit environment configuration path
		if info, err := os.Stat(agentDir); err == nil && info.IsDir() {
			addTmpfs(agentDir)
		}
	}
	if pol.AllowNetwork {
		// Network namespace remains unshared unless explicitly allowed.
		bwrapArgs = append([]string{"--share-net"}, bwrapArgs...)
	}
	bwrapArgs = append(bwrapArgs, "--", "bash", "-lc", command)
	return sandboxPath, bwrapArgs
}

// sandboxMaskPath resolves symlinks so bwrap can mount a tmpfs over a path:
// bubblewrap rejects a symlink as a mount destination.
func sandboxMaskPath(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return path
	}
	return resolved
}

// EOF: "sandbox.go"
