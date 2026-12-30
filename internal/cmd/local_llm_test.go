// File: "local_llm_test.go"

package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

// localOllamaTestServer emulates Ollama /api/tags with a fixed body and status
// and counts requests.
func localOllamaTestServer(t *testing.T, body string, status int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/api/tags" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// localOpenAITestServer emulates an OpenAI-compatible /v1/models endpoint and
// counts requests.
func localOpenAITestServer(t *testing.T, body string, status int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// TestLocalLLMMode checks normalization of the WE_LOCAL_LLM environment value.
func TestLocalLLMMode(t *testing.T) {
	cases := []struct {
		env  string
		want string
	}{
		{env: "", want: "auto"},
		{env: "auto", want: "auto"},
		{env: " on ", want: "auto"},
		{env: "1", want: "auto"},
		{env: "true", want: "auto"},
		{env: "yes", want: "auto"},
		{env: "unknown-value", want: "auto"},
		{env: "off", want: "off"},
		{env: " OFF ", want: "off"},
		{env: "0", want: "off"},
		{env: "false", want: "off"},
		{env: "no", want: "off"},
		{env: "disabled", want: "off"},
		{env: "ollama", want: "ollama"},
		{env: "Ollama", want: "ollama"},
		{env: "llamacpp", want: "llamacpp"},
		{env: "llama.cpp", want: "llamacpp"},
		{env: "llama-cpp", want: "llamacpp"},
		{env: "openai", want: "llamacpp"},
		{env: "minillm", want: "minillm"},
		{env: "we-minillm", want: "minillm"},
	}
	for _, tc := range cases {
		t.Setenv("WE_LOCAL_LLM", tc.env)
		if got := localLLMMode(); got != tc.want {
			t.Errorf("localLLMMode() with WE_LOCAL_LLM=%q = %q, want %q", tc.env, got, tc.want)
		}
	}
}

// TestIsLoopbackURL checks the loopback URL predicate.
func TestIsLoopbackURL(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{raw: "http://localhost:11434", want: true},
		{raw: "http://LOCALHOST:11434", want: true},
		{raw: "http://127.0.0.1:11434", want: true},
		{raw: "http://127.0.0.2:1", want: true},
		{raw: "http://[::1]:8080", want: true},
		{raw: " http://127.0.0.1:8080 ", want: true},
		{raw: "http://10.0.0.1:11434", want: false},
		{raw: "http://192.168.1.5:8080/v1", want: false},
		{raw: "http://example.com:8080", want: false},
		{raw: "https://127.0.0.1:443", want: false},
		{raw: "ftp://localhost:21", want: false},
		{raw: "http://", want: false},
		{raw: "not a url", want: false},
		{raw: "://bad", want: false},
		{raw: "http://[::1", want: false},
		{raw: "", want: false},
	}
	for _, tc := range cases {
		if got := isLoopbackURL(tc.raw); got != tc.want {
			t.Errorf("isLoopbackURL(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

// TestProbeOllama checks the Ollama /api/tags discovery probe.
func TestProbeOllama(t *testing.T) {
	t.Run("tools and context length", func(t *testing.T) {
		body := `{"models":[{"name":"qwen3:0.6b","model":"qwen3:0.6b","context_length":4096,"capabilities":["completion"," TOOLS "]}]}`
		srv, _ := localOllamaTestServer(t, body, http.StatusOK)
		found := probeOllama(srv.URL)
		if found == nil {
			t.Fatal("probeOllama returned nil")
		}
		if found.api != llm.APIOllama {
			t.Errorf("api = %q, want %q", found.api, llm.APIOllama)
		}
		if found.baseURL != srv.URL {
			t.Errorf("baseURL = %q, want %q", found.baseURL, srv.URL)
		}
		if found.model != "qwen3:0.6b" {
			t.Errorf("model = %q, want qwen3:0.6b", found.model)
		}
		if found.contextWindow != 4096 {
			t.Errorf("contextWindow = %d, want 4096", found.contextWindow)
		}
		if !found.tools {
			t.Error("tools = false, want true")
		}
		if found.source != "ollama" {
			t.Errorf("source = %q, want ollama", found.source)
		}
	})

	t.Run("trailing slash trimmed", func(t *testing.T) {
		srv, _ := localOllamaTestServer(t, `{"models":[{"model":"m"}]}`, http.StatusOK)
		found := probeOllama(srv.URL + "/")
		if found == nil {
			t.Fatal("probeOllama returned nil")
		}
		if found.baseURL != srv.URL {
			t.Errorf("baseURL = %q, want trimmed %q", found.baseURL, srv.URL)
		}
	})

	t.Run("name fallback and default context", func(t *testing.T) {
		srv, _ := localOllamaTestServer(t, `{"models":[{"name":"llama3"}]}`, http.StatusOK)
		found := probeOllama(srv.URL)
		if found == nil {
			t.Fatal("probeOllama returned nil")
		}
		if found.model != "llama3" {
			t.Errorf("model = %q, want llama3", found.model)
		}
		if found.contextWindow != 8192 {
			t.Errorf("contextWindow = %d, want default 8192", found.contextWindow)
		}
		if found.tools {
			t.Error("tools = true, want false without tools capability")
		}
	})

	t.Run("model field preferred over name", func(t *testing.T) {
		srv, _ := localOllamaTestServer(t, `{"models":[{"name":"display-name","model":"real-model","context_length":2048,"capabilities":["vision"]}]}`, http.StatusOK)
		found := probeOllama(srv.URL)
		if found == nil {
			t.Fatal("probeOllama returned nil")
		}
		if found.model != "real-model" {
			t.Errorf("model = %q, want real-model", found.model)
		}
		if found.contextWindow != 2048 {
			t.Errorf("contextWindow = %d, want 2048", found.contextWindow)
		}
		if found.tools {
			t.Error("tools = true, want false for vision-only capabilities")
		}
	})

	t.Run("empty models", func(t *testing.T) {
		srv, _ := localOllamaTestServer(t, `{"models":[]}`, http.StatusOK)
		if found := probeOllama(srv.URL); found != nil {
			t.Errorf("probeOllama = %+v, want nil for empty models", found)
		}
	})

	t.Run("blank names", func(t *testing.T) {
		srv, _ := localOllamaTestServer(t, `{"models":[{"name":" ","model":""}]}`, http.StatusOK)
		if found := probeOllama(srv.URL); found != nil {
			t.Errorf("probeOllama = %+v, want nil for blank names", found)
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		srv, _ := localOllamaTestServer(t, `{bad`, http.StatusOK)
		if found := probeOllama(srv.URL); found != nil {
			t.Errorf("probeOllama = %+v, want nil for malformed json", found)
		}
	})

	t.Run("non-200 status", func(t *testing.T) {
		srv, _ := localOllamaTestServer(t, `{"models":[{"model":"m"}]}`, http.StatusInternalServerError)
		if found := probeOllama(srv.URL); found != nil {
			t.Errorf("probeOllama = %+v, want nil for status 500", found)
		}
	})

	t.Run("non-loopback rejected without network", func(t *testing.T) {
		if found := probeOllama("http://192.0.2.1:11434"); found != nil {
			t.Errorf("probeOllama(non-loopback) = %+v, want nil", found)
		}
	})

	t.Run("unreachable loopback", func(t *testing.T) {
		if found := probeOllama("http://127.0.0.1:1"); found != nil {
			t.Errorf("probeOllama(unreachable) = %+v, want nil", found)
		}
	})
}

// TestProbeOpenAICompatible checks the OpenAI-compatible /models probe.
func TestProbeOpenAICompatible(t *testing.T) {
	t.Run("base without v1", func(t *testing.T) {
		srv, _ := localOpenAITestServer(t, `{"data":[{"id":"llama3"}]}`, http.StatusOK)
		found := probeOpenAICompatible(srv.URL, "llamacpp")
		if found == nil {
			t.Fatal("probeOpenAICompatible returned nil")
		}
		if found.api != llm.APIOpenAICompletions {
			t.Errorf("api = %q, want %q", found.api, llm.APIOpenAICompletions)
		}
		if found.baseURL != srv.URL+"/v1" {
			t.Errorf("baseURL = %q, want %q", found.baseURL, srv.URL+"/v1")
		}
		if found.model != "llama3" {
			t.Errorf("model = %q, want llama3", found.model)
		}
		if found.contextWindow != 8192 {
			t.Errorf("contextWindow = %d, want 8192", found.contextWindow)
		}
		if found.tools {
			t.Error("tools = true, want false")
		}
		if found.source != "llamacpp" {
			t.Errorf("source = %q, want llamacpp", found.source)
		}
	})

	t.Run("base already with v1", func(t *testing.T) {
		srv, _ := localOpenAITestServer(t, `{"data":[{"id":"qwen"}]}`, http.StatusOK)
		found := probeOpenAICompatible(srv.URL+"/v1", "custom")
		if found == nil {
			t.Fatal("probeOpenAICompatible returned nil")
		}
		if found.baseURL != srv.URL+"/v1" {
			t.Errorf("baseURL = %q, want %q", found.baseURL, srv.URL+"/v1")
		}
		if found.model != "qwen" {
			t.Errorf("model = %q, want qwen", found.model)
		}
		if found.source != "custom" {
			t.Errorf("source = %q, want custom", found.source)
		}
	})

	t.Run("trailing slash base", func(t *testing.T) {
		srv, _ := localOpenAITestServer(t, `{"data":[{"id":"m1"}]}`, http.StatusOK)
		found := probeOpenAICompatible(srv.URL+"/", "src")
		if found == nil {
			t.Fatal("probeOpenAICompatible returned nil")
		}
		if found.baseURL != srv.URL+"/v1" {
			t.Errorf("baseURL = %q, want %q", found.baseURL, srv.URL+"/v1")
		}
	})

	t.Run("empty data", func(t *testing.T) {
		srv, _ := localOpenAITestServer(t, `{"data":[]}`, http.StatusOK)
		if found := probeOpenAICompatible(srv.URL, "src"); found != nil {
			t.Errorf("probeOpenAICompatible = %+v, want nil for empty data", found)
		}
	})

	t.Run("blank id", func(t *testing.T) {
		srv, _ := localOpenAITestServer(t, `{"data":[{"id":"  "}]}`, http.StatusOK)
		if found := probeOpenAICompatible(srv.URL, "src"); found != nil {
			t.Errorf("probeOpenAICompatible = %+v, want nil for blank id", found)
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		srv, _ := localOpenAITestServer(t, `{bad`, http.StatusOK)
		if found := probeOpenAICompatible(srv.URL, "src"); found != nil {
			t.Errorf("probeOpenAICompatible = %+v, want nil for malformed json", found)
		}
	})

	t.Run("non-200 status", func(t *testing.T) {
		srv, _ := localOpenAITestServer(t, `{"data":[{"id":"m"}]}`, http.StatusServiceUnavailable)
		if found := probeOpenAICompatible(srv.URL, "src"); found != nil {
			t.Errorf("probeOpenAICompatible = %+v, want nil for status 503", found)
		}
	})

	t.Run("non-loopback rejected without network", func(t *testing.T) {
		if found := probeOpenAICompatible("http://192.0.2.1:8080/v1", "src"); found != nil {
			t.Errorf("probeOpenAICompatible(non-loopback) = %+v, want nil", found)
		}
	})

	t.Run("unreachable loopback", func(t *testing.T) {
		if found := probeOpenAICompatible("http://127.0.0.1:1", "src"); found != nil {
			t.Errorf("probeOpenAICompatible(unreachable) = %+v, want nil", found)
		}
	})
}

// TestApplyLocalLLMFallbackNilConfig checks the nil config guard.
func TestApplyLocalLLMFallbackNilConfig(t *testing.T) {
	note, cleanup := applyLocalLLMFallback(nil, t.TempDir(), false)
	if note != "" {
		t.Errorf("note = %q, want empty", note)
	}
	if cleanup == nil {
		t.Fatal("cleanup is nil")
	}
	cleanup()
}

// TestApplyLocalLLMFallbackDisabled checks that WE_LOCAL_LLM=off skips probing.
func TestApplyLocalLLMFallbackDisabled(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "off")
	srv, hits := localOllamaTestServer(t, `{"models":[{"model":"qwen3:0.6b"}]}`, http.StatusOK)
	t.Setenv("WE_OLLAMA_URL", srv.URL)
	cfg := &config.Config{DefaultModel: "keep/me"}
	note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), true)
	defer cleanup()
	if note != "" {
		t.Errorf("note = %q, want empty", note)
	}
	if hits.Load() != 0 {
		t.Errorf("ollama probed %d times while disabled", hits.Load())
	}
	if cfg.DefaultModel != "keep/me" {
		t.Errorf("DefaultModel = %q, want keep/me", cfg.DefaultModel)
	}
	if _, exists := cfg.Providers[localLLMProviderName]; exists {
		t.Error("local provider registered while disabled")
	}
}

// localTestCfgWithModel returns a config that already has one model.
func localTestCfgWithModel() *config.Config {
	return &config.Config{
		Providers: map[string]config.Provider{
			"demo": {
				API:     llm.APIOpenAICompletions,
				BaseURL: "https://example.invalid/v1",
				Models:  map[string]config.Model{"demo-model": {ContextWindow: 4096}},
			},
		},
	}
}

// TestApplyLocalLLMFallbackExistingModels checks that configured models win.
func TestApplyLocalLLMFallbackExistingModels(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "ollama")
	srv, hits := localOllamaTestServer(t, `{"models":[{"model":"qwen3:0.6b"}]}`, http.StatusOK)
	t.Setenv("WE_OLLAMA_URL", srv.URL)
	cfg := localTestCfgWithModel()
	if len(cfg.ListModels()) == 0 {
		t.Fatal("test config unexpectedly has no models")
	}
	note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), true)
	defer cleanup()
	if note != "" {
		t.Errorf("note = %q, want empty", note)
	}
	if hits.Load() != 0 {
		t.Errorf("ollama probed %d times with configured models", hits.Load())
	}
	if _, exists := cfg.Providers[localLLMProviderName]; exists {
		t.Error("local provider registered despite configured models")
	}
	if cfg.DefaultModel != "" {
		t.Errorf("DefaultModel = %q, want unchanged empty", cfg.DefaultModel)
	}
}

// TestApplyLocalLLMFallbackExistingLocalProvider checks the name collision guard.
func TestApplyLocalLLMFallbackExistingLocalProvider(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "ollama")
	srv, hits := localOllamaTestServer(t, `{"models":[{"model":"qwen3:0.6b"}]}`, http.StatusOK)
	t.Setenv("WE_OLLAMA_URL", srv.URL)
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			localLLMProviderName: {API: llm.APIOllama, BaseURL: "http://127.0.0.1:1"},
		},
	}
	note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), true)
	defer cleanup()
	if note != "" {
		t.Errorf("note = %q, want empty", note)
	}
	if hits.Load() != 0 {
		t.Errorf("ollama probed %d times with existing local provider", hits.Load())
	}
	if got := cfg.Providers[localLLMProviderName].BaseURL; got != "http://127.0.0.1:1" {
		t.Errorf("existing local provider BaseURL changed to %q", got)
	}
	if cfg.DefaultModel != "" {
		t.Errorf("DefaultModel = %q, want empty", cfg.DefaultModel)
	}
}

