// File: "default_model_test.go"

package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

func TestConfigCLIDefaultModelSpecialValues(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p1": {API: llm.APIOllama, BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{"m1": {}, "m2": {}}},
	}
	cfg.DefaultModel = "p1/m1"
	if err := config.Save(filepath.Join(dir, "config.yaml"), cfg, false); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"last", "default", "auto"} {
		code, out, errOut := runMainWithIO(t, "", "config", "models", "model", "default", value)
		if code != 0 || !strings.Contains(out, "default-model: "+value) {
			t.Fatalf("config model default %s: code=%d out=%q err=%q", value, code, out, errOut)
		}
		code, out, errOut = runMainWithIO(t, "", "config", "get", "models:default-model")
		if code != 0 || strings.TrimSpace(out) != value {
			t.Fatalf("config get default-model after %s: code=%d out=%q err=%q", value, code, out, errOut)
		}
	}
	code, out, errOut := runMainWithIO(t, "", "config", "set", "models:default-model", "last")
	if code != 0 || !strings.Contains(out, "default-model: last") {
		t.Fatalf("config set default-model last: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "models", "model", "default", "bogus")
	if code == 0 || !strings.Contains(errOut, "last, default, or auto") {
		t.Fatalf("invalid default-model: code=%d err=%q", code, errOut)
	}
}

func TestResolveRunRefSpecialDefaults(t *testing.T) {
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p1": {API: llm.APIOllama, BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{"m1": {}, "m2": {}}},
		"p2": {API: llm.APIOllama, BaseURL: "http://127.0.0.1:2", Models: map[string]config.Model{"a": {}}},
	}
	if err := cfg.SetDefaultModel("p1/m2"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.SetDefaultModel("last"); err != nil {
		t.Fatal(err)
	}
	cfg.LastModel = "p2/a"
	if ref, err := resolveRunRef(cfg, "", ""); err != nil || ref != "p2/a" {
		t.Errorf("last run ref = %q err=%v", ref, err)
	}
	if ref, err := resolveRunRef(cfg, "", "m1"); err != nil || ref != "p1/m1" {
		t.Errorf("explicit model run ref = %q err=%v", ref, err)
	}
	if err := cfg.SetDefaultModel("auto"); err != nil {
		t.Fatal(err)
	}
	if ref, err := resolveRunRef(cfg, "", ""); err != nil || ref != "p1/m1" {
		t.Errorf("auto run ref = %q err=%v", ref, err)
	}
	if err := cfg.SetDefaultModel("default"); err != nil {
		t.Fatal(err)
	}
	if ref, err := resolveRunRef(cfg, "", ""); err != nil || ref != "p1/m2" {
		t.Errorf("default run ref = %q err=%v", ref, err)
	}
}

func TestRunRecordsLastModelAndUsesLastSelector(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("MOCK_API_KEY", "")
	var gotModels []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if m, ok := req["model"].(string); ok {
			gotModels = append(gotModels, m)
		}
		_, _ = w.Write([]byte(`{"id":"chatcmpl","model":"m","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()
	code, out, errOut := runMainWithIO(t, "", "config", "models", "add",
		"--provider", "mock", "--api", "openai-completions",
		"--base-url", srv.URL+"/v1", "--model", "m1")
	if code != 0 {
		t.Fatalf("wizard: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "model", "add", "mock", "m2")
	if code != 0 {
		t.Fatalf("model add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "models", "model", "default", "last")
	if code != 0 || !strings.Contains(out, "default-model: last") {
		t.Fatalf("default last: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "run", "--no-session", "--model", "mock/m2", "hi")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("explicit run: code=%d out=%q err=%q", code, out, errOut)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "models.yaml"))
	if !strings.Contains(string(raw), "last-model: mock/m2") {
		t.Errorf("last-model not persisted:\n%s", raw)
	}
	code, out, errOut = runMainWithIO(t, "", "run", "--no-session", "hi again")
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("last-default run: code=%d out=%q err=%q", code, out, errOut)
	}
	if len(gotModels) != 2 || gotModels[0] != "m2" || gotModels[1] != "m2" {
		t.Errorf("requested models = %v, want [m2 m2]", gotModels)
	}
}

// EOF: "default_model_test.go"
