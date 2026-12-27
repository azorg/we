// File: "process.go"

package tools

import (
	"os/exec"
	"sync/atomic"
)

type shellRunFunc func(*exec.Cmd) error

var platformShell atomic.Pointer[shellRunFunc]

func shellRunner(cmd *exec.Cmd) error {
	if run := platformShell.Load(); run != nil {
		return (*run)(cmd)
	}
	configureProcessGroup(cmd)
	cmd.Cancel = func() error { return killProcessGroup(cmd) }
	return cmd.Run()
}

// InstallShellRunner binds a native process supervisor once before CLI dispatch.
func InstallShellRunner(run func(*exec.Cmd) error) {
	fn := shellRunFunc(run)
	if run == nil || !platformShell.CompareAndSwap(nil, &fn) {
		panic("tools: invalid or duplicate shell runner")
	}
}

// EOF: "process.go"