// TestApplyLocalLLMFallbackOllama checks Ollama discovery and registration.
func TestApplyLocalLLMFallbackOllama(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "ollama")
	body := `{"models":[{"name":"qwen3:0.6b","model":"qwen3:0.6b","context_length":4096,"capabilities":["tools"]}]}`
	srv, hits := localOllamaTestServer(t, body, http.StatusOK)
	t.Setenv("WE_OLLAMA_URL", srv.URL+"/")
	cfg := &config.Config{}
	note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), false)
	defer cleanup()
	if hits.Load() == 0 {
		t.Error("ollama endpoint was not probed")
	}
	if note == "" {
		t.Fatal("note is empty, want diagnostic note")
	}
	for _, want := range []string{"using local ollama at " + srv.URL, "model qwen3:0.6b", "WE_LOCAL_LLM=off"} {
		if !strings.Contains(note, want) {
			t.Errorf("note = %q, want substring %q", note, want)
		}
	}
	provider, exists := cfg.Providers[localLLMProviderName]
	if !exists {
		t.Fatalf("provider %q not registered", localLLMProviderName)
	}
	if provider.API != llm.APIOllama {
		t.Errorf("provider API = %q, want %q", provider.API, llm.APIOllama)
	}
	if provider.BaseURL != srv.URL {
		t.Errorf("provider BaseURL = %q, want %q", provider.BaseURL, srv.URL)
	}
	modelCfg, ok := provider.Models["qwen3:0.6b"]
	if !ok {
		t.Fatalf("model qwen3:0.6b missing from %+v", provider.Models)
	}
	if modelCfg.ContextWindow != 4096 {
		t.Errorf("model ContextWindow = %d, want 4096", modelCfg.ContextWindow)
	}
	if !modelCfg.Tools {
		t.Error("model Tools = false, want true")
	}
	if modelCfg.Name != "ollama qwen3:0.6b" {
		t.Errorf("model Name = %q, want ollama qwen3:0.6b", modelCfg.Name)
	}
	if cfg.DefaultModel != "local/qwen3:0.6b" {
		t.Errorf("DefaultModel = %q, want local/qwen3:0.6b", cfg.DefaultModel)
	}
	if entries := cfg.ListModels(); len(entries) == 0 {
		t.Error("ListModels is empty after fallback registration")
	}
}

