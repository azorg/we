// File: "ext_recovery_host_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
)

const recoveryExtensionMain = `
registerTool{
  name = "recovery_probe",
  description = "recovery probe tool",
  schema = {type = "object", properties = {}},
  handler = function() return "probe" end,
}
function register() return {tools = {}, hooks = {}} end
`

const recoveryExtensionManifest = `name: recovery
version: 1.0.0
api_version: '1'
runtime: lua
entry: main.lua
description: Recovery hook fixture
permissions: {recovery-proposal: true}
provides:
  hooks: [provider_recovery_proposal]
  recovery-proposal: recovery.lua
`

func writeRecoveryExtension(t *testing.T, mainLua, hookLua string, writeHook bool) (home, ws, path string, svc *perm.Service) {
	t.Helper()
	home, ws = t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WE_SESSION_DIR", filepath.Join(home, "sessions"))
	t.Setenv("LANG", "C.UTF-8")
	t.Chdir(ws)
	path = filepath.Join(home, "ext", "recovery")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"manifest.yaml": recoveryExtensionManifest,
		"main.lua":      mainLua,
	}
	if writeHook {
		files["recovery.lua"] = hookLua
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(path, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	svc, err = perm.NewService(home, ws)
	if err != nil {
		t.Fatal(err)
	}
	return home, ws, path, svc
}

func writeRecoveryResumeConfig(t *testing.T, home string) {
	t.Helper()
	text := "retry: {maxRetries: 0}\nprovider-auto-resume: {delay: 1s, max-delay: 1s}\nui: {lang: en}\n"
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func grantRecoveryHook(t *testing.T, svc *perm.Service, resource string) perm.Rule {
	t.Helper()
	rule, err := svc.Grant(perm.Project, ext.LuaRecoveryPermission, resource, perm.Allow)
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

func TestProductionRecoveryHookCLIRPC(t *testing.T) {
	hook := `if input.reason == "provider_unavailable" and input.attempt == 1 then return {kind = "delay", delay_ms = 1200} end return nil`
	for _, mode := range []string{"text", "json", "rpc"} {
		t.Run(mode, func(t *testing.T) {
			home, _, path, svc := writeRecoveryExtension(t, recoveryExtensionMain, hook, true)
			grantRecoveryHook(t, svc, path)
			writeRecoveryResumeConfig(t, home)
			var mu sync.Mutex
			var calls int
			var bodies []string
			var doneSecond chan struct{}
			if mode == "rpc" {
				doneSecond = make(chan struct{})
			}
			var doneOnce sync.Once
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				mu.Lock()
				calls++
				n := calls
				bodies = append(bodies, string(body))
				mu.Unlock()
				if n == 1 {
					http.Error(w, "busy", http.StatusServiceUnavailable)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"role":"assistant","content":[{"type":"text","text":"recovered"}],"stop_reason":"end_turn"}`)
				if doneSecond != nil {
					doneOnce.Do(func() { close(doneSecond) })
				}
			}))
			defer srv.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			args := []string{"--mode", mode, "--approve", "--provider", "anthropic-messages", "--model", "m1", "--api-key", "test", "--base-url", srv.URL, "--session-id", "recovery-" + mode}
			var stdin io.Reader
			var closeRPC func()
			if mode == "rpc" {
				reader, writer := io.Pipe()
				closeRPC = func() {
					_ = writer.Close()
					_ = reader.Close()
				}
				stdin = reader
				go func() {
					_, _ = io.WriteString(writer, "{\"id\":\"p\",\"method\":\"prompt\",\"prompt\":\"hello\"}\n")
					<-doneSecond
					_ = writer.Close()
				}()
			} else {
				args = append(args, "hello")
			}
			var stdout, stderr bytes.Buffer
			start := time.Now()
			code := (runApp{}).Run(ctx, IO{Stdin: stdin, Stdout: &stdout, Stderr: &stderr}, args)
			if closeRPC != nil {
				closeRPC()
			}
			elapsed := time.Since(start)
			mu.Lock()
			gotCalls := calls
			gotBodies := append([]string(nil), bodies...)
			mu.Unlock()
			if code != 0 || gotCalls != 2 || elapsed < 1100*time.Millisecond {
				t.Fatalf("exit=%d calls=%d elapsed=%v stdout=%q stderr=%q", code, gotCalls, elapsed, &stdout, &stderr)
			}
			if len(gotBodies) != 2 || gotBodies[0] != gotBodies[1] {
				t.Fatalf("retried request changed: bodies=%q", gotBodies)
			}
			var wire struct {
				Messages []any `json:"messages"`
				Tools    []any `json:"tools"`
			}
			if err := json.Unmarshal([]byte(gotBodies[0]), &wire); err != nil || len(wire.Messages) != 1 {
				t.Fatalf("request messages=%d err=%v body=%s", len(wire.Messages), err, gotBodies[0])
			}
			probeTools := 0
			seenTools := map[string]bool{}
			for _, raw := range wire.Tools {
				entry, _ := raw.(map[string]any)
				name, _ := entry["name"].(string)
				if name == "" || seenTools[name] {
					t.Fatalf("duplicate or invalid tool in request: %v", wire.Tools)
				}
				seenTools[name] = true
				if name == "recovery_probe" {
					probeTools++
				}
			}
			if probeTools != 1 {
				t.Fatalf("recovery_probe tools=%d tools=%v", probeTools, wire.Tools)
			}
			switch mode {
			case "text":
				if strings.TrimSpace(stdout.String()) != "recovered" {
					t.Fatalf("stdout=%q stderr=%q", &stdout, &stderr)
				}
			default:
				var retries, done, responses int
				decoder := json.NewDecoder(&stdout)
				for {
					var record map[string]any
					err := decoder.Decode(&record)
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					switch record["type"] {
					case "retry":
						retries++
						delay, _ := record["delay_ms"].(float64)
						if record["phase"] != core.ProviderResumePhase || delay < 1100 || done != 0 || responses != 0 || mode == "rpc" && record["requestId"] != "p" {
							t.Fatalf("retry record=%v", record)
						}
					case "done":
						done++
					case "response":
						responses++
					}
				}
				if retries != 1 || done != 1 || mode == "rpc" && responses != 1 {
					t.Fatalf("retries=%d done=%d responses=%d stdout=%q", retries, done, responses, &stdout)
				}
			}
		})
	}
}

func TestProductionRecoveryHookWithoutGrantGoPath(t *testing.T) {
	home, _, path, svc := writeRecoveryExtension(t, recoveryExtensionMain, "invalid hook body", false)
	if _, err := svc.Grant(perm.Project, ext.LuaRecoveryPermission, path, perm.Deny); err != nil {
		t.Fatal(err)
	}
	writeRecoveryResumeConfig(t, home)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"role":"assistant","content":[{"type":"text","text":"go path"}],"stop_reason":"end_turn"}`)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	code := (runApp{}).Run(ctx, IO{Stdout: &stdout, Stderr: &stderr}, []string{
		"--approve", "--provider", "anthropic-messages", "--model", "m1", "--api-key", "test",
		"--base-url", srv.URL, "--session-id", "recovery-no-grant", "hello",
	})
	if code != 0 || calls.Load() != 2 || strings.TrimSpace(stdout.String()) != "go path" || strings.Contains(stderr.String(), "recovery hook") {
		t.Fatalf("exit=%d calls=%d stdout=%q stderr=%q", code, calls.Load(), &stdout, &stderr)
	}
}

func TestProductionRecoveryUntrustedEmptyHostGoPath(t *testing.T) {
	home, _, path, svc := writeRecoveryExtension(t, recoveryExtensionMain, "", false)
	if _, err := svc.Grant(perm.Project, ext.LuaRecoveryPermission, path, perm.Deny); err != nil {
		t.Fatal(err)
	}
	writeRecoveryResumeConfig(t, home)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{\"role\":\"assistant\",\"content\":[{\"type\":\"text\",\"text\":\"go path\"}],\"stop_reason\":\"end_turn\"}")
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	code := (runApp{}).Run(ctx, IO{Stdout: &stdout, Stderr: &stderr}, []string{
		"--no-approve", "--provider", "anthropic-messages", "--model", "m1", "--api-key", "test",
		"--base-url", srv.URL, "--session-id", "recovery-untrusted", "hello",
	})
	if code != 0 || calls.Load() != 2 || strings.TrimSpace(stdout.String()) != "go path" || strings.Contains(stderr.String(), "recovery hook") {
		t.Fatalf("exit=%d calls=%d stdout=%q stderr=%q", code, calls.Load(), &stdout, &stderr)
	}
}

func TestProductionRecoveryHookFailClosed(t *testing.T) {
	for _, tc := range []struct {
		name      string
		hook      string
		writeHook bool
	}{
		{"invalid hook", "return {", true},
		{"missing hook", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, _, path, svc := writeRecoveryExtension(t, recoveryExtensionMain, tc.hook, tc.writeHook)
			grantRecoveryHook(t, svc, path)
			writeRecoveryResumeConfig(t, home)
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				http.Error(w, "busy", http.StatusServiceUnavailable)
			}))
			defer srv.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var stdout, stderr bytes.Buffer
			code := (runApp{}).Run(ctx, IO{Stdout: &stdout, Stderr: &stderr}, []string{
				"--approve", "--provider", "anthropic-messages", "--model", "m1", "--api-key", "test",
				"--base-url", srv.URL, "--session-id", "recovery-fail-" + strings.ReplaceAll(tc.name, " ", "-"), "hello",
			})
			if code == 0 || calls.Load() != 1 || !strings.Contains(stderr.String(), "recovery hook") {
				t.Fatalf("exit=%d calls=%d stdout=%q stderr=%q", code, calls.Load(), &stdout, &stderr)
			}
		})
	}
}

func TestExtRecoveryHookFileValidation(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("ok.lua", "return nil")
	write("large.lua", strings.Repeat("a", maxExtRecoveryHookBytes+1))
	outside := write("outside.lua", "return nil")
	symlink := filepath.Join(dir, "link.lua")
	if err := os.Symlink(outside, symlink); err != nil {
		t.Fatal(err)
	}
	subdir := filepath.Join(dir, "sub")
	if err := os.MkdirAll(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		value any
		ok    bool
	}{
		{"valid", "ok.lua", true},
		{"missing key", nil, false},
		{"non-string", []any{"ok.lua"}, false},
		{"empty", " ", false},
		{"absolute", filepath.Join(dir, "ok.lua"), false},
		{"traversal", "../outside.lua", false},
		{"missing file", "absent.lua", false},
		{"symlink", "link.lua", false},
		{"directory", "sub", false},
		{"oversized", "large.lua", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := ext.Manifest{Provides: map[string]any{}}
			if tc.value != nil {
				m.Provides[ext.LuaRecoveryManifestKey] = tc.value
			}
			data, err := readExtRecoveryHook(dir, m)
			if tc.ok && (err != nil || string(data) != "return nil") || !tc.ok && err == nil {
				t.Fatalf("readExtRecoveryHook = %q, %v", data, err)
			}
		})
	}
}

