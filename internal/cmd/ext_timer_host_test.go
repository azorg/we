// File: "ext_timer_host_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/trust"
)

const productionTimerLua = `
local timer = we.session.timer
local fired = 0
local tag = ""
local marker = function()
  fired = fired + 1
  tag = ctx.session_id
  we.fs.write("timer-fired", tag)
end
local function schedule(ms)
  local id, err = timer.after(ms, marker)
  return id and "accepted" or err.code
end
on("session_start", function()
  we.fs.write("timer-start", schedule(100))
  assert(schedule(60000) == "accepted" or ctx.session_id == "")
end)
on("session_shutdown", function()
  we.fs.write("timer-stop", schedule(100))
end)
registerCommand{name="timer-arm", handler=function(args) return schedule(tonumber((args.args or {})[1]) or 100) end}
registerCommand{name="timer-count", handler=function() return "fired=" .. fired .. ":" .. tag end}
`

func writeProductionTimerExtension(t *testing.T, dir, script string) string {
	t.Helper()
	path := filepath.Join(dir, "timers")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"manifest.yaml": "name: timers\nversion: 1.0.0\napi_version: '1'\nruntime: lua\nentry: main.lua\ndescription: Timer fixture\npermissions: {session-timers: true, fs: true}\nprovides:\n  hooks: [session_start, session_shutdown]\n",
		"main.lua":      script,
	} {
		if err := os.WriteFile(filepath.Join(path, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func timerGrantFixture(t *testing.T, script string) (string, string, *perm.Service) {
	t.Helper()
	home, ws := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WE_SESSION_DIR", filepath.Join(home, "sessions"))
	t.Chdir(ws)
	path := writeProductionTimerExtension(t, filepath.Join(home, "ext"), script)
	svc, err := perm.NewService(home, ws)
	if err != nil {
		t.Fatal(err)
	}
	return home, path, svc
}

func grantTimer(t *testing.T, svc *perm.Service, resource string) perm.Rule {
	t.Helper()
	rule, err := svc.Grant(perm.Project, sessionTimerCapability, resource, perm.Allow)
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

func waitTimerFile(ctx context.Context, path string) (string, error) {
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		// #nosec G304 -- test-owned marker path
		b, err := os.ReadFile(path)
		if err == nil && len(b) != 0 {
			return string(b), nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-tick.C:
		}
	}
}

func TestProductionTimersCLIRPC(t *testing.T) {
	for _, mode := range []string{"text", "json", "rpc"} {
		t.Run(mode, func(t *testing.T) {
			_, path, svc := timerGrantFixture(t, productionTimerLua)
			grantTimer(t, svc, path)
			sessionID := "timer-session-" + mode
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				got, err := waitTimerFile(ctx, filepath.Join(svc.Workspace, "timer-fired"))
				if err != nil || got != sessionID {
					t.Errorf("provider barrier did not see timer: %q %v", got, err)
				}
				w.Header().Set("Content-Type", "application/json")
				if _, err := io.WriteString(w, `{"role":"assistant","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}`); err != nil {
					t.Errorf("provider response: %v", err)
				}
			}))
			defer srv.Close()
			var stdout, stderr bytes.Buffer
			args := []string{"--mode", mode, "--approve", "--provider", "anthropic-messages", "--model", "m1", "--api-key", "test", "--base-url", srv.URL, "--session-id", sessionID}
			streams := IO{Stdout: &stdout, Stderr: &stderr}
			var stdin *io.PipeWriter
			fileSeen := make(chan error, 1)
			if mode == "rpc" {
				reader, writer := io.Pipe()
				defer func() { _ = reader.Close() }()
				defer func() { _ = writer.Close() }()
				streams.Stdin, stdin = reader, writer
				go func() {
					// Startup runs before the first RPC request. Keep the host alive
					// until the timer has fired, then request protocol shutdown.
					_, err := waitTimerFile(ctx, filepath.Join(svc.Workspace, "timer-fired"))
					if err == nil {
						_, err = io.WriteString(stdin, "{\"id\":1,\"method\":\"shutdown\"}\n")
					}
					if closeErr := stdin.Close(); err == nil {
						err = closeErr
					}
					fileSeen <- err
				}()
			} else {
				args = append(args, "hello")
			}
			if code := (runApp{}).Run(ctx, streams, args); code != 0 || ctx.Err() != nil {
				start, _ := os.ReadFile("timer-start")
				fired, _ := os.ReadFile("timer-fired")
				t.Fatalf("exit=%d context=%v output=%q stderr=%q start=%q fired=%q", code, ctx.Err(), &stdout, &stderr, start, fired)
			}
			if mode == "rpc" {
				if err := <-fileSeen; err != nil || !strings.Contains(stdout.String(), `"shutdown":true`) {
					t.Fatalf("RPC shutdown: %v, %s", err, &stdout)
				}
				if found, vErr := os.Stat("timer-start"); vErr != nil || found.Size() == 0 {
					t.Fatalf("startup Lua hook did not run: %v", vErr)
				}
				if got, err := os.ReadFile("timer-fired"); err != nil || string(got) != sessionID {
					t.Fatalf("RPC idle timer scope: %q %v", got, err)
				}
			}
			if mode != "text" {
				for line := range strings.SplitSeq(strings.TrimSpace(stdout.String()), "\n") {
					if !json.Valid([]byte(line)) {
						t.Fatalf("non-JSON protocol output: %q", line)
					}
				}
			}
			if stopped, err := os.ReadFile("timer-stop"); err != nil || string(stopped) != "unavailable" {
				t.Fatalf("shutdown rearmed timer: %q %v", stopped, err)
			}
		})
	}
}