// TestApplyLocalLLMFallbackLlamaCpp checks llama.cpp discovery via WE_LLAMACPP_URL.
func TestApplyLocalLLMFallbackLlamaCpp(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "llamacpp")
	srv, hits := localOpenAITestServer(t, `{"data":[{"id":"llama3"}]}`, http.StatusOK)
	t.Setenv("WE_LLAMACPP_URL", srv.URL)
	cfg := &config.Config{}
	note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), false)
	defer cleanup()
	if hits.Load() == 0 {
		t.Error("openai-compatible endpoint was not probed")
	}
	if !strings.Contains(note, "using local llamacpp at "+srv.URL+"/v1") {
		t.Errorf("note = %q, want llamacpp base URL", note)
	}
	provider, exists := cfg.Providers[localLLMProviderName]
	if !exists {
		t.Fatalf("provider %q not registered", localLLMProviderName)
	}
	if provider.API != llm.APIOpenAICompletions {
		t.Errorf("provider API = %q, want %q", provider.API, llm.APIOpenAICompletions)
	}
	if provider.BaseURL != srv.URL+"/v1" {
		t.Errorf("provider BaseURL = %q, want %q", provider.BaseURL, srv.URL+"/v1")
	}
	modelCfg, ok := provider.Models["llama3"]
	if !ok {
		t.Fatalf("model llama3 missing from %+v", provider.Models)
	}
	if modelCfg.ContextWindow != 8192 || modelCfg.Tools {
		t.Errorf("model config = %+v, want context 8192 and tools false", modelCfg)
	}
	if cfg.DefaultModel != "local/llama3" {
		t.Errorf("DefaultModel = %q, want local/llama3", cfg.DefaultModel)
	}
}

