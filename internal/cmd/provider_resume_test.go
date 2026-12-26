// File: "provider_resume_test.go"

package cmd

import (
	"bufio"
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
	"sync/atomic"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

func TestProviderResumeProductPolicyAndWire(t *testing.T) {
	cfg := config.Default()
	if p := providerResumePolicy(cfg); p.Delay == 0 || p.MaxDelay == 0 {
		t.Fatalf("default policy off: %+v", p)
	}
	cfg.Retry.MaxRetries = 0
	if p := providerResumePolicy(cfg); p.Delay == 0 {
		t.Fatal("zero short budget disabled recovery")
	}
	cfg.ProviderAutoResume.Disable = true
	if p := providerResumePolicy(cfg); p.Delay != 0 {
		t.Fatalf("disable ignored: %+v", p)
	}
	cfg.ProviderAutoResume.Disable = false
	cfg.Retry.Enabled = false
	if p := providerResumePolicy(cfg); p.Delay != 0 {
		t.Fatalf("common veto ignored: %+v", p)
	}
	var out bytes.Buffer
	j := newJSONEventWriter(&out)
	ev := core.Event{Type: core.EventRetry, RetryPhase: core.ProviderResumePhase, RetryAttempt: 1, DelayMs: 1000, AgentID: "s1", AgentRole: "worker"}
	j.eventFor(ev, "q")
	ev.Type = core.EventRetryReady
	j.eventFor(ev, "q")
	dec := json.NewDecoder(&out)
	var record map[string]any
	if err := dec.Decode(&record); err != nil {
		t.Fatal(err)
	}
	if record["phase"] != core.ProviderResumePhase || record["requestId"] != "q" || record["agent_id"] != "s1" || record["agent_role"] != "worker" || record["total"] != float64(0) || record["attempt"] != float64(1) || record["delay_ms"] != float64(1000) || record["type"] != "retry" || record["ts"] == nil {
		t.Fatalf("unexpected record: %v", record)
	}
	if dec.More() {
		t.Fatal("retry-ready leaked to wire")
	}
}

func TestProviderResumeRunModes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("LANG", "C.UTF-8")
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("retry: {maxRetries: 0}\nprovider-auto-resume: {delay: 1s, max-delay: 1s}\nui: {lang: en}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"text", "json", "rpc"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if calls.Add(1) == 1 {
					http.Error(w, "busy", http.StatusServiceUnavailable)
					return
				}
				_, _ = io.WriteString(w, "{\"role\":\"assistant\",\"content\":[{\"type\":\"text\",\"text\":\"successful\"}]}")
			}))
			defer srv.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			args := []string{"--mode", mode, "--api-key", "test", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--no-tools"}
			var stdout, stderr bytes.Buffer
			var stdin io.Reader
			if mode == "rpc" {
				stdin = strings.NewReader("{\"id\":\"p\",\"method\":\"prompt\",\"prompt\":\"hello\"}\n")
			} else {
				args = append(args, "hello")
			}
			code := (runApp{}).Run(ctx, IO{Stdin: stdin, Stdout: &stdout, Stderr: &stderr}, args)
			if code != 0 || calls.Load() != 2 {
				t.Fatalf("exit=%d calls=%d stderr=%q", code, calls.Load(), stderr.String())
			}
			if mode == "text" {
				if strings.TrimSpace(stdout.String()) != "successful" || !strings.Contains(stderr.String(), "Provider unavailable") {
					t.Fatalf("stdout=%q stderr=%q", stdout.String(), stderr.String())
				}
				return
			}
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
					if done != 0 || responses != 0 || record["phase"] != core.ProviderResumePhase || mode == "rpc" && record["requestId"] != "p" {
						t.Fatalf("retry record=%v", record)
					}
				case "done":
					done++
				case "response":
					responses++
				}
			}
			if retries != 1 || done != 1 || mode == "rpc" && responses != 1 {
				t.Fatalf("retries=%d done=%d responses=%d", retries, done, responses)
			}
		})
	}
}

