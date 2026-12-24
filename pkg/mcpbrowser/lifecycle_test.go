// File: "lifecycle_test.go"

package mcpbrowser

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

type lifecycleDriver struct {
	mcpTestDriver
	launch  func(string, int, bool) []string
	connect func(context.Context, int) (Session, error)
}

func (d lifecycleDriver) LaunchArgs(profile string, port int, headless bool) []string {
	return d.launch(profile, port, headless)
}

func (d lifecycleDriver) Connect(ctx context.Context, port int) (Session, error) {
	return d.connect(ctx, port)
}

func TestBrowserProcessFixture(t *testing.T) {
	if os.Getenv("WE_TEST_BROWSER_PROCESS") == "1" {
		// Stay alive through startup; the controller is responsible for reaping us.
		time.Sleep(30 * time.Second)
	}
}

func TestBrowserOwnedLifecycle(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_TEST_BROWSER_PROCESS", "1")
	profile := filepath.Join(t.TempDir(), "profile")
	first := Tab{Context: "first", URL: "about:blank", Active: true}
	second := Tab{Context: "second", URL: "about:blank", Active: true}
	session := &mcpTestSession{t: t, steps: []mcpTestStep{
		{method: "tabs", reply: []Tab{}},
		{method: "new", reply: first.Context},
		{method: "eval", args: []string{first.Context, "2 + 3"}, reply: "5"},
		{method: "tabs", reply: []Tab{first}}, {method: "version", reply: "Mock/2"},
		{method: "tabs", reply: []Tab{second}},
		{method: "tabs", reply: []Tab{}},
		{method: "close"},
	}}
	launches, connects, port := 0, 0, 0
	driver := lifecycleDriver{mcpTestDriver: mcpTestDriver{t: t}, connect: func(_ context.Context, gotPort int) (Session, error) {
		connects++
		if gotPort != port || launches != 1 {
			t.Fatalf("Connect(port=%d), want port %d after one launch, got %d launches", gotPort, port, launches)
		}
		return session, nil
	}, launch: func(gotProfile string, gotPort int, headless bool) []string {
		launches++
		if gotProfile != profile || gotPort < 1 || gotPort > 65535 || !headless {
			t.Fatalf("LaunchArgs = %q, %d, %t; want %q, valid port, true", gotProfile, gotPort, headless, profile)
		}
		port = gotPort
		return []string{"-test.run=^TestBrowserProcessFixture$"}
	}}
	b := NewBrowser(Config{Binary: " " + binary + " ", ProfileDir: profile, Headless: true}, driver)
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	})
	if launches != 0 || connects != 0 {
		t.Fatal("browser started before Ensure")
	}
	ctx := t.Context()
	for range 2 {
		if err := b.Ensure(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if launches != 1 || connects != 1 {
		t.Errorf("got %d launches and %d connects; want one of each", launches, connects)
	}
	info, err := os.Stat(profile)
	if err != nil || !info.IsDir() {
		t.Fatalf("profile directory was not created: %v, %v", info, err)
	}
	if got, err := b.Evaluate(ctx, "2 + 3"); err != nil || got != "5" {
		t.Errorf("Evaluate = %q, %v; want 5, nil", got, err)
	}
	wantStatus := Status{Headless: true, Port: port, ProfileDir: profile, Binary: binary,
		BrowserVersion: "Mock/2", ActiveContext: first.Context, Tabs: []Tab{first}}
	if got, err := b.Status(ctx); err != nil || !reflect.DeepEqual(got, wantStatus) {
		t.Errorf("Status = %+v, %v; want %+v, nil", got, err, wantStatus)
	}
	for _, want := range [][]Tab{{second}, {}} {
		got, err := b.Tabs(ctx)
		active := ""
		if len(want) != 0 {
			active = want[0].Context
		}
		if err != nil || !slices.Equal(got, want) || b.active != active {
			t.Errorf("Tabs = %+v, %v; active = %q; want %+v, nil, active %q", got, err, b.active, want, active)
		}
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if b.lifeCtx.Err() != context.Canceled || b.sess != nil || b.cmd != nil || b.procDone != nil || len(session.steps) != 0 {
		t.Error("Close did not complete the scripted session and clear process state")
	}
	if err := b.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	closed := "mock: browser is closed"
	if err := b.Ensure(ctx); err == nil || err.Error() != closed {
		t.Errorf("Ensure after Close = %v; want %q", err, closed)
	}
	if got, err := b.Status(ctx); !reflect.DeepEqual(got, Status{}) || err == nil || err.Error() != closed {
		t.Errorf("Status after Close = %+v, %v; want zero status and %q", got, err, closed)
	}
	if got, n, err := b.Screenshot(ctx, ""); got != "" || n != 0 || err == nil || err.Error() != closed {
		t.Errorf("Screenshot after Close = %q, %d, %v; want empty path, zero bytes and %q", got, n, err, closed)
	}
}

func TestBrowserLaunchConfigurationFailures(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, binary, profile, want string
		pathError                   bool
	}{
		{"missing binary", missing, dir, "mock: executable not found: " + missing, false},
		{"directory as binary", dir, dir, "mock: executable not found: " + dir, false},
		{"file as profile", file, file, "mock: create profile dir: ", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := NewBrowser(Config{Binary: tc.binary, ProfileDir: tc.profile}, mcpTestDriver{t: t})
			err := b.Ensure(t.Context())
			if tc.pathError {
				var pe *os.PathError
				if !errors.As(err, &pe) || pe.Path != tc.profile || pe.Op != "mkdir" || err.Error() != tc.want+pe.Error() {
					t.Errorf("Ensure = %v; want wrapped mkdir error for %q", err, tc.profile)
				}
			} else if err == nil || err.Error() != tc.want {
				t.Errorf("Ensure = %v; want %q", err, tc.want)
			}
			if b.sess != nil || b.cmd != nil || b.procDone != nil {
				t.Error("failed startup installed a session or process")
			}
			if err := b.Close(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestBrowserWaitBoundaries(t *testing.T) {
	b := NewBrowser(Config{}, mcpTestDriver{t: t})
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, tc := range []struct {
		ms       int
		selector string
		timeout  int
		want     string
	}{
		{0, " ", 0, "ms or selector is required"},
		{60001, "", 0, "ms must be between 1 and 60000"},
		{0, "#item", 99, "timeout_ms must be between 100 and 60000"},
		{0, "#item", 60001, "timeout_ms must be between 100 and 60000"},
	} {
		want := "mock: " + tc.want
		if err := b.Wait(t.Context(), tc.ms, tc.selector, tc.timeout); err == nil || err.Error() != want {
			t.Errorf("Wait(%d, %q, %d) = %v; want %q", tc.ms, tc.selector, tc.timeout, err, want)
		}
	}
	if err := b.Wait(t.Context(), 1, "", 0); err != nil {
		t.Errorf("1 ms wait: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := b.Wait(ctx, 60000, "", 0); err != context.Canceled {
		t.Errorf("canceled wait = %v; want context.Canceled", err)
	}
}

func TestBrowserEvaluateBoundaries(t *testing.T) {
	const ctxID = "fixture-tab"
	const expr = "document.title"
	prefix := strings.Repeat("a", maxEvalOutputBytes-1)
	session := &mcpTestSession{t: t, steps: []mcpTestStep{
		{method: "tabs", reply: []Tab{{Context: ctxID}}},
		{method: "eval", args: []string{ctxID, expr}, reply: `"` + prefix + `b"`},
		{method: "eval", args: []string{ctxID, expr}, reply: `"` + prefix + `é"`},
		{method: "close"},
	}}
	b := NewBrowser(Config{}, mcpTestDriver{t: t})
	b.installSessionLocked(session, 1234, true)
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
		if len(session.steps) != 0 {
			t.Errorf("%d pending session calls", len(session.steps))
		}
	})
	for _, tc := range []struct{ input, want, diagnostic string }{
		{" \t", "", "mock: expression is required"},
		{strings.Repeat("a", 1<<20+1), "", "mock: expression is too large (limit 1 MiB)"},
		{expr, prefix + "b", ""},
		{expr, prefix + "...[truncated]", ""},
	} {
		got, err := b.Evaluate(t.Context(), tc.input)
		if tc.diagnostic == "" {
			if err != nil || got != tc.want {
				t.Errorf("Evaluate returned %d bytes (equal=%t), %v; want %d exact bytes and nil error", len(got), got == tc.want, err, len(tc.want))
			}
		} else if got != "" || err == nil || err.Error() != tc.diagnostic {
			t.Errorf("Evaluate returned %d bytes and %v; want empty output and %q", len(got), err, tc.diagnostic)
		}
	}
}

func TestBrowserStartupOutputTail(t *testing.T) {
	for _, tc := range []struct {
		limit  int
		writes []string
		want   []string
	}{
		{5, []string{"abc", "defgh", "i"}, []string{"abc", "defgh", "efghi"}},
		{0, []string{strings.Repeat("a", 4096), "z"}, []string{strings.Repeat("a", 4096), strings.Repeat("a", 4095) + "z"}},
	} {
		t.Run(fmt.Sprint(tc.limit), func(t *testing.T) {
			tail := newTailBuffer(tc.limit)
			if got := tail.String(); got != "" {
				t.Errorf("initial tail = %q; want empty", got)
			}
			for i, input := range tc.writes {
				n, err := tail.Write([]byte(input))
				if n != len(input) || err != nil || tail.String() != tc.want[i] {
					t.Errorf("write %d returned %d, %v and produced an incorrect tail (got %d bytes, want %d)", i, n, err, len(tail.String()), len(tc.want[i]))
				}
			}
		})
	}
}

type failingMCPOutput struct {
	err error
	got string
}

func (w *failingMCPOutput) Write(p []byte) (int, error) {
	w.got += string(p)
	return 0, w.err
}

func TestServeMCPIOTermination(t *testing.T) {
	driver := mcpTestDriver{t: t}
	const ping = `{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n"
	const pong = `{"jsonrpc":"2.0","id":1,"result":{}}` + "\n"
	failure := errors.New("fixture I/O failure")
	t.Run("input failure", func(t *testing.T) {
		r, w := io.Pipe()
		if err := w.CloseWithError(failure); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		err := ServeMCP(t.Context(), Config{}, driver, "test", r, &out)
		if err != failure || out.Len() != 0 {
			t.Errorf("ServeMCP = %v, output %q; want input error and no output", err, out.String())
		}
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	t.Run("output failure", func(t *testing.T) {
		out := &failingMCPOutput{err: failure}
		err := ServeMCP(t.Context(), Config{}, driver, "test", strings.NewReader(ping+ping), out)
		if err != failure || out.got != pong {
			t.Errorf("ServeMCP = %v, output %q; want output error and exactly %q", err, out.got, pong)
		}
	})
	t.Run("cancellation unblocks input", func(t *testing.T) {
		r, w := io.Pipe()
		defer func() {
			if err := w.Close(); err != nil {
				t.Error(err)
			}
		}()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		var out strings.Builder
		done := make(chan error, 1)
		go func() {
			done <- ServeMCP(ctx, Config{}, mcpTestDriver{t: t}, "test", r, &out)
		}()
		select {
		case err := <-done:
			if err != nil || out.Len() != 0 {
				t.Errorf("ServeMCP = %v, output %q; want clean cancellation with no output", err, out.String())
			}
		case <-time.After(5 * time.Second):
			t.Fatal("cancellation did not unblock the MCP input")
		}
	})
}

func TestBrowserStartupCancellation(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_TEST_BROWSER_PROCESS", "1")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	attempts := 0
	driver := lifecycleDriver{mcpTestDriver: mcpTestDriver{t: t}, launch: func(string, int, bool) []string {
		return []string{"-test.run=^TestBrowserProcessFixture$"}
	}, connect: func(connectCtx context.Context, _ int) (Session, error) {
		attempts++
		if connectCtx.Err() != nil {
			t.Errorf("Connect received a canceled context: %v", connectCtx.Err())
		}
		cancel()
		return nil, errors.New("mock session not ready")
	}}
	b := NewBrowser(Config{Binary: binary, ProfileDir: t.TempDir()}, driver)
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := b.Ensure(ctx); err != context.Canceled || attempts != 1 {
		t.Errorf("Ensure = %v after %d connection attempts; want context.Canceled after one attempt", err, attempts)
	}
	if b.sess != nil || b.cmd != nil || b.procDone != nil {
		t.Error("canceled startup retained session or process state")
	}
}

// EOF: "lifecycle_test.go"