// TestApplyLocalLLMFallbackAutoOllamaFirst checks auto mode prefers Ollama.
func TestApplyLocalLLMFallbackAutoOllamaFirst(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "auto")
	ollamaSrv, _ := localOllamaTestServer(t, `{"models":[{"model":"qwen3:0.6b","context_length":2048}]}`, http.StatusOK)
	openaiSrv, openaiHits := localOpenAITestServer(t, `{"data":[{"id":"llama3"}]}`, http.StatusOK)
	t.Setenv("WE_OLLAMA_URL", ollamaSrv.URL)
	t.Setenv("WE_LLAMACPP_URL", openaiSrv.URL)
	cfg := &config.Config{}
	note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), false)
	defer cleanup()
	if !strings.Contains(note, "using local ollama") {
		t.Errorf("note = %q, want ollama discovery", note)
	}
	if openaiHits.Load() != 0 {
		t.Errorf("openai-compatible endpoint probed %d times after ollama hit", openaiHits.Load())
	}
	if cfg.DefaultModel != "local/qwen3:0.6b" {
		t.Errorf("DefaultModel = %q, want local/qwen3:0.6b", cfg.DefaultModel)
	}
}

// TestApplyLocalLLMFallbackAutoLlamaCppFallback checks auto mode falls back to
// an OpenAI-compatible server when Ollama is absent.
func TestApplyLocalLLMFallbackAutoLlamaCppFallback(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "auto")
	// Non-loopback Ollama URL is rejected without any network call.
	t.Setenv("WE_OLLAMA_URL", "http://192.0.2.1:11434")
	openaiSrv, hits := localOpenAITestServer(t, `{"data":[{"id":"llama3"}]}`, http.StatusOK)
	t.Setenv("WE_LLAMACPP_URL", openaiSrv.URL)
	cfg := &config.Config{}
	note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), false)
	defer cleanup()
	if hits.Load() == 0 {
		t.Error("openai-compatible endpoint was not probed")
	}
	if !strings.Contains(note, "using local llamacpp") {
		t.Errorf("note = %q, want llamacpp discovery", note)
	}
	if cfg.DefaultModel != "local/llama3" {
		t.Errorf("DefaultModel = %q, want local/llama3", cfg.DefaultModel)
	}
}

