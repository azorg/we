// File: "multi_provider_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func runMainWithIO(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Main(append([]string{"we"}, args...), IO{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errOut})
	return code, out.String(), errOut.String()
}

func TestConfigModelAcceptsTokenSizeSuffixes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	code, out, errOut := runMainWithIO(t, "", "config", "models", "provider", "add", "local", "--api", "ollama", "--base-url", "http://127.0.0.1:11434")
	if code != 0 {
		t.Fatalf("provider add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "model", "add", "local", "m1", "--context-window", "130k", "--max-tokens", "32K")
	if code != 0 {
		t.Fatalf("model add with suffixes: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Providers["local"].Models["m1"]
	if m.ContextWindow != 130000 || m.MaxTokens != 32000 {
		t.Fatalf("suffix model limits = %+v", m)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "add", "--provider", "local", "--model", "m2", "--context-window", "1M", "--max-tokens", "16k")
	if code != 0 {
		t.Fatalf("wizard with suffixes: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	m = cfg.Providers["local"].Models["m2"]
	if m.ContextWindow != 1000000 || m.MaxTokens != 16000 {
		t.Fatalf("wizard suffix model limits = %+v", m)
	}
}

func Test_Main_ConfigWizardModelsAndCRUD(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	code, out, errOut := runMainWithIO(t, "wizard-secret\n",
		"config", "models", "add",
		"--provider", "local",
		"--api", "ollama",
		"--base-url", "http://127.0.0.1:11434",
		"--model", "llama3.1",
		"--name", "Llama 3.1",
		"--context-window", "131072",
		"--tools",
		"--api-key-stdin",
	)
	if code != 0 {
		t.Fatalf("wizard: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(out, "wizard-secret") || strings.Contains(errOut, "wizard-secret") {
		t.Errorf("wizard leaked API key: out=%q err=%q", out, errOut)
	}
	if !strings.Contains(out, "default=local/llama3.1") {
		t.Errorf("wizard output = %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); !os.IsNotExist(err) {
		t.Errorf("wizard created config.yaml (err=%v)", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if err != nil {
		t.Fatalf("read models: %v", err)
	}
	if strings.Contains(string(raw), "wizard-secret") {
		t.Errorf("API key leaked into models file:\n%s", raw)
	}
	info, err := os.Stat(config.AuthPath(dir))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("auth file info=%v err=%v", info, err)
	}
	if filepath.Base(config.AuthPath(dir)) != "auth.yaml" {
		t.Errorf("new auth store = %s, want auth.yaml", config.AuthPath(dir))
	}

	code, out, errOut = runMainWithIO(t, "", "config", "models", "list")
	if code != 0 || !strings.Contains(out, "local/llama3.1") || !strings.Contains(out, "ollama") {
		t.Fatalf("models: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "list", "--provider", "local", "--json")
	if code != 0 {
		t.Fatalf("models --json: code=%d err=%q", code, errOut)
	}
	var entries []config.ModelEntry
	if err := json.Unmarshal([]byte(out), &entries); err != nil || len(entries) != 1 {
		t.Errorf("models json = %q err=%v entries=%d", out, err, len(entries))
	}

	code, out, errOut = runMainWithIO(t, "", "config", "models", "provider", "list", "--json")
	if code != 0 || !strings.Contains(out, `"name": "local"`) {
		t.Fatalf("provider list: code=%d out=%q err=%q", code, out, errOut)
	}

	code, out, errOut = runMainWithIO(t, "", "config", "models", "model", "add", "local", "qwen2.5", "--tools", "--max-tokens", "4096")
	if code != 0 {
		t.Fatalf("model add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "model", "edit", "local", "qwen2.5", "--context-window", "32000")
	if code != 0 {
		t.Fatalf("model edit: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.Load(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	m := cfg.Providers["local"].Models["qwen2.5"]
	if m.ContextWindow != 32000 || !m.Tools || m.MaxTokens != 4096 {
		t.Errorf("edited model = %+v", m)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "model", "default", "local/qwen2.5")
	if code != 0 || !strings.Contains(out, "default-model: local/qwen2.5") {
		t.Fatalf("model default: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, _ = runMainWithIO(t, "", "config", "models", "model", "remove", "local", "qwen2.5")
	if code != 1 {
		t.Errorf("removing default model code = %d, want 1", code)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "models", "model", "default", "local/llama3.1")
	if code != 0 {
		t.Fatalf("restore default: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "models", "model", "remove", "local", "qwen2.5")
	if code != 0 {
		t.Fatalf("remove model: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "provider", "add", "mock", "--api", "openai-completions", "--base-url", "http://127.0.0.1:9999/v1")
	if code != 0 {
		t.Fatalf("provider add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "provider", "edit", "mock", "--api-key-env", "MOCK_API_KEY")
	if code != 0 {
		t.Fatalf("provider edit: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, _ = config.Load(filepath.Join(dir, "config.yaml"))
	if cfg.Providers["mock"].APIKeyEnv != "MOCK_API_KEY" || cfg.Providers["mock"].API != configAPI("openai-completions") {
		t.Errorf("edited provider = %+v", cfg.Providers["mock"])
	}
	code, _, _ = runMainWithIO(t, "", "config", "models", "provider", "remove", "local")
	if code != 1 {
		t.Errorf("removing default provider code = %d, want 1", code)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "models", "provider", "remove", "mock")
	if code != 0 {
		t.Fatalf("provider remove: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "models", "model", "add", "local", "bad", "--max-tokens", "-5")
	if code != 1 {
		t.Errorf("invalid model max-tokens: code=%d err=%q", code, errOut)
	}
}

func configAPI(v string) string {
	if api, ok := normalizeAPITest(v); ok {
		return api
	}
	return v
}

func normalizeAPITest(v string) (string, bool) {
	switch v {
	case "openai-completions":
		return "openai-completions", true
	}
	return "", false
}

func Test_Main_RunConfiguredProviderAndUnknownModel(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	var gotPath string
	var gotReq map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		_, _ = w.Write([]byte(`{"id":"chatcmpl","model":"m1","choices":[{"message":{"role":"assistant","content":"mock answer"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()
	code, out, errOut := runMainWithIO(t, "", "config", "models", "add",
		"--provider", "mock", "--api", "openai-completions",
		"--base-url", srv.URL+"/v1", "--model", "m1",
		"--api-key-env", "MOCK_API_KEY")
	if code != 0 {
		t.Fatalf("wizard: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "run", "--no-session", "--model", "mock/m1", "hello")
	if code != 0 || strings.TrimSpace(out) != "mock answer" {
		t.Fatalf("run mock/m1: code=%d out=%q err=%q", code, out, errOut)
	}
	if gotPath != "/v1/chat/completions" || gotReq["model"] != "m1" {
		t.Errorf("provider request: path=%q body=%+v", gotPath, gotReq)
	}
	code, _, errOut = runMainWithIO(t, "", "run", "--no-session", "--model", "mock/unknown-model", "hello")
	if code != 2 || !strings.Contains(errOut, "unknown model") {
		t.Errorf("unknown model: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "run", "--no-session", "--provider", "nope", "--model", "x", "hello")
	if code != 2 || !strings.Contains(errOut, "unknown provider") {
		t.Errorf("unknown provider: code=%d err=%q", code, errOut)
	}
	// default-model resolution (wizard set it).
	code, out, errOut = runMainWithIO(t, "", "run", "--no-session", "hello again")
	if code != 0 || strings.TrimSpace(out) != "mock answer" {
		t.Fatalf("run default: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "multi_provider_test.go"
