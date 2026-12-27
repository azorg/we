// File: "shell_windows_test.go"

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/azorg/we/windows/internal/process"
)

// checkShell runs a fixed probe directly, never through the agent's bash tool.
func checkShell(t *testing.T, exe string, args []string, wantOut, wantErr string) {
	t.Helper()
	if !filepath.IsAbs(exe) {
		t.Fatalf("expected an absolute shell path: %q", exe)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = filepath.Join(t.TempDir(), "Рабочий каталог")
	if err := os.Mkdir(cmd.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(os.Environ(), "WE_SHELL_PROBE=two words")
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := process.Run(cmd)
	var exit *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() != 17 || stdout.String() != wantOut || stderr.String() != wantErr {
		t.Fatalf("shell probe: err=%v, context=%v, stdout=%q, stderr=%q", err, ctx.Err(), stdout.String(), stderr.String())
	}
}

func TestWindowsCommandInterpreter(t *testing.T) {
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	checkShell(t, exe, []string{"/d", "/c", "echo %WE_SHELL_PROBE%&1>&2 echo diagnostic&exit /b 17"}, "two words\r\n", "diagnostic\r\n")
}

func checkPowerShell(t *testing.T, exe, version string) {
	t.Helper()
	if os.Getenv("WE_TEST_NATIVE_POWERSHELL") != "1" {
		t.Skip("native PowerShell acceptance is disabled")
	}
	const probe = `$version = $PSVersionTable.PSVersion.Major.ToString()
if ($version -eq '5') { $version += '.' + $PSVersionTable.PSVersion.Minor }
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
[Console]::Out.Write(('{0}:{1}:{2}' -f $version,$env:WE_SHELL_PROBE,(Split-Path -Leaf $PWD.Path)))
[Console]::Error.Write('Ошибка')
exit 17`
	checkShell(t, exe, []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", probe}, version+":two words:Рабочий каталог", "Ошибка")
}

func TestWindowsNativePowerShell51(t *testing.T) {
	checkPowerShell(t, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "5.1")
}

func TestWindowsNativePowerShell7(t *testing.T) {
	checkPowerShell(t, filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "7", "pwsh.exe"), "7")
}

// EOF: "shell_windows_test.go"
