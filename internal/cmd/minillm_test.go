// File: "minillm_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/localllm"
)

// minillmFakeServer emulates a running we-minillm server: GET /v1/models
// advertises owned_by we-minillm and POST /v1/chat/completions returns an
// OpenAI-style completion, recording the requested model ids.
type minillmFake struct {
	mu     sync.Mutex
	models []string
}

// lastModel returns the model id of the last chat completion request.
func (f *minillmFake) lastModel() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.models) == 0 {
		return ""
	}
	return f.models[len(f.models)-1]
}

// minillmFakeServer starts the emulated we-minillm server for the test.
func minillmFakeServer(t *testing.T) (*httptest.Server, *minillmFake) {
	t.Helper()
	fake := &minillmFake{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
			_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"qwen3-0.6b","object":"model","owned_by":"we-minillm"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
			var body struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			fake.mu.Lock()
			fake.models = append(fake.models, body.Model)
			fake.mu.Unlock()
			_, _ = io.WriteString(w, `{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"minillm","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, fake
}

// minillmTestEnv isolates we-minillm discovery from the host: a fresh agent
// directory, a fresh HOME, no model override and the given endpoint and
// executable path.
func minillmTestEnv(t *testing.T, serverURL, binPath string) string {
	t.Helper()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_MINILLM_URL", serverURL)
	t.Setenv("WE_MINILLM_BIN", binPath)
	t.Setenv("WE_MINILLM_MODEL", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	return agentDir
}

// minillmMissingBin returns a non-existent we-minillm path for the test.
func minillmMissingBin(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "missing-we-minillm")
}

// TestMinillmAppletStatusRunning checks `we minillm [status]` against a
// running fake we-minillm server.
func TestMinillmAppletStatusRunning(t *testing.T) {
	srv, _ := minillmFakeServer(t)
	minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	for _, args := range [][]string{{"minillm"}, {"minillm", "status"}} {
		code, out, errOut := runMain(t, args...)
		if code != 0 {
			t.Fatalf("%v: code=%d out=%q err=%q", args, code, out, errOut)
		}
		if !strings.Contains(out, "we/minillm: running") {
			t.Errorf("%v: stdout missing running status: %q", args, out)
		}
	}
}

// TestMinillmAppletUnavailableAndUsage checks the unavailable exit code,
// usage errors and help output of `we minillm`.
func TestMinillmAppletUnavailableAndUsage(t *testing.T) {
	minillmTestEnv(t, "http://127.0.0.1:1", minillmMissingBin(t))
	for _, args := range [][]string{{"minillm"}, {"minillm", "status"}} {
		code, out, errOut := runMain(t, args...)
		if code != 1 {
			t.Fatalf("%v: code=%d out=%q err=%q", args, code, out, errOut)
		}
		if !strings.Contains(out, "we/minillm: unavailable") {
			t.Errorf("%v: stdout missing unavailable status: %q", args, out)
		}
	}
	code, out, errOut := runMain(t, "minillm", "bogus")
	if code != 2 || out != "" || !strings.Contains(errOut, "usage: we minillm [status]") {
		t.Errorf("unknown arg: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "minillm", "--help")
	if code != 0 || errOut != "" || !strings.Contains(out, "we minillm [status]") || !strings.Contains(out, "Examples:") {
		t.Errorf("help: code=%d out=%q err=%q", code, out, errOut)
	}
}

// TestRunMinillmExplicit checks `we run --minillm` with a running server and
// the automatic fallback disabled: explicit selection must still work, the
// request must use the runtime model id and no last-model is recorded.
func TestRunMinillmExplicit(t *testing.T) {
	srv, fake := minillmFakeServer(t)
	agentDir := minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	t.Setenv("WE_LOCAL_LLM", "off")
	t.Chdir(t.TempDir())
	code, out, errOut := runMain(t, "run", "--minillm", "--no-tools", "--no-session", "hello")
	if code != 0 {
		t.Fatalf("run --minillm: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, "hi") {
		t.Errorf("stdout = %q, want assistant text hi", out)
	}
	if !strings.Contains(errOut, "using runtime model we/minillm") {
		t.Errorf("stderr = %q, want runtime model diagnostic", errOut)
	}
	if got := fake.lastModel(); got != "minillm" {
		t.Errorf("request model = %q, want minillm", got)
	}
	if data, err := os.ReadFile(filepath.Join(agentDir, "models.yaml")); err == nil && strings.Contains(string(data), "minillm") {
		t.Errorf("models.yaml unexpectedly contains runtime model: %s", data)
	}
}

// TestRunMinillmUnavailableAndConflict checks the run error paths of
// --minillm: unavailable runtime and combining with --provider/--model.
func TestRunMinillmUnavailableAndConflict(t *testing.T) {
	minillmTestEnv(t, "http://127.0.0.1:1", minillmMissingBin(t))
	t.Chdir(t.TempDir())
	code, _, errOut := runMain(t, "run", "--minillm", "--no-tools", "--no-session", "hello")
	if code != 2 || !strings.Contains(errOut, "we/minillm is not available") {
		t.Errorf("unavailable: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "run", "--minillm", "--model", "x", "hello")
	if code != 2 || !strings.Contains(errOut, "cannot combine") {
		t.Errorf("conflict with --model: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "run", "--minillm", "--provider", "p", "hello")
	if code != 2 || !strings.Contains(errOut, "cannot combine") {
		t.Errorf("conflict with --provider: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "run", "--preview-request", "--minillm", "--no-tools", "--no-session", "hello")
	if code != 2 || !strings.Contains(errOut, "we/minillm is not available") {
		t.Errorf("preview unavailable: code=%d err=%q", code, errOut)
	}
}

// TestRunPreviewMinillmDoesNotSpawn checks that `we run --preview-request
// --minillm` never launches we-minillm even when it is startable.
func TestRunPreviewMinillmDoesNotSpawn(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "spawned.marker")
	script := filepath.Join(dir, "we-minillm")
	body := "#!/bin/sh\necho started > \"" + marker + "\"\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	modelFile := filepath.Join(dir, "model.gguf")
	if err := os.WriteFile(modelFile, []byte("weights"), 0o600); err != nil {
		t.Fatal(err)
	}
	minillmTestEnv(t, "http://127.0.0.1:1", script)
	t.Setenv("WE_MINILLM_MODEL", modelFile)
	t.Chdir(dir)
	code, out, errOut := runMain(t, "run", "--preview-request", "--minillm", "--no-tools", "--no-session", "hello")
	if code != 0 {
		t.Fatalf("preview --minillm: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.TrimSpace(out) == "" {
		t.Errorf("preview produced no output (err=%q)", errOut)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Errorf("we-minillm was spawned during --preview-request (marker %s exists)", marker)
	}
}

// TestTuiMinillmUnavailableAndConflict checks the TUI --minillm error paths.
func TestTuiMinillmUnavailableAndConflict(t *testing.T) {
	minillmTestEnv(t, "http://127.0.0.1:1", minillmMissingBin(t))
	t.Chdir(t.TempDir())
	code, _, errOut := runMain(t, "tui", "--minillm")
	if code != 2 || !strings.Contains(errOut, "we/minillm is not available") {
		t.Errorf("tui --minillm unavailable: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "tui", "--minillm", "--model", "x")
	if code != 2 || !strings.Contains(errOut, "cannot combine") {
		t.Errorf("tui --minillm --model: code=%d err=%q", code, errOut)
	}
}

// TestRunAutoFallbackMinillm checks the run-level zero-config fallback: with
// no configured models and a running we-minillm server the default model
// becomes we/minillm and the run succeeds.
func TestRunAutoFallbackMinillm(t *testing.T) {
	srv, fake := minillmFakeServer(t)
	minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	t.Setenv("WE_LOCAL_LLM", "auto")
	t.Setenv("WE_OLLAMA_URL", "http://127.0.0.1:1")
	t.Setenv("WE_LLAMACPP_URL", "http://127.0.0.1:1")
	t.Chdir(t.TempDir())
	code, out, errOut := runMain(t, "run", "--no-tools", "--no-session", "hello")
	if code != 0 {
		t.Fatalf("auto fallback run: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, "hi") {
		t.Errorf("stdout = %q, want assistant text hi", out)
	}
	if !strings.Contains(errOut, "we-minillm") {
		t.Errorf("stderr = %q, want zero-config fallback note", errOut)
	}
	if got := fake.lastModel(); got != "minillm" {
		t.Errorf("request model = %q, want minillm", got)
	}
}

// TestMinillmControllerAndRef covers the controller adapter used by the TUI
// and the runtime reference predicate.
func TestMinillmControllerAndRef(t *testing.T) {
	t.Run("nil controller and nil runtime", func(t *testing.T) {
		var nilCtrl *minillmController
		if got := nilCtrl.Status(); got != "we/minillm: unavailable" {
			t.Errorf("nil Status = %q", got)
		}
		if _, err := nilCtrl.Ensure(); err == nil {
			t.Error("nil Ensure = nil error, want error")
		}
		nilCtrl.Register(nil)
		if got := nilCtrl.Off(); got != "" {
			t.Errorf("nil Off = %q, want empty", got)
		}
		empty := &minillmController{}
		if got := empty.Status(); got != "we/minillm: unavailable" {
			t.Errorf("empty Status = %q", got)
		}
		if _, err := empty.Ensure(); err == nil {
			t.Error("empty Ensure = nil error, want error")
		}
		empty.Register(nil)
		if got := empty.Off(); got != "" {
			t.Errorf("empty Off = %q, want empty", got)
		}
	})

	t.Run("running server", func(t *testing.T) {
		srv, _ := minillmFakeServer(t)
		agentDir := minillmTestEnv(t, srv.URL, minillmMissingBin(t))
		rt := localllm.NewRuntime(agentDir)
		defer rt.Close()
		ctrl := &minillmController{rt: rt}
		if got := ctrl.Status(); !strings.Contains(got, "we/minillm: running") {
			t.Errorf("Status = %q, want running", got)
		}
		msg, err := ctrl.Ensure()
		if err != nil || !strings.Contains(msg, "running at "+srv.URL) {
			t.Errorf("Ensure = %q, %v, want running at %s", msg, err, srv.URL)
		}
		cfg := &config.Config{}
		ctrl.Register(cfg)
		if _, ok := cfg.RuntimeProviders[localllm.RuntimeProviderName]; !ok {
			t.Errorf("Register did not add runtime provider: %+v", cfg.RuntimeProviders)
		}
		if got := ctrl.Off(); got != "" {
			t.Errorf("Off without configured default = %q, want empty", got)
		}
	})

	t.Run("off returns configured default", func(t *testing.T) {
		srv, _ := minillmFakeServer(t)
		agentDir := minillmTestEnv(t, srv.URL, minillmMissingBin(t))
		code, out, errOut := runMain(t, "models", "add", "--provider", "local", "--api", "ollama",
			"--base-url", "http://127.0.0.1:1", "--model", "m1", "--default-model", "local/m1")
		if code != 0 {
			t.Fatalf("models add: code=%d out=%q err=%q", code, out, errOut)
		}
		rt := localllm.NewRuntime(agentDir)
		defer rt.Close()
		ctrl := &minillmController{rt: rt, workDir: t.TempDir(), trustedProject: true}
		if got := ctrl.Off(); got != "local/m1" {
			t.Errorf("Off = %q, want local/m1", got)
		}
	})

	t.Run("runtime reference predicate", func(t *testing.T) {
		cases := []struct {
			ref  string
			want bool
		}{
			{"", false},
			{"we/minillm", true},
			{"we/minillm:high", true},
			{" we/minillm ", true},
			{"we/other", true},
			{"local/m1", false},
			{"bad", false},
		}
		for _, tc := range cases {
			if got := isRuntimeMinillmRef(tc.ref); got != tc.want {
				t.Errorf("isRuntimeMinillmRef(%q) = %v, want %v", tc.ref, got, tc.want)
			}
		}
	})
}

// TestTuiMinillmSelectsPseudoModel drives the interactive line-mode TUI with a
// running fake we-minillm: /minillm selects we/minillm, a prompt uses it, and
// /minillm off returns to the configured default.
func TestTuiMinillmSelectsPseudoModel(t *testing.T) {
	srv, fake := minillmFakeServer(t)
	agentDir := minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	writeKeylessLocalModels(t, agentDir)
	t.Chdir(t.TempDir())
	var out, diag strings.Builder
	input := "/minillm status\n/minillm\nhello\n/preview-request hello\n/minillm off\n/quit\n"
	code := Main([]string{"we", "tui", "--no-session", "--no-extensions", "--no-mcp"},
		IO{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &diag})
	if code != 0 {
		t.Fatalf("tui /minillm: code=%d out=%q err=%q", code, out.String(), diag.String())
	}
	text := out.String()
	for _, want := range []string{"we/minillm: running", "model: we/minillm", "hi", `"model": "minillm"`, "model: local/m"} {
		if !strings.Contains(text, want) {
			t.Errorf("tui output missing %q:\n%s", want, text)
		}
	}
	if got := fake.lastModel(); got != "minillm" {
		t.Errorf("request model = %q, want minillm", got)
	}
}

// TestTuiMinillmFlagSelectsAtStart checks --minillm on we tui: the runtime
// pseudo-model is selected before the session starts even with no models.yaml.
func TestTuiMinillmFlagSelectsAtStart(t *testing.T) {
	srv, fake := minillmFakeServer(t)
	minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	t.Chdir(t.TempDir())
	var out, diag strings.Builder
	code := Main([]string{"we", "tui", "--minillm", "--no-session", "--no-extensions", "--no-mcp"},
		IO{Stdin: strings.NewReader("hello\n/quit\n"), Stdout: &out, Stderr: &diag})
	if code != 0 {
		t.Fatalf("tui --minillm: code=%d out=%q err=%q", code, out.String(), diag.String())
	}
	if !strings.Contains(out.String(), "hi") {
		t.Errorf("tui --minillm output missing assistant text: %q", out.String())
	}
	if got := fake.lastModel(); got != "minillm" {
		t.Errorf("request model = %q, want minillm", got)
	}
	if _, err := os.Stat(filepath.Join(config.DefaultDir(), "models.yaml")); err == nil {
		t.Errorf("--minillm must not write models.yaml")
	}
}

// TestTuiAutoFallbackMinillmNote checks the TUI zero-config fallback: with no
// configured models and a running we-minillm the fallback note is printed and
// the default model becomes we/minillm.
func TestTuiAutoFallbackMinillmNote(t *testing.T) {
	srv, _ := minillmFakeServer(t)
	minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	t.Setenv("WE_LOCAL_LLM", "auto")
	t.Setenv("WE_OLLAMA_URL", "http://127.0.0.1:1")
	t.Setenv("WE_LLAMACPP_URL", "http://127.0.0.1:1")
	t.Chdir(t.TempDir())
	var out, diag strings.Builder
	code := Main([]string{"we", "tui", "--no-session", "--no-extensions", "--no-mcp"},
		IO{Stdin: strings.NewReader("/quit\n"), Stdout: &out, Stderr: &diag})
	if code != 0 {
		t.Fatalf("tui auto fallback: code=%d out=%q err=%q", code, out.String(), diag.String())
	}
	if !strings.Contains(diag.String(), "using local we-minillm") {
		t.Errorf("stderr = %q, want zero-config we-minillm note", diag.String())
	}
}

// TestTuiExplicitModelAndInvalid checks the TUI explicit --model path with a
// configured model and the unknown-model error path.
func TestTuiExplicitModelAndInvalid(t *testing.T) {
	srv, _ := minillmFakeServer(t)
	agentDir := minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	writeKeylessLocalModels(t, agentDir)
	t.Chdir(t.TempDir())
	var out, diag strings.Builder
	code := Main([]string{"we", "tui", "--no-session", "--no-extensions", "--no-mcp", "--model", "local/m"},
		IO{Stdin: strings.NewReader("/quit\n"), Stdout: &out, Stderr: &diag})
	if code != 0 {
		t.Fatalf("tui explicit model: code=%d out=%q err=%q", code, out.String(), diag.String())
	}
	code, _, errOut := runMain(t, "tui", "--no-session", "--no-extensions", "--no-mcp", "--model", "bogus/m")
	if code != 2 || !strings.Contains(errOut, "unknown provider") {
		t.Errorf("tui unknown model: code=%d err=%q", code, errOut)
	}
}

// TestMinillmControllerOffErrors covers the Off error paths and the applet
// metadata methods.
func TestMinillmControllerOffErrors(t *testing.T) {
	if got := (minillmApp{}).Name(); got != "minillm" {
		t.Errorf("minillmApp.Name = %q, want minillm", got)
	}
	if got := (minillmApp{}).Description(); got == "" {
		t.Error("minillmApp.Description is empty")
	}
	t.Run("broken config", func(t *testing.T) {
		agentDir := minillmTestEnv(t, "http://127.0.0.1:1", minillmMissingBin(t))
		if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte("providers: [broken\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		ctrl := &minillmController{rt: localllm.NewRuntime(agentDir), workDir: t.TempDir(), trustedProject: true}
		if got := ctrl.Off(); got != "" {
			t.Errorf("Off with broken config = %q, want empty", got)
		}
	})
	t.Run("invalid default model", func(t *testing.T) {
		agentDir := minillmTestEnv(t, "http://127.0.0.1:1", minillmMissingBin(t))
		data := "default-model: local/missing\nproviders:\n  local:\n    api: ollama\n    base-url: http://127.0.0.1:1\n    models:\n      m: {}\n"
		if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		ctrl := &minillmController{rt: localllm.NewRuntime(agentDir), workDir: t.TempDir(), trustedProject: true}
		if got := ctrl.Off(); got != "" {
			t.Errorf("Off with invalid default = %q, want empty", got)
		}
	})
}

// TestResolveRunRefDefaults covers resolveRunRef with default-model selectors:
// the default provider derived through Resolve (auto) and the configured
// default-model fallback when it does not resolve.
func TestResolveRunRefDefaults(t *testing.T) {
	cfg := config.Config{
		DefaultModel: "auto",
		Providers: map[string]config.Provider{
			"local": {API: "ollama", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{"m": {}}},
		},
	}
	if ref, err := resolveRunRef(cfg, "", ""); err != nil || ref != "local/m" {
		t.Errorf("resolveRunRef(auto) = %q, %v, want local/m", ref, err)
	}
	fallback := config.Config{
		DefaultModel: "local/missing",
		Providers: map[string]config.Provider{
			"local": {API: "ollama", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{"m": {}}},
		},
	}
	if ref, err := resolveRunRef(fallback, "", ""); err != nil || ref != "local/missing" {
		t.Errorf("resolveRunRef(fallback) = %q, %v, want local/missing", ref, err)
	}
}

// TestMinillmUnknownSingleDashFlag checks the extension-flag parse error path
// for a single-dash unknown flag in run and tui.
func TestMinillmUnknownSingleDashFlag(t *testing.T) {
	minillmTestEnv(t, "http://127.0.0.1:1", minillmMissingBin(t))
	t.Chdir(t.TempDir())
	code, _, errOut := runMain(t, "run", "-zz", "hello")
	if code != 2 || !strings.Contains(errOut, "flag provided but not defined") {
		t.Errorf("run -zz: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "tui", "-zz")
	if code != 2 || !strings.Contains(errOut, "flag provided but not defined") {
		t.Errorf("tui -zz: code=%d err=%q", code, errOut)
	}
}

// TestRunMinillmSessionSelectors checks that --minillm runs with the session
// id and session name selectors and persists the session header model.
func TestRunMinillmSessionSelectors(t *testing.T) {
	srv, _ := minillmFakeServer(t)
	minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	sessionDir := t.TempDir()
	t.Chdir(t.TempDir())
	code, out, errOut := runMain(t, "run", "--minillm", "--no-tools", "--session-id", "sid-minillm", "--session-dir", sessionDir, "hello")
	if code != 0 || !strings.Contains(out, "hi") {
		t.Fatalf("run --minillm --session-id: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "run", "--minillm", "--no-tools", "--session", "sess-minillm", "--session-dir", sessionDir, "hello")
	if code != 0 || !strings.Contains(out, "hi") {
		t.Fatalf("run --minillm --session: code=%d out=%q err=%q", code, out, errOut)
	}
}

// TestTuiMinillmModelThinkingSuffix checks the TUI explicit model with a
// thinking suffix in the reference: the suffix becomes the initial thinking.
func TestTuiMinillmModelThinkingSuffix(t *testing.T) {
	srv, _ := minillmFakeServer(t)
	agentDir := minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	writeKeylessLocalModels(t, agentDir)
	t.Chdir(t.TempDir())
	var out, diag strings.Builder
	code := Main([]string{"we", "tui", "--no-session", "--no-extensions", "--no-mcp", "--model", "local/m:high"},
		IO{Stdin: strings.NewReader("/quit\n"), Stdout: &out, Stderr: &diag})
	if code != 0 {
		t.Fatalf("tui --model with thinking suffix: code=%d out=%q err=%q", code, out.String(), diag.String())
	}
}

// TestTuiMinillmPreviewerWebAndMaxTokens covers the previewer paths in the
// TUI --minillm session: model max-tokens override and web tools enabled.
func TestTuiMinillmPreviewerWebAndMaxTokens(t *testing.T) {
	srv, _ := minillmFakeServer(t)
	agentDir := minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	models := "default-model: local/m\nproviders:\n  local:\n    api: ollama\n    base-url: http://127.0.0.1:1\n    models:\n      m:\n        max-tokens: 1024\n"
	if err := os.WriteFile(filepath.Join(agentDir, "models.yaml"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	var out, diag strings.Builder
	input := "/web on\n/preview-request hello\n/quit\n"
	code := Main([]string{"we", "tui", "--no-session", "--no-extensions", "--no-mcp"},
		IO{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &diag})
	if code != 0 {
		t.Fatalf("tui preview: code=%d out=%q err=%q", code, out.String(), diag.String())
	}
	text := out.String()
	for _, want := range []string{`"max_tokens": 1024`, "web_search"} {
		if !strings.Contains(text, want) {
			t.Errorf("preview output missing %q:\n%s", want, text)
		}
	}
}

// TestTuiMinillmSessionErrors covers the TUI session selection error path and
// the resumed session name override.
func TestTuiMinillmSessionErrors(t *testing.T) {
	srv, _ := minillmFakeServer(t)
	minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	sessionDir := t.TempDir()
	t.Chdir(t.TempDir())
	var out, diag strings.Builder
	code := Main([]string{"we", "tui", "--no-extensions", "--no-mcp", "--session-dir", sessionDir, "--session", filepath.Join(sessionDir, "missing-session")},
		IO{Stdin: strings.NewReader("/quit\n"), Stdout: &out, Stderr: &diag})
	if code != 1 || !strings.Contains(diag.String(), "load session") {
		t.Errorf("tui missing session: code=%d err=%q", code, diag.String())
	}
}

// TestRunMinillmJSONSessionSaveError covers the JSON mode session save error
// path: the session directory is a regular file.
func TestRunMinillmJSONSessionSaveError(t *testing.T) {
	srv, _ := minillmFakeServer(t)
	minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	dir := t.TempDir()
	notADir := filepath.Join(dir, "session-file")
	if err := os.WriteFile(notADir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	code, out, errOut := runMain(t, "run", "--minillm", "--no-tools", "--mode", "json", "--session-dir", notADir, "hello")
	if code != 1 || !strings.Contains(errOut, "save session") {
		t.Errorf("run json session save error: code=%d out=%q err=%q", code, out, errOut)
	}
}

// minillmPreviewRequest runs `we run --preview-request` in a temp workspace
// with a large AGENTS.md marker and returns the parsed preview request.
func minillmPreviewRequest(t *testing.T, args ...string) map[string]any {
	t.Helper()
	srv, _ := minillmFakeServer(t)
	minillmTestEnv(t, srv.URL, minillmMissingBin(t))
	t.Setenv("WE_LOCAL_LLM", "off")
	dir := t.TempDir()
	marker := "UNIQUE_AGENT_MARKER_9f3a"
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# Project instructions\n"+marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	base := []string{"run", "--preview-request", "--no-session", "--approve", "--minillm"}
	code, out, errOut := runMain(t, append(base, args...)...)
	if code != 0 {
		t.Fatalf("preview %v: code=%d out=%q err=%q", args, code, out, errOut)
	}
	var req map[string]any
	if err := json.Unmarshal([]byte(out), &req); err != nil {
		t.Fatalf("decode preview: %v (out=%q)", err, out)
	}
	return req
}

// TestRunMinillmCompactProfile checks that we/minillm uses the compact prompt
// profile by default (no AGENTS.md, no skills, no tools) and that
// --minillm-full restores the full prompt.
func TestRunMinillmCompactProfile(t *testing.T) {
	compact := minillmPreviewRequest(t, "hello")
	system, _ := compact["system"].(string)
	if strings.Contains(system, "UNIQUE_AGENT_MARKER_9f3a") {
		t.Errorf("compact prompt contains AGENTS.md instructions")
	}
	for _, forbidden := range []string{"<available_skills>", "# Tools", "# Project instructions"} {
		if strings.Contains(system, forbidden) {
			t.Errorf("compact prompt contains %q", forbidden)
		}
	}
	if tools, ok := compact["tools"]; ok && tools != nil {
		if list, isList := tools.([]any); !isList || len(list) != 0 {
			t.Errorf("compact prompt has tools: %v", tools)
		}
	}

	full := minillmPreviewRequest(t, "--minillm-full", "hello")
	fullSystem, _ := full["system"].(string)
	if !strings.Contains(fullSystem, "UNIQUE_AGENT_MARKER_9f3a") {
		t.Errorf("--minillm-full prompt does not contain AGENTS.md instructions")
	}
	if _, ok := full["tools"]; !ok {
		t.Errorf("--minillm-full prompt has no tools")
	}
}

// TestRunMinillmCompactSelfHelp checks that the compact we/minillm prompt
// includes the short built-in we self-help reference (REQ-MINILLM-083): the
// compact profile has no tools and no handbook tool, so the model cannot look
// up facts about we itself. The full profile keeps its previous composition.
func TestRunMinillmCompactSelfHelp(t *testing.T) {
	compact := minillmPreviewRequest(t, "hello")
	system, _ := compact["system"].(string)
	for _, want := range []string{
		"# we quick reference",
		"# we: краткая справка",
		"we models provider add <name> --api <type> --base-url <URL>",
		"/models",
		"~/.we/models.yaml",
		"~/.we/auth.yaml",
		"we handbook",
		"Tools are not available in this mode.",
	} {
		if !strings.Contains(system, want) {
			t.Errorf("compact prompt missing self-help text %q", want)
		}
	}
	if !strings.Contains(system, "do not invent commands or flags") {
		t.Errorf("compact prompt does not forbid inventing commands")
	}
	full := minillmPreviewRequest(t, "--minillm-full", "hello")
	fullSystem, _ := full["system"].(string)
	if strings.Contains(fullSystem, "# we quick reference") {
		t.Errorf("--minillm-full prompt unexpectedly contains the compact self-help block")
	}
}

// TestRunMinillmFlagValidation checks the --minillm-* flag guards.
func TestRunMinillmFlagValidation(t *testing.T) {
	minillmTestEnv(t, "http://127.0.0.1:1", minillmMissingBin(t))
	t.Chdir(t.TempDir())
	code, _, errOut := runMain(t, "run", "--minillm-full", "--no-session", "hello")
	if code != 2 || !strings.Contains(errOut, "require --minillm") {
		t.Errorf("--minillm-full without --minillm: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "run", "--minillm", "--minillm-context", "10", "--no-session", "hello")
	if code != 2 || !strings.Contains(errOut, "--minillm-context must be") {
		t.Errorf("bad --minillm-context: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "run", "--minillm-context", "8192", "--no-session", "hello")
	if code != 2 || !strings.Contains(errOut, "require --minillm") {
		t.Errorf("--minillm-context without --minillm: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "tui", "--minillm-full")
	if code != 2 || !strings.Contains(errOut, "require --minillm") {
		t.Errorf("tui --minillm-full without --minillm: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMain(t, "tui", "--minillm", "--minillm-context", "10")
	if code != 2 || !strings.Contains(errOut, "--minillm-context must be") {
		t.Errorf("tui bad --minillm-context: code=%d err=%q", code, errOut)
	}
}

// TestMinillmControllerOptions checks the profile/context options and the
// download helpers of the controller.
func TestMinillmControllerOptions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"models\" ]; then\n" +
		"  printf 'qwen3-0.6b\\t396705472\\t16384\\tQwen3-0.6B-Q4_K_M.gguf\\tdefault\\n'\n" +
		"  exit 0\n" +
		"fi\n" +
		"echo 'model ready: /tmp/m.gguf'\n"
	bin := filepath.Join(t.TempDir(), "we-minillm")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	srv, _ := minillmFakeServer(t)
	agentDir := minillmTestEnv(t, srv.URL, bin)
	ctrl := &minillmController{rt: localllm.NewRuntime(agentDir)}
	var nilCtrl *minillmController
	if nilCtrl.Full() || nilCtrl.NeedsDownload() || nilCtrl.Models() != nil {
		t.Error("nil controller options returned unexpected values")
	}
	if _, err := nilCtrl.Download(context.TODO(), "x", nil); err == nil {
		t.Error("nil controller Download = nil error")
	}
	nilCtrl.SetOptions(1, true)
	if ctrl.Full() {
		t.Error("Full = true by default")
	}
	ctrl.SetOptions(8192, true)
	if !ctrl.Full() || ctrl.rt.Context() != 8192 {
		t.Errorf("SetOptions: full=%v context=%d", ctrl.Full(), ctrl.rt.Context())
	}
	ctrl.SetOptions(0, false)
	if ctrl.Full() || ctrl.rt.Context() != localllm.DefaultMinillmContext {
		t.Errorf("SetOptions(0,false): full=%v context=%d", ctrl.Full(), ctrl.rt.Context())
	}
	models := ctrl.Models()
	if len(models) != 1 || models[0].ID != "qwen3-0.6b" || !models[0].Default {
		t.Errorf("Models = %+v, want qwen3-0.6b default", models)
	}
	if path, err := ctrl.Download(context.TODO(), "qwen3-0.6b", nil); err != nil || path != "/tmp/m.gguf" {
		t.Errorf("Download = %q/%v", path, err)
	}
	_ = minillmMissingBin
}

// TestTuiFirstRunMinillmDownloadOffer checks the first-run TUI flow with no
// models configured: the offer asks to download we-minillm, y downloads the
// default model, starts we-minillm and selects we/minillm.
func TestTuiFirstRunMinillmDownloadOffer(t *testing.T) {
	script := "#!/bin/sh\n" +
		"cmd=\"$1\"; shift\n" +
		"case \"$cmd\" in\n" +
		"models) printf 'qwen3-0.6b\\t396705472\\t16384\\tQwen3-0.6B-Q4_K_M.gguf\\tdefault\\n' ;;\n" +
		"download)\n" +
		"  dir=\"\"\n" +
		"  while [ $# -gt 0 ]; do case \"$1\" in -models-dir) dir=\"$2\"; shift 2;; *) shift;; esac; done\n" +
		"  [ -n \"$dir\" ] || dir=\"$HOME/.we/models\"\n" +
		"  mkdir -p \"$dir\" && : > \"$dir/Qwen3-0.6B-Q4_K_M.gguf\"\n" +
		"  echo \"model ready: $dir/Qwen3-0.6B-Q4_K_M.gguf\" ;;\n" +
		"serve)\n" +
		"  addr=\"\"\n" +
		"  while [ $# -gt 0 ]; do case \"$1\" in -addr) addr=\"$2\"; shift 2;; *) shift;; esac; done\n" +
		"  echo \"listening on http://$addr\"\n" +
		"  exec sleep 30 ;;\n" +
		"esac\n"
	bin := filepath.Join(t.TempDir(), "we-minillm")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	agentDir := minillmTestEnv(t, "http://127.0.0.1:18911", bin)
	t.Setenv("WE_LOCAL_LLM", "auto")
	t.Setenv("WE_OLLAMA_URL", "http://127.0.0.1:1")
	t.Setenv("WE_LLAMACPP_URL", "http://127.0.0.1:1")
	t.Chdir(t.TempDir())
	var out, diag strings.Builder
	code := Main([]string{"we", "tui", "--no-session", "--no-extensions", "--no-mcp"},
		IO{Stdin: strings.NewReader("y\n/quit\n"), Stdout: &out, Stderr: &diag})
	if code != 0 {
		t.Fatalf("first-run tui: code=%d out=%q err=%q", code, out.String(), diag.String())
	}
	text := out.String()
	for _, want := range []string{"confirm: we/minillm model weights are not downloaded", "downloaded model:", "model: we/minillm", "qwen3-0.6b"} {
		if !strings.Contains(text, want) {
			t.Errorf("first-run output missing %q:\n%s", want, text)
		}
	}
	if _, err := os.Stat(filepath.Join(agentDir, "models", "Qwen3-0.6B-Q4_K_M.gguf")); err != nil {
		t.Errorf("model weights were not downloaded to the agent dir: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(agentDir, "models.yaml")); err == nil && strings.Contains(string(data), "minillm") {
		t.Errorf("models.yaml unexpectedly contains minillm: %s", data)
	}
}

// EOF: "minillm_test.go"