func TestProductionLuaTasks(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux process fixture")
	}
	_, path, svc := timerGrantFixture(t, `
local id
registerCommand("job-start", {handler=function()
 local err
 id,err=we.exec.start("sleep",{"10"})
 return id and "started" or err.code
end})
registerCommand("job-status", {handler=function()
 local state,err=we.task.status(id)
 return state or err.code
end})`)
	file := filepath.Join(path, "manifest.yaml")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, bytes.Replace(data, []byte("session-timers: true"), []byte("session-tasks: true, exec: [sleep]"), 1), 0600); err != nil {
		t.Fatal(err)
	}
	h := newExtHost(svc.Workspace, true, 0, nil)
	h.enableSessionTimers()
	defer h.stopSessionTimers()
	res, err := registerExtensionToolsFullHost(tools.NewBuiltins(), svc.Workspace, true, nil, false, 0, h)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	run := func(name, want string) {
		t.Helper()
		for _, c := range res.commands {
			if c.Name == name {
				got, err := c.Run(nil)
				if got != want || err != nil {
					t.Fatalf("%s: got %q, want %q: %v", name, got, want, err)
				}
				return
			}
		}
		t.Fatal("missing job command")
	}
	h.setTimerSession("first")
	run("job-start", "started")
	run("job-status", "running")
	deny, err := svc.Grant(perm.Project, "session-tasks", path, perm.Deny)
	if err != nil {
		t.Fatal(err)
	}
	run("job-status", "permission_denied")
	if _, err := svc.Revoke(perm.Project, deny.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	run("job-status", "not_found")
	run("job-start", "started")
	h.setTimerSession("first")
	run("job-status", "not_found")
}