func TestProductionRecoveryHookRevocationAndCutover(t *testing.T) {
	hook := `if input.attempt == 1 then return {kind = "delay", delay_ms = 150} end return nil`
	for _, tc := range []struct {
		name string
		stop func(host *extHost, svc *perm.Service, rule perm.Rule)
	}{
		{"revoke", func(_ *extHost, svc *perm.Service, rule perm.Rule) {
			if removed, err := svc.Revoke(perm.Project, rule.ID, "", ""); err != nil || removed != 1 {
				t.Errorf("revoke: %d %v", removed, err)
			}
		}},
		{"cutover", func(host *extHost, _ *perm.Service, _ perm.Rule) {
			host.setTimerSession("next")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, path, svc := writeRecoveryExtension(t, recoveryExtensionMain, hook, true)
			rule := grantRecoveryHook(t, svc, path)
			host := newExtHost(svc.Workspace, true, 0, nil)
			host.enableSessionTimers()
			res, err := registerExtensionToolsFullHost(tools.NewBuiltins(), svc.Workspace, true, nil, false, 0, host)
			if err != nil {
				t.Fatal(err)
			}
			defer res.cleanup()
			host.setTimerSession("original")
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				http.Error(w, "busy", http.StatusServiceUnavailable)
			}))
			defer srv.Close()
			client := llm.NewRetryClient(&llm.AnthropicClient{BaseURL: srv.URL, APIKey: "test", HTTPClient: srv.Client()})
			client.MaxRetries = 0
			var retries atomic.Int32
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			_, runErr := core.Run(ctx, core.Options{
				WorkDir:           svc.Workspace,
				Model:             "m1",
				Provider:          "anthropic-messages",
				ModelName:         "m1",
				Mode:              core.PermissionChat,
				Registry:          tools.NewRegistry(),
				Client:            client,
				NoContextFiles:    true,
				ProviderResume:    core.ProviderResumePolicy{Delay: 100 * time.Millisecond, MaxDelay: 100 * time.Millisecond},
				RecoveryProposals: host.recoverySource(),
				OnEvent: func(ev core.Event) {
					if ev.Type == core.EventRetry && ev.RetryPhase == core.ProviderResumePhase && retries.Add(1) == 1 {
						tc.stop(host, svc, rule)
					}
				},
			}, "hello")
			if runErr == nil || calls.Load() != 1 || retries.Load() != 1 {
				t.Fatalf("err=%v calls=%d retries=%d", runErr, calls.Load(), retries.Load())
			}
		})
	}
}

