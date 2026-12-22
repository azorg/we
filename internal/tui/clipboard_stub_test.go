// File: "clipboard_stub_test.go"

package tui

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// clipCall records one simulated clipboard utility invocation.
type clipCall struct {
	Argv  string
	Stdin string
	Max   int
}

// clipStub is a scripted clipboard subprocess runner: it records every call
// and answers through handle, which returns stdout and a success flag.
type clipStub struct {
	mu     sync.Mutex
	calls  []clipCall
	handle func(argv []string, stdin []byte, maxBytes int) (string, bool)
}

// run stands in for clipboardPlatform.Run.
func (s *clipStub) run(_ context.Context, argv []string, stdin []byte, _ time.Duration, maxBytes int) ([]byte, bool) {
	call := clipCall{Argv: strings.Join(argv, " "), Stdin: string(stdin), Max: maxBytes}
	s.mu.Lock()
	s.calls = append(s.calls, call)
	s.mu.Unlock()
	if s.handle == nil {
		return nil, false
	}
	out, ok := s.handle(argv, stdin, maxBytes)
	if !ok {
		return nil, false
	}
	return []byte(out), true
}

// argv returns every simulated command line in call order.
func (s *clipStub) argv() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.calls))
	for _, call := range s.calls {
		out = append(out, call.Argv)
	}
	return out
}

// called reports whether any simulated command line starts with prefix.
func (s *clipStub) called(prefix string) bool {
	for _, line := range s.argv() {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

// stdinFor returns the stdin of the first simulated command matching prefix.
func (s *clipStub) stdinFor(prefix string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, call := range s.calls {
		if strings.HasPrefix(call.Argv, prefix) {
			return call.Stdin, true
		}
	}
	return "", false
}

// clipPlatformWith returns a clipboardPlatform with a fixed environment and a
// scripted subprocess runner; the kernel release is a plain non-WSL Linux so
// only the environment marks WSL.
func clipPlatformWith(goos string, env map[string]string, tempDir string, stub *clipStub) clipboardPlatform {
	return clipboardPlatform{
		GOOS:   goos,
		Getenv: func(key string) string { return env[key] },
		TempDir: func() string {
			return tempDir
		},
		Run:         stub.run,
		ProcVersion: func() ([]byte, error) { return []byte("Linux version 6.8.0-generic"), nil },
	}
}

// clipPlatform returns a clipboardPlatform whose subprocess calls all fail.
func clipPlatform(goos string, env map[string]string, tempDir string) clipboardPlatform {
	return clipPlatformWith(goos, env, tempDir, &clipStub{})
}

// stubClipSession builds an editor session whose clipboard platform is the
// given stub, with an isolated temp dir for clipboard images.
func stubClipSession(t *testing.T, p clipboardPlatform) *session {
	t.Helper()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	s := editorTestSession()
	s.clipboard = p
	return s
}

// EOF: "clipboard_stub_test.go"