// TestApplyLocalLLMFallbackAutoNoDiscovery checks the no-op when nothing is
// listening and spawning is allowed but no model is present.
func TestApplyLocalLLMFallbackAutoNoDiscovery(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "auto")
	t.Setenv("WE_OLLAMA_URL", "http://192.0.2.1:11434")
	t.Setenv("WE_LLAMACPP_URL", "http://192.0.2.1:8080/v1")
	t.Setenv("WE_MINILLM_URL", "http://192.0.2.1:11435")
	t.Setenv("WE_MINILLM_MODEL", "")
	t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
	t.Setenv("HOME", t.TempDir())
	cfg := &config.Config{}
	note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), true)
	defer cleanup()
	if note != "" {
		t.Errorf("note = %q, want empty", note)
	}
	if len(cfg.Providers) != 0 {
		t.Errorf("providers = %+v, want none", cfg.Providers)
	}
	if cfg.DefaultModel != "" {
		t.Errorf("DefaultModel = %q, want empty", cfg.DefaultModel)
	}
}

// TestApplyLocalLLMFallbackMinillmMissing checks the minillm no-op paths.
func TestApplyLocalLLMFallbackMinillmMissing(t *testing.T) {
	t.Run("no model and no binary", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "minillm")
		t.Setenv("WE_MINILLM_URL", "http://192.0.2.1:11435")
		t.Setenv("WE_MINILLM_MODEL", "")
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		t.Setenv("HOME", t.TempDir())
		cfg := &config.Config{}
		note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), true)
		defer cleanup()
		if note != "" {
			t.Errorf("note = %q, want empty", note)
		}
		if len(cfg.Providers) != 0 || cfg.DefaultModel != "" {
			t.Errorf("cfg mutated on missing model: %+v", cfg)
		}
	})

	t.Run("spawn not allowed", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "minillm")
		t.Setenv("WE_MINILLM_URL", "http://192.0.2.1:11435")
		modelFile := filepath.Join(t.TempDir(), localLLMMinillmModelFile)
		if err := os.WriteFile(modelFile, []byte("not a real model"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("WE_MINILLM_MODEL", modelFile)
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		t.Setenv("HOME", t.TempDir())
		cfg := &config.Config{}
		note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), false)
		defer cleanup()
		if note != "" {
			t.Errorf("note = %q, want empty when spawn is not allowed", note)
		}
		if len(cfg.Providers) != 0 {
			t.Errorf("providers = %+v, want none", cfg.Providers)
		}
	})

	t.Run("model present but binary missing", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "minillm")
		t.Setenv("WE_MINILLM_URL", "http://192.0.2.1:11435")
		modelFile := filepath.Join(t.TempDir(), localLLMMinillmModelFile)
		if err := os.WriteFile(modelFile, []byte("not a real model"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("WE_MINILLM_MODEL", modelFile)
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		t.Setenv("HOME", t.TempDir())
		cfg := &config.Config{}
		note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), true)
		defer cleanup()
		if note != "" {
			t.Errorf("note = %q, want empty when spawn fails", note)
		}
		if len(cfg.Providers) != 0 || cfg.DefaultModel != "" {
			t.Errorf("cfg mutated on spawn failure: %+v", cfg)
		}
	})
}