func TestProductionTimersGrantAndCutover(t *testing.T) {
	home, path, svc := timerGrantFixture(t, productionTimerLua)
	h := newExtHost(svc.Workspace, true, 0, nil)
	h.enableSessionTimers()
	res, err := registerExtensionToolsFullHost(tools.NewBuiltins(), svc.Workspace, true, nil, false, 0, h)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	cmd := func(name, want string) {
		t.Helper()
		for _, c := range res.commands {
			if c.Name != name {
				continue
			}
			if got, err := c.Run(nil); got != want || err != nil {
				t.Fatalf("%s=%q, want %q (err=%v)", name, got, want, err)
			}
			return
		}
		t.Fatalf("missing command %s", name)
	}
	h.setTimerSession("original")
	deny, err := svc.Grant(perm.Project, sessionTimerCapability, path, perm.Deny)
	if err != nil {
		t.Fatal(err)
	}
	cmd("timer-arm", "permission_denied")
	if removed, err := svc.Revoke(perm.Project, deny.ID, "", ""); err != nil || removed != 1 {
		t.Fatalf("revoke: %d %v", removed, err)
	}
	cmd("timer-arm", "accepted")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if got, err := waitTimerFile(ctx, "timer-fired"); got != "original" || err != nil {
		t.Fatalf("marker=%q err=%v", got, err)
	}
	cmd("timer-count", "fired=1:original")
	if err := os.Remove("timer-fired"); err != nil {
		t.Fatal(err)
	}
	cmd("timer-arm", "accepted")
	h.setTimerSession("next")
	cmd("timer-arm", "accepted")
	if got, err := waitTimerFile(ctx, "timer-fired"); got != "next" || err != nil {
		t.Fatalf("marker=%q err=%v", got, err)
	}
	cmd("timer-count", "fired=2:next")
	if err := os.Remove("timer-fired"); err != nil {
		t.Fatal(err)
	}
	if err := trust.Set(home, svc.Workspace, trust.Denied); err != nil {
		t.Fatal(err)
	}
	h.setTimerSession("next")
	cmd("timer-arm", "accepted")
	if got, err := waitTimerFile(ctx, "timer-fired"); got != "next" || err != nil {
		t.Fatalf("timer after workspace trust deny: marker=%q err=%v", got, err)
	}
	cmd("timer-count", "fired=3:next")
}

func TestProductionTimersTUISessionTransitions(t *testing.T) {
	home, path, svc := timerGrantFixture(t, productionTimerLua)
	grantTimer(t, svc, path)
	writeKeylessLocalModels(t, home)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	in, input := io.Pipe()
	defer func() { _ = in.Close() }()
	defer func() { _ = input.Close() }()
	var stdout, stderr bytes.Buffer
	errCh := make(chan error, 1)
	go func() {
		first, err := waitTimerFile(ctx, "timer-fired")
		if err == nil && first != "timer-tui" {
			err = fmt.Errorf("initial TUI scope: %q", first)
		}
		if err == nil {
			err = os.Remove("timer-fired")
		}
		if err == nil {
			_, err = io.WriteString(input, "/timer-arm 60000\n/new\n/timer-arm\n")
		}
		var newID string
		if err == nil {
			newID, err = waitTimerFile(ctx, "timer-fired")
			if err == nil && (newID == "timer-tui" || newID == "") {
				err = fmt.Errorf("new TUI scope marker=%q", newID)
			}
		}
		if err == nil {
			err = os.Remove("timer-fired")
		}
		if err == nil {
			_, err = io.WriteString(input, "/timer-count\n/fork\n/timer-arm\n")
		}
		if err == nil {
			got, readErr := waitTimerFile(ctx, "timer-fired")
			if readErr != nil || got == newID || got == "timer-tui" {
				err = fmt.Errorf("fork TUI scope marker=%q: %v", got, readErr)
			}
		}
		if err == nil {
			_, err = io.WriteString(input, "/timer-count\n/quit\n")
		}
		errCh <- errors.Join(err, input.Close())
	}()
	code := (tuiApp{}).Run(ctx, IO{Stdin: in, Stdout: &stdout, Stderr: &stderr}, []string{"--approve", "--session-id", "timer-tui"})
	if err := <-errCh; code != 0 || err != nil || !strings.Contains(stdout.String(), "fired=2:") || !strings.Contains(stdout.String(), "fired=3:") {
		t.Fatalf("TUI exit=%d err=%v stdout=%q stderr=%q", code, err, &stdout, &stderr)
	}
}

