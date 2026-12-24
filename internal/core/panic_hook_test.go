// File: "panic_hook_test.go"

package core

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGuardPanicRestoresBeforeExit runs the guard in a child process: the
// worker panics on another goroutine, the registered hook must run (restoring
// the terminal in the TUI) and the process must exit with status 2 and the
// panic message/stack on stderr.
func TestGuardPanicRestoresBeforeExit(t *testing.T) {
	if os.Getenv("WE_PANIC_HOOK_HELPER") == "1" {
		marker := os.Getenv("WE_PANIC_HOOK_MARKER")
		SetPanicHook(func() {
			_ = os.WriteFile(marker, []byte("restored"), 0o600)
		})
		go func() {
			defer GuardPanic()
			panic("worker boom")
		}()
		select {}
	}
	marker := filepath.Join(t.TempDir(), "restored")
	cmd := exec.Command(os.Args[0], "-test.run=TestGuardPanicRestoresBeforeExit")
	cmd.Env = append(os.Environ(), "WE_PANIC_HOOK_HELPER=1", "WE_PANIC_HOOK_MARKER="+marker)
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
		t.Fatalf("helper exit = %v, want exit status 2; output:\n%s", err, out)
	}
	if !strings.Contains(string(out), "panic: worker boom") || !strings.Contains(string(out), "goroutine ") {
		t.Fatalf("panic message/stack missing in output:\n%s", out)
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("panic hook did not run: %v", err)
	}
	if string(data) != "restored" {
		t.Fatalf("marker = %q, want restored", data)
	}
}

// TestGuardPanicWithoutHookStillExits checks that a panic without a
// registered hook (CLI mode) aborts with the panic message and status 2.
func TestGuardPanicWithoutHookStillExits(t *testing.T) {
	if os.Getenv("WE_PANIC_NO_HOOK_HELPER") == "1" {
		SetPanicHook(nil)
		go func() {
			defer GuardPanic()
			panic("no hook boom")
		}()
		select {}
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestGuardPanicWithoutHookStillExits")
	cmd.Env = append(os.Environ(), "WE_PANIC_NO_HOOK_HELPER=1")
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
		t.Fatalf("helper exit = %v, want exit status 2; output:\n%s", err, out)
	}
	if !strings.Contains(string(out), "panic: no hook boom") {
		t.Fatalf("panic message missing in output:\n%s", out)
	}
}

// TestGuardPanicNoPanicReturns checks the normal path: GuardPanic is a no-op
// when the goroutine does not panic.
func TestGuardPanicNoPanicReturns(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer GuardPanic()
	}()
	<-done
}

// TestSetPanicHookClearsWithNil checks that a nil hook removes the previous
// hook so later panics do not invoke it.
func TestSetPanicHookClearsWithNil(t *testing.T) {
	called := false
	SetPanicHook(func() { called = true })
	SetPanicHook(nil)
	if p := panicHook.Load(); p != nil {
		t.Fatal("panic hook still set after SetPanicHook(nil)")
	}
	if called {
		t.Fatal("hook ran without a panic")
	}
}

// EOF: "panic_hook_test.go"
