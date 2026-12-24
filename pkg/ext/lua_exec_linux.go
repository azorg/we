// File: "lua_exec_linux.go"

package ext

import (
	"os"
	"os/exec"
	"syscall"
)

func configureLuaProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err == nil {
			return nil
		} else if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return cmd.Process.Kill()
	}
}

// EOF: "lua_exec_linux.go"