func TestProductionTimersCancelBlockedCapabilityOnRevoke(t *testing.T) {
	entered, exited := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		select {
		case <-r.Context().Done():
			close(exited)
		case <-time.After(2 * time.Second):
			http.Error(w, "callback was not canceled", http.StatusGatewayTimeout)
		}
	}))
	defer srv.Close()
	script := fmt.Sprintf(`
local request = we.net.request
local write = we.fs.write
registerCommand{name="timer-arm", handler=function()
  local id, err = we.session.timer.after(100, function()
    pcall(request, "GET", %q)
    pcall(write, "stale-effect", "not allowed")
  end)
  return id and "accepted" or err.code
end}
`, srv.URL)
	_, path, svc := timerGrantFixture(t, script)
	manifest := filepath.Join(path, "manifest.yaml")
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprintf("name: timers\nversion: 1.0.0\napi_version: '1'\nruntime: lua\nentry: main.lua\ndescription: Timer fixture\npermissions: {session-timers: true, fs: true, net: [%q]}\n", u.Hostname())
	if err := os.WriteFile(manifest, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	rule := grantTimer(t, svc, path)
	host := newExtHost(svc.Workspace, true, 0, nil)
	host.enableSessionTimers()
	res, err := registerExtensionToolsFullHost(tools.NewBuiltins(), svc.Workspace, true, nil, false, 0, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	host.setTimerSession("session")
	if len(res.commands) != 1 {
		t.Fatalf("missing timer command: %v", res.warnings)
	}
	if got, err := res.commands[0].Run(nil); got != "accepted" || err != nil {
		t.Fatalf("arm: %q %v", got, err)
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("callback did not enter network capability")
	}
	if removed, err := svc.Revoke(perm.Project, rule.ID, "", ""); err != nil || removed != 1 {
		t.Fatalf("revoke: %d %v", removed, err)
	}
	select {
	case <-exited:
	case <-time.After(750 * time.Millisecond):
		t.Fatal("revocation did not cancel the capability before timer timeout")
	}
	host.stopSessionTimers()
	if _, err := os.Stat("stale-effect"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale capability effect: stat=%v", err)
	}
}

func TestProductionTimersRestart(t *testing.T) {
	if os.Getenv("WE_TEST_TIMER_RESTART_CHILD") == "1" {
		if code := (runApp{}).Run(t.Context(), IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}, []string{
			"--mode", "rpc", "--approve", "--provider", "anthropic-messages", "--model", "m1", "--api-key", "test",
			"--session-id", "timer-restart", "--session-dir", "sessions",
		}); code != 0 {
			t.Fatalf("RPC exited %d", code)
		}
		return
	}
	_, path, svc := timerGrantFixture(t, `
on("session_start", function()
  local phase = we.fs.read("timer-phase")
  local id, failure = we.session.timer.after(1500, function()
    we.fs.write("fired-" .. phase, ctx.session_id)
  end)
  if not id then
    we.fs.write("started-" .. phase, failure.code)
    return
  end
  if phase == "old" then
    we.fs.write("timer-id", id)
  else
    local ok, err = we.session.timer.cancel(we.fs.read("timer-id"))
    assert(ok == false and err.code == "not_pending")
  end
  we.fs.write("started-" .. phase, ctx.session_id)
end)`)
	grantTimer(t, svc, path)
	if err := session.NewFileStore("sessions").Save(t.Context(), &session.Session{
		Header: session.Header{ID: "timer-restart", Cwd: svc.Workspace, Model: "local/m"},
	}); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"old", "new"} {
		if err := os.WriteFile("timer-phase", []byte(phase), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		// #nosec G204 -- rerun the current test executable with fixed arguments.
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestProductionTimersRestart$")
		cmd.Env = append(os.Environ(), "WE_TEST_TIMER_RESTART_CHILD=1")
		in, input := io.Pipe()
		cmd.Stdin = in
		result := make(chan error, 1)
		go func() {
			defer func() { _ = input.Close() }()
			name := "started-old"
			if phase == "new" {
				name = "fired-new"
			}
			got, err := waitTimerFile(ctx, name)
			if err == nil && got != "timer-restart" {
				err = fmt.Errorf("marker %s = %q", name, got)
			}
			if err == nil {
				_, err = io.WriteString(input, "{\"id\":1,\"method\":\"shutdown\"}\n")
			}
			result <- err
		}()
		out, err := cmd.CombinedOutput()
		_ = in.Close()
		if markerErr := <-result; err != nil || markerErr != nil || !bytes.Contains(out, []byte(`"shutdown":true`)) {
			t.Fatalf("%s process: %v %v output=%s", phase, err, markerErr, out)
		}
		cancel()
	}
	if _, err := os.Stat("fired-old"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old timer survived shutdown/restart: %v", err)
	}
}