// TestMinillmModelPath checks model weight path resolution order.
func TestMinillmModelPath(t *testing.T) {
	t.Run("env override", func(t *testing.T) {
		modelFile := filepath.Join(t.TempDir(), "custom.gguf")
		if err := os.WriteFile(modelFile, []byte("weights"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("WE_MINILLM_MODEL", modelFile)
		t.Setenv("HOME", t.TempDir())
		if got := minillmModelPath(t.TempDir()); got != modelFile {
			t.Errorf("minillmModelPath = %q, want %q", got, modelFile)
		}
	})

	t.Run("agent dir models", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", "")
		t.Setenv("HOME", t.TempDir())
		agentDir := t.TempDir()
		dir := filepath.Join(agentDir, "models")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(dir, localLLMMinillmModelFile)
		if err := os.WriteFile(want, []byte("weights"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := minillmModelPath(agentDir); got != want {
			t.Errorf("minillmModelPath = %q, want %q", got, want)
		}
	})

	t.Run("home fallback", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", "")
		home := t.TempDir()
		t.Setenv("HOME", home)
		dir := filepath.Join(home, ".we", "models")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(dir, localLLMMinillmModelFile)
		if err := os.WriteFile(want, []byte("weights"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := minillmModelPath(""); got != want {
			t.Errorf("minillmModelPath = %q, want %q", got, want)
		}
	})

	t.Run("directory is not a model file", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", "")
		t.Setenv("HOME", t.TempDir())
		agentDir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(agentDir, "models", localLLMMinillmModelFile), 0o700); err != nil {
			t.Fatal(err)
		}
		if got := minillmModelPath(agentDir); got != "" {
			t.Errorf("minillmModelPath = %q, want empty for directory", got)
		}
	})

	t.Run("missing", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", "")
		t.Setenv("HOME", t.TempDir())
		if got := minillmModelPath(t.TempDir()); got != "" {
			t.Errorf("minillmModelPath = %q, want empty", got)
		}
	})
}

// adjacentMinillm returns the we-minillm path next to the running test binary
// when such a file exists.
func adjacentMinillm() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	name := "we-minillm"
	if stat, err := os.Stat(filepath.Join(filepath.Dir(exe), name)); err == nil && !stat.IsDir() {
		return filepath.Join(filepath.Dir(exe), name)
	}
	return ""
}