func TestProviderResumeRPCAbort(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "busy", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	path := filepath.Join(os.Getenv("WE_AGENT_DIR"), "config.yaml")
	if err := os.WriteFile(path, []byte("retry: {maxRetries: 0}\nprovider-auto-resume: {delay: 1s}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	inbound, send := io.Pipe()
	defer func() { _ = send.Close(); _ = inbound.Close() }()
	outbound, receive := io.Pipe()
	defer func() { _ = outbound.Close(); _ = receive.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// On failure or timeout close the pipes so the RPC goroutine can exit.
	stop := context.AfterFunc(ctx, func() { _ = send.Close(); _ = outbound.Close() })
	defer stop()
	finished := make(chan int, 1)
	go func() {
		defer func() { _ = receive.Close() }()
		finished <- (runApp{}).Run(ctx, IO{Stdin: inbound, Stdout: receive, Stderr: io.Discard}, []string{
			"--mode", "rpc", "--api-key", "test", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--no-tools",
		})
	}()
	if _, err := io.WriteString(send, "{\"id\":\"p\",\"method\":\"prompt\",\"prompt\":\"hello\"}\n"); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(outbound)
	retries, final := 0, 0
	for scanner.Scan() {
		var record map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatal(err)
		}
		if record["type"] == "retry" {
			retries++
			if record["requestId"] != "p" || record["phase"] != core.ProviderResumePhase || final != 0 {
				t.Fatalf("retry=%v", record)
			}
			if _, err := io.WriteString(send, "{\"id\":\"a\",\"method\":\"abort\"}\n"); err != nil {
				t.Fatal(err)
			}
			if err := send.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if record["type"] == "response" && record["id"] == "p" {
			final++
			detail, _ := record["error"].(map[string]any)
			if detail["code"] != "aborted" {
				t.Fatalf("terminal response=%v", record)
			}
		}
	}
	if code := <-finished; code != 0 || retries != 1 || final != 1 || calls.Load() != 1 {
		t.Fatalf("exit=%d retries=%d final=%d calls=%d", code, retries, final, calls.Load())
	}
}

func TestProviderResumeCLIRejectsEffectiveProjectEdit(t *testing.T) {
	work := t.TempDir()
	t.Chdir(work)
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	selected := filepath.Join(work, ".we", "config.yml")
	if err := os.MkdirAll(filepath.Dir(selected), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("# keep this comment\ntheme: gost\nprovider-auto-resume: {disable: true}\n")
	if err := os.WriteFile(selected, original, 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path string
		args []string
	}{
		{".we/config.yml", []string{"provider-auto-resume.delay", "1s"}},
		{filepath.Dir(selected) + string(filepath.Separator) + "." + string(filepath.Separator) + filepath.Base(selected), []string{"unset", "provider-auto-resume.disable"}},
	} {
		var stderr bytes.Buffer
		args := append([]string{"we", "config", "--path", test.path}, test.args...)
		if code := Main(args, IO{Stdout: io.Discard, Stderr: &stderr}); code == 0 || !strings.Contains(stderr.String(), "user-only") {
			t.Fatalf("%v: exit=%d stderr=%q", args, code, stderr.String())
		}
		got, err := os.ReadFile(selected)
		if err != nil || !bytes.Equal(got, original) {
			t.Fatalf("rejected edit changed bytes: %q, %v", got, err)
		}
	}
	other := filepath.Join(t.TempDir(), ".we", "config.yml")
	var stderr bytes.Buffer
	if code := Main([]string{"we", "config", "--path", other, "provider-auto-resume.disable", "true"}, IO{Stdout: io.Discard, Stderr: &stderr}); code != 0 {
		t.Fatalf("unrelated path: exit=%d stderr=%q", code, stderr.String())
	}
	if got, err := config.LoadFile(other); err != nil || !got.ProviderAutoResume.Disable {
		t.Fatalf("unrelated edit not saved: %v, %v", got.ProviderAutoResume.Disable, err)
	}
}

func TestProviderResumeTUIReloadKeepsStartupPolicy(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("retry: {maxRetries: 0}\nprovider-auto-resume: {delay: 1s, max-delay: 1s}\nui: {lang: en}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"recovered after reload"}}]}`)
	}))
	defer srv.Close()
	models := "default-model: mock/m\nproviders:\n  mock:\n    api: openai-completions\n    base-url: " + srv.URL + "\n    models: {m: {}}\n"
	if err := os.WriteFile(filepath.Join(dir, "models.yaml"), []byte(models), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"--no-tools", "--no-session", "--no-approve"}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	in := strings.NewReader("/config provider-auto-resume.disable true\n/config reload\nhello\n/quit\n")
	if code := (tuiApp{}).Run(ctx, IO{Stdin: in, Stdout: &out, Stderr: &stderr}, args); code != 0 || calls.Load() != 2 || !strings.Contains(out.String(), "reloaded:") || !strings.Contains(out.String(), "recovered after reload") || !strings.Contains(strings.ToLower(out.String()), "restart") {
		t.Fatalf("running TUI: exit=%d calls=%d stdout=%q stderr=%q", code, calls.Load(), out.String(), stderr.String())
	}
	out.Reset()
	stderr.Reset()
	calls.Store(0)
	in = strings.NewReader("hello\n/quit\n")
	if code := (tuiApp{}).Run(ctx, IO{Stdin: in, Stdout: &out, Stderr: &stderr}, args); code != 0 || calls.Load() != 1 || strings.Contains(out.String(), "recovered after reload") {
		t.Fatalf("restarted TUI: exit=%d calls=%d stdout=%q stderr=%q", code, calls.Load(), out.String(), stderr.String())
	}
}

func TestProviderResumeRPCUsesStartupPolicyUntilRestart(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("retry: {maxRetries: 0}\nprovider-auto-resume: {delay: 1s, max-delay: 1s}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			if err := os.WriteFile(path, []byte("retry: {maxRetries: 0}\nprovider-auto-resume: {disable: true}\n"), 0600); err != nil {
				t.Errorf("save config during RPC prompt: %v", err)
			}
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"recovered before restart"}]}`)
	}))
	defer srv.Close()
	args := []string{"--mode", "rpc", "--api-key", "test", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--no-tools"}
	prompt := "{\"id\":\"p\",\"method\":\"prompt\",\"prompt\":\"hello\"}\n"
	var out, stderr bytes.Buffer
	if code := (runApp{}).Run(ctx, IO{Stdin: strings.NewReader(prompt), Stdout: &out, Stderr: &stderr}, args); code != 0 || calls.Load() != 2 || !strings.Contains(out.String(), "recovered before restart") {
		t.Fatalf("running RPC: exit=%d calls=%d output=%q stderr=%q", code, calls.Load(), out.String(), stderr.String())
	}
	calls.Store(0)
	out.Reset()
	stderr.Reset()
	if code := (runApp{}).Run(ctx, IO{Stdin: strings.NewReader(prompt), Stdout: &out, Stderr: &stderr}, args); code != 0 || calls.Load() != 1 || strings.Contains(out.String(), core.ProviderResumePhase) || !strings.Contains(out.String(), "busy") {
		t.Fatalf("restarted RPC: exit=%d calls=%d output=%q stderr=%q", code, calls.Load(), out.String(), stderr.String())
	}
}

func TestProviderResumeHeadlessChildDeadline(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("D252_TEST_KEY", "test")
	if err := os.Mkdir(filepath.Join(dir, "agents"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agents", "worker.md"), []byte("---\nname: worker\nmodel: mock/child\n---\nChild role.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("retry: {maxRetries: 0}\nprovider-auto-resume: {delay: 1s}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var parent, child atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("request: %v", err)
			return
		}
		if req.Model == "child" {
			child.Add(1)
			w.Header().Set("Retry-After", "901")
			http.Error(w, "child busy", http.StatusServiceUnavailable)
			return
		}
		if parent.Add(1) == 1 {
			_, _ = io.WriteString(w, `{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"child1","name":"agent","input":{"role":"worker","prompt":"child task"}}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"parent done"}]}`)
	}))
	defer srv.Close()
	models := "default-model: mock/main\nproviders:\n  mock:\n    api: anthropic-messages\n    api-key-env: D252_TEST_KEY\n    base-url: " + srv.URL + "\n    models: {main: {}, child: {}}\n"
	if err := os.WriteFile(filepath.Join(dir, "models.yaml"), []byte(models), 0600); err != nil {
		t.Fatal(err)
	}
	// Cancel on unexpected scheduling so a broken headless propagation does
	// not park this test for 15 minutes. The caller has no wall deadline.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var stderr bytes.Buffer
	out := &providerResumeWireProbe{cancel: cancel}
	code := (runApp{}).Run(ctx, IO{Stdout: out, Stderr: &stderr}, []string{"--mode", "json", "--auto", "--no-session", "parent task"})
	if code != 0 || parent.Load() != 2 || child.Load() != 1 || out.retries != 0 || !strings.Contains(out.String(), "parent done") || !strings.Contains(out.String(), `"status":"error"`) {
		t.Fatalf("exit=%d parent=%d child=%d retries=%d stdout=%q stderr=%q", code, parent.Load(), child.Load(), out.retries, out.String(), stderr.String())
	}
}

type providerResumeWireProbe struct {
	bytes.Buffer
	cancel  context.CancelFunc
	retries int
}

func (p *providerResumeWireProbe) Write(data []byte) (int, error) {
	if bytes.Contains(data, []byte(`"type":"retry"`)) && bytes.Contains(data, []byte(core.ProviderResumePhase)) {
		p.retries++
		p.cancel()
	}
	return p.Buffer.Write(data)
}

func TestProviderResumeProductionShortRetryCeiling(t *testing.T) {
	for _, override := range []bool{false, true} {
		for _, disabled := range []bool{false, true} {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Retry-After", "31")
				http.Error(w, "busy", http.StatusServiceUnavailable)
			}))
			defer srv.Close()
			cfg := config.Default()
			cfg.ProviderAutoResume.Disable = disabled
			cfg.Retry.MaxDelayMs = 60000
			if override {
				cfg.Retry.MaxDelayMs = 1000
				cfg.Retry.Provider = &config.RetryProviderConfig{MaxRetryDelayMs: 60000}
			}
			client, err := newProviderClient(cfg, llm.ProviderSpec{API: llm.APIAnthropicMessages, BaseURL: srv.URL, APIKey: "test"}, "test")
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			notified := false
			ctx = llm.WithRetryCallback(ctx, func(llm.RetryInfo) {
				notified = true
				cancel()
			})
			_, err = llm.NewProviderCall(client).Call(ctx, llm.Request{Model: "test"}, nil, false)
			at, eligible := llm.ProviderResumeCandidate(err, time.Now())
			var providerErr *llm.HTTPError
			if calls.Load() != 1 || notified || !errors.As(err, &providerErr) || providerErr.RetryAfter != 31*time.Second || !eligible || at.IsZero() {
				t.Fatalf("override=%v disabled=%v calls=%d short retry=%v err=%v long candidate=%v deadline=%v", override, disabled, calls.Load(), notified, err, eligible, at)
			}
		}
	}
}

// EOF: "provider_resume_test.go"