func TestProductionRecoveryHookTUI(t *testing.T) {
	home, _, path, svc := writeRecoveryExtension(t, recoveryExtensionMain, `if input.attempt == 1 then return {kind = "delay", delay_ms = 1200} end return nil`, true)
	grantRecoveryHook(t, svc, path)
	writeRecoveryResumeConfig(t, home)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"tui recovered"}}]}`)
	}))
	defer srv.Close()
	models := "default-model: mock/m\nproviders:\n  mock:\n    api: openai-completions\n    base-url: " + srv.URL + "\n    models: {m: {}}\n"
	if err := os.WriteFile(filepath.Join(home, "models.yaml"), []byte(models), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	start := time.Now()
	code := (tuiApp{}).Run(ctx, IO{Stdin: strings.NewReader("hello\n/quit\n"), Stdout: &stdout, Stderr: &stderr}, []string{
		"--approve", "--no-mcp", "--session-id", "recovery-tui",
	})
	elapsed := time.Since(start)
	if code != 0 || calls.Load() != 2 || elapsed < 1100*time.Millisecond || !strings.Contains(stdout.String(), "tui recovered") {
		t.Fatalf("exit=%d calls=%d elapsed=%v stdout=%q stderr=%q", code, calls.Load(), elapsed, &stdout, &stderr)
	}
}

// EOF: "ext_recovery_host_test.go"