// TestFindMinillmBinary checks binary discovery precedence.
func TestFindMinillmBinary(t *testing.T) {
	t.Run("env override", func(t *testing.T) {
		t.Setenv("WE_MINILLM_BIN", " /custom/bin/we-minillm ")
		if got := findMinillmBinary(); got != "/custom/bin/we-minillm" {
			t.Errorf("findMinillmBinary = %q, want /custom/bin/we-minillm", got)
		}
	})

	t.Run("path lookup", func(t *testing.T) {
		binDir := t.TempDir()
		binPath := filepath.Join(binDir, "we-minillm")
		if err := os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("WE_MINILLM_BIN", "")
		t.Setenv("PATH", binDir)
		got := findMinillmBinary()
		want := binPath
		if adj := adjacentMinillm(); adj != "" {
			want = adj
		}
		if got != want {
			t.Errorf("findMinillmBinary = %q, want %q", got, want)
		}
	})

	t.Run("not found", func(t *testing.T) {
		t.Setenv("WE_MINILLM_BIN", "")
		t.Setenv("PATH", t.TempDir())
		got := findMinillmBinary()
		want := adjacentMinillm()
		if got != want {
			t.Errorf("findMinillmBinary = %q, want %q", got, want)
		}
	})
}

// localMinillmTestServer emulates a running we-minillm /v1/models endpoint
// and counts requests.
func localMinillmTestServer(t *testing.T, body string, status int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// TestProbeMinillm checks detection of an already running we-minillm server.
func TestProbeMinillm(t *testing.T) {
	body := `{"object":"list","data":[{"id":"qwen3-0.6b","object":"model","created":0,"owned_by":"we-minillm"}]}`
	t.Run("running server found", func(t *testing.T) {
		srv, hits := localMinillmTestServer(t, body, http.StatusOK)
		found := probeMinillm(srv.URL)
		if hits.Load() == 0 {
			t.Fatal("we-minillm endpoint was not probed")
		}
		if found == nil {
			t.Fatal("probeMinillm = nil, want found")
		}
		if found.source != "we-minillm" || found.model != "qwen3-0.6b" {
			t.Errorf("found = %+v, want source we-minillm and model qwen3-0.6b", found)
		}
		if found.baseURL != srv.URL+"/v1" {
			t.Errorf("baseURL = %q, want %q", found.baseURL, srv.URL+"/v1")
		}
		if found.api != llm.APIOpenAICompletions || found.tools || found.contextWindow != 8192 {
			t.Errorf("found = %+v, want openai-completions, tools=false, context 8192", found)
		}
	})

	t.Run("v1 suffix normalised", func(t *testing.T) {
		srv, _ := localMinillmTestServer(t, body, http.StatusOK)
		found := probeMinillm(srv.URL + "/v1")
		if found == nil || found.baseURL != srv.URL+"/v1" {
			t.Fatalf("probeMinillm(v1) = %+v, want baseURL %q", found, srv.URL+"/v1")
		}
	})

	t.Run("foreign server rejected", func(t *testing.T) {
		srv, _ := localMinillmTestServer(t, `{"object":"list","data":[{"id":"llama3","owned_by":"other"}]}`, http.StatusOK)
		if found := probeMinillm(srv.URL); found != nil {
			t.Errorf("probeMinillm = %+v, want nil for foreign owned_by", found)
		}
	})

	t.Run("non-loopback ignored without request", func(t *testing.T) {
		srv, hits := localMinillmTestServer(t, body, http.StatusOK)
		host := strings.TrimPrefix(srv.URL, "http://")
		if found := probeMinillm("http://192.0.2.1:" + host[strings.LastIndex(host, ":")+1:]); found != nil {
			t.Errorf("probeMinillm = %+v, want nil for non-loopback", found)
		}
		if hits.Load() != 0 {
			t.Errorf("server was hit %d times for a non-loopback probe", hits.Load())
		}
	})
}

// TestMinillmListenAddr checks derivation of the listen address for spawn.
func TestMinillmListenAddr(t *testing.T) {
	cases := []struct {
		name string
		base string
		want string
	}{
		{"default", "", "127.0.0.1:11435"},
		{"custom port", "http://127.0.0.1:19999", "127.0.0.1:19999"},
		{"with v1 path", "http://localhost:12000/v1", "localhost:12000"},
		{"non-loopback falls back", "http://192.0.2.1:11435", "127.0.0.1:11435"},
		{"garbage falls back", "not a url", "127.0.0.1:11435"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := minillmListenAddr(tc.base); got != tc.want {
				t.Errorf("minillmListenAddr(%q) = %q, want %q", tc.base, got, tc.want)
			}
		})
	}
}

