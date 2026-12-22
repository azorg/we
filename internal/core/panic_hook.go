// File: "panic_hook.go"

package core

import (
	"fmt"
	"os"
	"runtime/debug"
	"sync/atomic"
)

// panicHook is invoked before a recovered worker panic aborts the process;
// the TUI registers its terminal restore here.
var panicHook atomic.Pointer[func()]

// SetPanicHook registers f to run before a recovered panic in a background
// worker aborts the process (nil clears the hook). The TUI registers its
// terminal restore so a panic outside the event loop still returns the
// terminal to its original state.
func SetPanicHook(f func()) {
	if f == nil {
		panicHook.Store(nil)
		return
	}
	panicHook.Store(&f)
}

// GuardPanic restores registered process state (the TUI terminal modes) and
// aborts with the panic message, stack and exit status 2 when the current
// goroutine panics. A panic in a background goroutine skips the event loop's
// deferred teardown and would leave the terminal raw; defer GuardPanic in
// every background worker that can panic while the TUI owns the terminal.
func GuardPanic() {
	r := recover()
	if r == nil {
		return
	}
	if p := panicHook.Load(); p != nil {
		func() {
			defer func() { _ = recover() }()
			(*p)()
		}()
	}
	fmt.Fprintf(os.Stderr, "panic: %v\n%s", r, debug.Stack())
	os.Exit(2)
}

// EOF: "panic_hook.go"