func TestProductionTimersCLIForeignSession(t *testing.T) {
	home, path, svc := timerGrantFixture(t, `
on("session_start", function()
  local id, err = we.session.timer.after(100, function()
    we.fs.write("foreign-fired", ctx.session_id)
  end)
  we.fs.write("foreign-arm", id and "accepted" or err.code)
end)`)
	grantTimer(t, svc, path)
	writeKeylessLocalModels(t, home)
	if err := session.NewFileStore("sessions").Save(t.Context(), &session.Session{
		Header: session.Header{ID: "foreign", Cwd: t.TempDir(), Model: "local/m"},
	}); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	input := strings.NewReader("{\"id\":1,\"method\":\"shutdown\"}\n")
	code := (runApp{}).Run(t.Context(), IO{Stdin: input, Stdout: &out, Stderr: &errs}, []string{
		"--mode", "rpc", "--approve", "--provider", "anthropic-messages", "--model", "m1", "--api-key", "test",
		"--session-id", "foreign", "--session-dir", "sessions",
	})
	if got, err := os.ReadFile("foreign-arm"); code != 0 || err != nil || string(got) != "permission_denied" {
		t.Fatalf("foreign timer admission: exit=%d marker=%q error=%v output=%s stderr=%s", code, got, err, &out, &errs)
	}
	if _, err := os.Stat("foreign-fired"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("foreign timer wrote to host workspace: %v", err)
	}
}

func TestProductionTimersTUIForeignSession(t *testing.T) {
	home, path, svc := timerGrantFixture(t, "on(\"session_start\", function()\n"+
		"  local id, err = we.session.timer.after(100, function()\n"+
		"    we.fs.write(\"foreign-fired\", ctx.session_id)\n"+
		"  end)\n"+
		"  we.fs.write(\"foreign-arm\", id and \"accepted\" or err.code)\n"+
		"end)")
	grantTimer(t, svc, path)
	writeKeylessLocalModels(t, home)
	if err := session.NewFileStore("sessions").Save(t.Context(), &session.Session{
		Header: session.Header{ID: "foreign", Cwd: t.TempDir(), Model: "local/m"},
	}); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	code := (tuiApp{}).Run(t.Context(), IO{Stdin: strings.NewReader("/quit\n"), Stdout: &out, Stderr: &errs}, []string{
		"--approve", "--session-id", "foreign", "--session-dir", "sessions",
	})
	if got, err := os.ReadFile("foreign-arm"); code != 0 || err != nil || string(got) != "unavailable" {
		t.Fatalf("foreign TUI timer admission: exit=%d marker=%q error=%v output=%s stderr=%s", code, got, err, &out, &errs)
	}
	if _, err := os.Stat("foreign-fired"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("foreign TUI timer wrote to host workspace: %v", err)
	}
}

// EOF: "ext_timer_host_test.go"