// TestApplyLocalLLMFallbackReusesRunningMinillm checks that an already
// running we-minillm is reused instead of spawning another process.
func TestApplyLocalLLMFallbackReusesRunningMinillm(t *testing.T) {
	body := `{"object":"list","data":[{"id":"qwen3-0.6b","object":"model","created":0,"owned_by":"we-minillm"}]}`
	t.Run("minillm mode", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "minillm")
		srv, hits := localMinillmTestServer(t, body, http.StatusOK)
		t.Setenv("WE_MINILLM_URL", srv.URL)
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		cfg := &config.Config{}
		note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), true)
		defer cleanup()
		if hits.Load() == 0 {
			t.Error("running we-minillm was not probed")
		}
		if !strings.Contains(note, "using local we-minillm at "+srv.URL+"/v1") {
			t.Errorf("note = %q, want running we-minillm", note)
		}
		provider, ok := cfg.Providers[localLLMProviderName]
		if !ok || provider.BaseURL != srv.URL+"/v1" || provider.API != llm.APIOpenAICompletions {
			t.Errorf("provider = %+v, want openai-completions at %s/v1", provider, srv.URL)
		}
		if _, ok := provider.Models["qwen3-0.6b"]; !ok {
			t.Errorf("models = %+v, want qwen3-0.6b", provider.Models)
		}
		if cfg.DefaultModel != "local/qwen3-0.6b" {
			t.Errorf("DefaultModel = %q, want local/qwen3-0.6b", cfg.DefaultModel)
		}
	})

	t.Run("auto mode after ollama and llamacpp", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "auto")
		t.Setenv("WE_OLLAMA_URL", "http://192.0.2.1:11434")
		t.Setenv("WE_LLAMACPP_URL", "http://192.0.2.1:8080/v1")
		srv, hits := localMinillmTestServer(t, body, http.StatusOK)
		t.Setenv("WE_MINILLM_URL", srv.URL)
		cfg := &config.Config{}
		note, cleanup := applyLocalLLMFallback(cfg, t.TempDir(), false)
		defer cleanup()
		if hits.Load() == 0 {
			t.Error("running we-minillm was not probed in auto mode")
		}
		if !strings.Contains(note, "using local we-minillm at "+srv.URL+"/v1") {
			t.Errorf("note = %q, want running we-minillm", note)
		}
		if cfg.DefaultModel != "local/qwen3-0.6b" {
			t.Errorf("DefaultModel = %q, want local/qwen3-0.6b", cfg.DefaultModel)
		}
	})
}

// EOF: "local_llm_test.go"
