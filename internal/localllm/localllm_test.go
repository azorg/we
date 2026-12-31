// File: "localllm_test.go"

package localllm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

// ollamaTestServer emulates Ollama /api/tags with a fixed body and status and
// counts requests.
func ollamaTestServer(t *testing.T, body string, status int) (*httptest.Server, *atomic.Int32) {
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

// openAITestServer emulates an OpenAI-compatible /v1/models endpoint and
// counts requests.
func openAITestServer(t *testing.T, body string, status int) (*httptest.Server, *atomic.Int32) {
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

// minillmTestServer emulates a running we-minillm /v1/models endpoint and
// counts requests.
func minillmTestServer(t *testing.T, body string, status int) (*httptest.Server, *atomic.Int32) {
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

// minillmRunningBody is the /v1/models body of a running we-minillm server.
const minillmRunningBody = `{"object":"list","data":[{"id":"qwen3-0.6b","object":"model","created":0,"owned_by":"we-minillm"}]}`

// writeFakeMinillm writes an executable shell script standing in for
// we-minillm and returns its path. Windows tests are skipped.
func writeFakeMinillm(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake we-minillm script requires a POSIX shell")
	}
	path := filepath.Join(t.TempDir(), "we-minillm")
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeModelWeights writes a placeholder model file and returns its path.
func writeModelWeights(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), minillmModelFile)
	if err := os.WriteFile(path, []byte("not a real model"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestMode checks normalization of the WE_LOCAL_LLM environment value.
func TestMode(t *testing.T) {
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
		if got := Mode(); got != tc.want {
			t.Errorf("Mode() with WE_LOCAL_LLM=%q = %q, want %q", tc.env, got, tc.want)
		}
	}
}

// TestMinillmURL checks the WE_MINILLM_URL normalization and default.
func TestMinillmURL(t *testing.T) {
	t.Setenv("WE_MINILLM_URL", "")
	if got := MinillmURL(); got != "http://127.0.0.1:11435" {
		t.Errorf("MinillmURL() = %q, want default", got)
	}
	t.Setenv("WE_MINILLM_URL", " http://127.0.0.1:19999/v1/ ")
	if got := MinillmURL(); got != "http://127.0.0.1:19999/v1" {
		t.Errorf("MinillmURL() = %q, want trimmed custom URL", got)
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
		srv, _ := ollamaTestServer(t, body, http.StatusOK)
		found := ProbeOllama(srv.URL)
		if found == nil {
			t.Fatal("ProbeOllama returned nil")
		}
		if found.API != llm.APIOllama {
			t.Errorf("API = %q, want %q", found.API, llm.APIOllama)
		}
		if found.BaseURL != srv.URL {
			t.Errorf("BaseURL = %q, want %q", found.BaseURL, srv.URL)
		}
		if found.Model != "qwen3:0.6b" {
			t.Errorf("Model = %q, want qwen3:0.6b", found.Model)
		}
		if found.ContextWindow != 4096 {
			t.Errorf("ContextWindow = %d, want 4096", found.ContextWindow)
		}
		if !found.Tools {
			t.Error("Tools = false, want true")
		}
		if found.Source != "ollama" {
			t.Errorf("Source = %q, want ollama", found.Source)
		}
	})

	t.Run("trailing slash trimmed", func(t *testing.T) {
		srv, _ := ollamaTestServer(t, `{"models":[{"model":"m"}]}`, http.StatusOK)
		found := ProbeOllama(srv.URL + "/")
		if found == nil {
			t.Fatal("ProbeOllama returned nil")
		}
		if found.BaseURL != srv.URL {
			t.Errorf("BaseURL = %q, want trimmed %q", found.BaseURL, srv.URL)
		}
	})

	t.Run("name fallback and default context", func(t *testing.T) {
		srv, _ := ollamaTestServer(t, `{"models":[{"name":"llama3"}]}`, http.StatusOK)
		found := ProbeOllama(srv.URL)
		if found == nil {
			t.Fatal("ProbeOllama returned nil")
		}
		if found.Model != "llama3" {
			t.Errorf("Model = %q, want llama3", found.Model)
		}
		if found.ContextWindow != 8192 {
			t.Errorf("ContextWindow = %d, want default 8192", found.ContextWindow)
		}
		if found.Tools {
			t.Error("Tools = true, want false without tools capability")
		}
	})

	t.Run("model field preferred over name", func(t *testing.T) {
		srv, _ := ollamaTestServer(t, `{"models":[{"name":"display-name","model":"real-model","context_length":2048,"capabilities":["vision"]}]}`, http.StatusOK)
		found := ProbeOllama(srv.URL)
		if found == nil {
			t.Fatal("ProbeOllama returned nil")
		}
		if found.Model != "real-model" {
			t.Errorf("Model = %q, want real-model", found.Model)
		}
		if found.ContextWindow != 2048 {
			t.Errorf("ContextWindow = %d, want 2048", found.ContextWindow)
		}
		if found.Tools {
			t.Error("Tools = true, want false for vision-only capabilities")
		}
	})

	t.Run("empty models", func(t *testing.T) {
		srv, _ := ollamaTestServer(t, `{"models":[]}`, http.StatusOK)
		if found := ProbeOllama(srv.URL); found != nil {
			t.Errorf("ProbeOllama = %+v, want nil for empty models", found)
		}
	})

	t.Run("blank names", func(t *testing.T) {
		srv, _ := ollamaTestServer(t, `{"models":[{"name":" ","model":""}]}`, http.StatusOK)
		if found := ProbeOllama(srv.URL); found != nil {
			t.Errorf("ProbeOllama = %+v, want nil for blank names", found)
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		srv, _ := ollamaTestServer(t, `{bad`, http.StatusOK)
		if found := ProbeOllama(srv.URL); found != nil {
			t.Errorf("ProbeOllama = %+v, want nil for malformed json", found)
		}
	})

	t.Run("non-200 status", func(t *testing.T) {
		srv, _ := ollamaTestServer(t, `{"models":[{"model":"m"}]}`, http.StatusInternalServerError)
		if found := ProbeOllama(srv.URL); found != nil {
			t.Errorf("ProbeOllama = %+v, want nil for status 500", found)
		}
	})

	t.Run("non-loopback rejected without network", func(t *testing.T) {
		if found := ProbeOllama("http://192.0.2.1:11434"); found != nil {
			t.Errorf("ProbeOllama(non-loopback) = %+v, want nil", found)
		}
	})

	t.Run("unreachable loopback", func(t *testing.T) {
		if found := ProbeOllama("http://127.0.0.1:1"); found != nil {
			t.Errorf("ProbeOllama(unreachable) = %+v, want nil", found)
		}
	})
}

// TestProbeOpenAICompatible checks the OpenAI-compatible /models probe.
func TestProbeOpenAICompatible(t *testing.T) {
	t.Run("base without v1", func(t *testing.T) {
		srv, _ := openAITestServer(t, `{"data":[{"id":"llama3"}]}`, http.StatusOK)
		found := ProbeOpenAICompatible(srv.URL, "llamacpp")
		if found == nil {
			t.Fatal("ProbeOpenAICompatible returned nil")
		}
		if found.API != llm.APIOpenAICompletions {
			t.Errorf("API = %q, want %q", found.API, llm.APIOpenAICompletions)
		}
		if found.BaseURL != srv.URL+"/v1" {
			t.Errorf("BaseURL = %q, want %q", found.BaseURL, srv.URL+"/v1")
		}
		if found.Model != "llama3" {
			t.Errorf("Model = %q, want llama3", found.Model)
		}
		if found.ContextWindow != 8192 {
			t.Errorf("ContextWindow = %d, want 8192", found.ContextWindow)
		}
		if found.Tools {
			t.Error("Tools = true, want false")
		}
		if found.Source != "llamacpp" {
			t.Errorf("Source = %q, want llamacpp", found.Source)
		}
	})

	t.Run("base already with v1", func(t *testing.T) {
		srv, _ := openAITestServer(t, `{"data":[{"id":"qwen"}]}`, http.StatusOK)
		found := ProbeOpenAICompatible(srv.URL+"/v1", "custom")
		if found == nil {
			t.Fatal("ProbeOpenAICompatible returned nil")
		}
		if found.BaseURL != srv.URL+"/v1" {
			t.Errorf("BaseURL = %q, want %q", found.BaseURL, srv.URL+"/v1")
		}
		if found.Model != "qwen" {
			t.Errorf("Model = %q, want qwen", found.Model)
		}
		if found.Source != "custom" {
			t.Errorf("Source = %q, want custom", found.Source)
		}
	})

	t.Run("trailing slash base", func(t *testing.T) {
		srv, _ := openAITestServer(t, `{"data":[{"id":"m1"}]}`, http.StatusOK)
		found := ProbeOpenAICompatible(srv.URL+"/", "src")
		if found == nil {
			t.Fatal("ProbeOpenAICompatible returned nil")
		}
		if found.BaseURL != srv.URL+"/v1" {
			t.Errorf("BaseURL = %q, want %q", found.BaseURL, srv.URL+"/v1")
		}
	})

	t.Run("empty data", func(t *testing.T) {
		srv, _ := openAITestServer(t, `{"data":[]}`, http.StatusOK)
		if found := ProbeOpenAICompatible(srv.URL, "src"); found != nil {
			t.Errorf("ProbeOpenAICompatible = %+v, want nil for empty data", found)
		}
	})

	t.Run("blank id", func(t *testing.T) {
		srv, _ := openAITestServer(t, `{"data":[{"id":"  "}]}`, http.StatusOK)
		if found := ProbeOpenAICompatible(srv.URL, "src"); found != nil {
			t.Errorf("ProbeOpenAICompatible = %+v, want nil for blank id", found)
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		srv, _ := openAITestServer(t, `{bad`, http.StatusOK)
		if found := ProbeOpenAICompatible(srv.URL, "src"); found != nil {
			t.Errorf("ProbeOpenAICompatible = %+v, want nil for malformed json", found)
		}
	})

	t.Run("non-200 status", func(t *testing.T) {
		srv, _ := openAITestServer(t, `{"data":[{"id":"m"}]}`, http.StatusServiceUnavailable)
		if found := ProbeOpenAICompatible(srv.URL, "src"); found != nil {
			t.Errorf("ProbeOpenAICompatible = %+v, want nil for status 503", found)
		}
	})

	t.Run("non-loopback rejected without network", func(t *testing.T) {
		if found := ProbeOpenAICompatible("http://192.0.2.1:8080/v1", "src"); found != nil {
			t.Errorf("ProbeOpenAICompatible(non-loopback) = %+v, want nil", found)
		}
	})

	t.Run("unreachable loopback", func(t *testing.T) {
		if found := ProbeOpenAICompatible("http://127.0.0.1:1", "src"); found != nil {
			t.Errorf("ProbeOpenAICompatible(unreachable) = %+v, want nil", found)
		}
	})
}

// TestProbeMinillm checks detection of an already running we-minillm server.
func TestProbeMinillm(t *testing.T) {
	t.Run("running server found", func(t *testing.T) {
		srv, hits := minillmTestServer(t, minillmRunningBody, http.StatusOK)
		found := ProbeMinillm(srv.URL)
		if hits.Load() == 0 {
			t.Fatal("we-minillm endpoint was not probed")
		}
		if found == nil {
			t.Fatal("ProbeMinillm = nil, want found")
		}
		if found.Source != "we-minillm" || found.Model != "qwen3-0.6b" {
			t.Errorf("found = %+v, want source we-minillm and model qwen3-0.6b", found)
		}
		if found.BaseURL != srv.URL+"/v1" {
			t.Errorf("BaseURL = %q, want %q", found.BaseURL, srv.URL+"/v1")
		}
		if found.API != llm.APIOpenAICompletions || found.Tools || found.ContextWindow != DefaultMinillmContext {
			t.Errorf("found = %+v, want openai-completions, tools=false, context %d", found, DefaultMinillmContext)
		}
	})

	t.Run("v1 suffix normalised", func(t *testing.T) {
		srv, _ := minillmTestServer(t, minillmRunningBody, http.StatusOK)
		found := ProbeMinillm(srv.URL + "/v1")
		if found == nil || found.BaseURL != srv.URL+"/v1" {
			t.Fatalf("ProbeMinillm(v1) = %+v, want BaseURL %q", found, srv.URL+"/v1")
		}
	})

	t.Run("foreign server rejected", func(t *testing.T) {
		srv, _ := minillmTestServer(t, `{"object":"list","data":[{"id":"llama3","owned_by":"other"}]}`, http.StatusOK)
		if found := ProbeMinillm(srv.URL); found != nil {
			t.Errorf("ProbeMinillm = %+v, want nil for foreign owned_by", found)
		}
	})

	t.Run("non-loopback ignored without request", func(t *testing.T) {
		srv, hits := minillmTestServer(t, minillmRunningBody, http.StatusOK)
		host := strings.TrimPrefix(srv.URL, "http://")
		if found := ProbeMinillm("http://192.0.2.1:" + host[strings.LastIndex(host, ":")+1:]); found != nil {
			t.Errorf("ProbeMinillm = %+v, want nil for non-loopback", found)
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
			if got := MinillmListenAddr(tc.base); got != tc.want {
				t.Errorf("MinillmListenAddr(%q) = %q, want %q", tc.base, got, tc.want)
			}
		})
	}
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
		if got := MinillmModelPath(t.TempDir()); got != modelFile {
			t.Errorf("MinillmModelPath = %q, want %q", got, modelFile)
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
		want := filepath.Join(dir, minillmModelFile)
		if err := os.WriteFile(want, []byte("weights"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := MinillmModelPath(agentDir); got != want {
			t.Errorf("MinillmModelPath = %q, want %q", got, want)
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
		want := filepath.Join(dir, minillmModelFile)
		if err := os.WriteFile(want, []byte("weights"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := MinillmModelPath(""); got != want {
			t.Errorf("MinillmModelPath = %q, want %q", got, want)
		}
	})

	t.Run("directory is not a model file", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", "")
		t.Setenv("HOME", t.TempDir())
		agentDir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(agentDir, "models", minillmModelFile), 0o700); err != nil {
			t.Fatal(err)
		}
		if got := MinillmModelPath(agentDir); got != "" {
			t.Errorf("MinillmModelPath = %q, want empty for directory", got)
		}
	})

	t.Run("missing", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", "")
		t.Setenv("HOME", t.TempDir())
		if got := MinillmModelPath(t.TempDir()); got != "" {
			t.Errorf("MinillmModelPath = %q, want empty", got)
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
		if got := FindMinillmBinary(); got != "/custom/bin/we-minillm" {
			t.Errorf("FindMinillmBinary = %q, want /custom/bin/we-minillm", got)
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
		got := FindMinillmBinary()
		want := binPath
		if adj := adjacentMinillm(); adj != "" {
			want = adj
		}
		if got != want {
			t.Errorf("FindMinillmBinary = %q, want %q", got, want)
		}
	})

	t.Run("not found", func(t *testing.T) {
		t.Setenv("WE_MINILLM_BIN", "")
		t.Setenv("PATH", t.TempDir())
		got := FindMinillmBinary()
		want := adjacentMinillm()
		if got != want {
			t.Errorf("FindMinillmBinary = %q, want %q", got, want)
		}
	})
}

// TestStartMinillm checks child spawning outcomes with a fake executable.
func TestStartMinillm(t *testing.T) {
	t.Run("listening line accepted", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
		t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\necho \"listening on http://$3\"\nexec sleep 30\n"))
		found, cleanup := StartMinillm(t.TempDir(), "http://127.0.0.1:18991")
		defer cleanup()
		if found == nil {
			t.Fatal("StartMinillm = nil, want found")
		}
		if found.BaseURL != "http://127.0.0.1:18991/v1" {
			t.Errorf("BaseURL = %q, want http://127.0.0.1:18991/v1", found.BaseURL)
		}
		if found.Model != "qwen3-0.6b" || found.Source != "we-minillm" {
			t.Errorf("found = %+v, want model qwen3-0.6b from we-minillm", found)
		}
		if found.API != llm.APIOpenAICompletions || found.Tools || found.ContextWindow != DefaultMinillmContext {
			t.Errorf("found = %+v, want openai-completions, tools=false, context %d", found, DefaultMinillmContext)
		}
	})

	t.Run("unexpected line rejected", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
		t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\necho \"hello\"\n"))
		found, cleanup := StartMinillm(t.TempDir(), "http://127.0.0.1:18992")
		defer cleanup()
		if found != nil {
			t.Errorf("StartMinillm = %+v, want nil for unexpected output", found)
		}
	})

	t.Run("non-loopback address rejected", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
		t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\necho \"listening on http://192.0.2.1:11435\"\n"))
		found, cleanup := StartMinillm(t.TempDir(), "http://127.0.0.1:18993")
		defer cleanup()
		if found != nil {
			t.Errorf("StartMinillm = %+v, want nil for non-loopback address", found)
		}
	})

	t.Run("silent exit rejected", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
		t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\nexit 0\n"))
		found, cleanup := StartMinillm(t.TempDir(), "http://127.0.0.1:18994")
		defer cleanup()
		if found != nil {
			t.Errorf("StartMinillm = %+v, want nil for silent exit", found)
		}
	})

	t.Run("missing model", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", "")
		t.Setenv("HOME", t.TempDir())
		t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\nexit 0\n"))
		found, cleanup := StartMinillm(t.TempDir(), "http://127.0.0.1:18995")
		defer cleanup()
		if found != nil {
			t.Errorf("StartMinillm = %+v, want nil without model weights", found)
		}
	})

	t.Run("missing binary", func(t *testing.T) {
		t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		found, cleanup := StartMinillm(t.TempDir(), "http://127.0.0.1:18996")
		defer cleanup()
		if found != nil {
			t.Errorf("StartMinillm = %+v, want nil without executable", found)
		}
	})
}

// TestEnsureMinillm checks reuse of a running server, spawning and the
// unavailable error.
func TestEnsureMinillm(t *testing.T) {
	t.Run("reuses running server", func(t *testing.T) {
		srv, _ := minillmTestServer(t, minillmRunningBody, http.StatusOK)
		t.Setenv("WE_MINILLM_URL", srv.URL)
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		found, cleanup, err := EnsureMinillm(t.TempDir())
		defer cleanup()
		if err != nil {
			t.Fatalf("EnsureMinillm error: %v", err)
		}
		if found == nil || found.BaseURL != srv.URL+"/v1" || found.Source != "we-minillm" {
			t.Errorf("found = %+v, want running we-minillm at %s/v1", found, srv.URL)
		}
	})

	t.Run("spawns child", func(t *testing.T) {
		// Loopback URL without a listener forces the spawn path.
		t.Setenv("WE_MINILLM_URL", "http://127.0.0.1:1")
		t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
		t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\necho \"listening on http://127.0.0.1:18997\"\nexec sleep 30\n"))
		found, cleanup, err := EnsureMinillm(t.TempDir())
		defer cleanup()
		if err != nil {
			t.Fatalf("EnsureMinillm error: %v", err)
		}
		if found == nil || found.BaseURL != "http://127.0.0.1:18997/v1" {
			t.Errorf("found = %+v, want spawned we-minillm at http://127.0.0.1:18997/v1", found)
		}
	})

	t.Run("unavailable error", func(t *testing.T) {
		t.Setenv("WE_MINILLM_URL", "http://127.0.0.1:1")
		t.Setenv("WE_MINILLM_MODEL", "")
		t.Setenv("HOME", t.TempDir())
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		found, cleanup, err := EnsureMinillm(t.TempDir())
		defer cleanup()
		if found != nil {
			t.Errorf("found = %+v, want nil", found)
		}
		if err == nil || err.Error() != unavailableMessage {
			t.Errorf("error = %v, want %q", err, unavailableMessage)
		}
	})
}

// TestAvailableMinillm checks the running-or-installable predicate.
func TestAvailableMinillm(t *testing.T) {
	t.Run("running server", func(t *testing.T) {
		srv, _ := minillmTestServer(t, minillmRunningBody, http.StatusOK)
		t.Setenv("WE_MINILLM_URL", srv.URL)
		if !AvailableMinillm(t.TempDir()) {
			t.Error("AvailableMinillm = false, want true for a running server")
		}
	})

	t.Run("binary and weights", func(t *testing.T) {
		t.Setenv("WE_MINILLM_URL", "http://127.0.0.1:1")
		t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
		t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\nexit 0\n"))
		if !AvailableMinillm(t.TempDir()) {
			t.Error("AvailableMinillm = false, want true with binary and weights")
		}
	})

	t.Run("nothing available", func(t *testing.T) {
		t.Setenv("WE_MINILLM_URL", "http://127.0.0.1:1")
		t.Setenv("WE_MINILLM_MODEL", "")
		t.Setenv("HOME", t.TempDir())
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		if AvailableMinillm(t.TempDir()) {
			t.Error("AvailableMinillm = true, want false without binary or weights")
		}
	})
}

// TestRuntimeProvider checks the runtime provider definition.
func TestRuntimeProvider(t *testing.T) {
	found := &Found{API: llm.APIOpenAICompletions, BaseURL: "http://127.0.0.1:11435/v1", Model: "qwen3-0.6b", ContextWindow: 4096}
	provider := RuntimeProvider(found)
	if provider.API != llm.APIOpenAICompletions || provider.BaseURL != "http://127.0.0.1:11435/v1" {
		t.Errorf("provider = %+v, want openai-completions at the v1 base", provider)
	}
	modelCfg, ok := provider.Models[RuntimeModelID]
	if !ok {
		t.Fatalf("models = %+v, want %q", provider.Models, RuntimeModelID)
	}
	if modelCfg.Name != "we-minillm" || modelCfg.ContextWindow != 4096 || modelCfg.Tools {
		t.Errorf("model = %+v, want name we-minillm, context 4096, tools false", modelCfg)
	}
	// A bare base URL gains /v1 and an unknown context falls back to the default.
	bare := RuntimeProvider(&Found{BaseURL: "http://127.0.0.1:11435"})
	if bare.BaseURL != "http://127.0.0.1:11435/v1" {
		t.Errorf("BaseURL = %q, want http://127.0.0.1:11435/v1", bare.BaseURL)
	}
	if bare.Models[RuntimeModelID].ContextWindow != DefaultMinillmContext {
		t.Errorf("ContextWindow = %d, want %d", bare.Models[RuntimeModelID].ContextWindow, DefaultMinillmContext)
	}
	// A nil discovery still yields a usable provider with an empty base URL.
	empty := RuntimeProvider(nil)
	if empty.API != llm.APIOpenAICompletions || empty.BaseURL != "" {
		t.Errorf("nil provider = %+v, want openai-completions with empty base", empty)
	}
	if empty.Models[RuntimeModelID].ContextWindow != DefaultMinillmContext {
		t.Errorf("nil ContextWindow = %d, want %d", empty.Models[RuntimeModelID].ContextWindow, DefaultMinillmContext)
	}
}

// TestRegisterMinillm checks runtime provider registration and nil guards.
func TestRegisterMinillm(t *testing.T) {
	RegisterMinillm(nil, &Found{BaseURL: "http://127.0.0.1:11435/v1"})
	cfg := &config.Config{}
	RegisterMinillm(cfg, nil)
	if len(cfg.RuntimeProviders) != 0 {
		t.Errorf("RuntimeProviders = %+v, want none for nil discovery", cfg.RuntimeProviders)
	}
	RegisterMinillm(cfg, &Found{BaseURL: "http://127.0.0.1:11435/v1", ContextWindow: 8192})
	provider, ok := cfg.RuntimeProviders[RuntimeProviderName]
	if !ok {
		t.Fatalf("RuntimeProviders = %+v, want provider %q", cfg.RuntimeProviders, RuntimeProviderName)
	}
	if provider.BaseURL != "http://127.0.0.1:11435/v1" {
		t.Errorf("BaseURL = %q, want http://127.0.0.1:11435/v1", provider.BaseURL)
	}
	if _, listed := cfg.Providers[RuntimeProviderName]; listed {
		t.Error("runtime provider leaked into file providers")
	}
}

// TestApplyFallbackNilConfig checks the nil config guard.
func TestApplyFallbackNilConfig(t *testing.T) {
	note, cleanup := ApplyFallback(nil, t.TempDir(), false)
	if note != "" {
		t.Errorf("note = %q, want empty", note)
	}
	if cleanup == nil {
		t.Fatal("cleanup is nil")
	}
	cleanup()
}

// TestApplyFallbackDisabled checks that WE_LOCAL_LLM=off skips probing.
func TestApplyFallbackDisabled(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "off")
	srv, hits := ollamaTestServer(t, `{"models":[{"model":"qwen3:0.6b"}]}`, http.StatusOK)
	t.Setenv("WE_OLLAMA_URL", srv.URL)
	cfg := &config.Config{DefaultModel: "keep/me"}
	note, cleanup := ApplyFallback(cfg, t.TempDir(), true)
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
	if _, exists := cfg.Providers[localProviderName]; exists {
		t.Error("local provider registered while disabled")
	}
}

// testCfgWithModel returns a config that already has one model.
func testCfgWithModel() *config.Config {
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

// TestApplyFallbackExistingModels checks that configured models win.
func TestApplyFallbackExistingModels(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "ollama")
	srv, hits := ollamaTestServer(t, `{"models":[{"model":"qwen3:0.6b"}]}`, http.StatusOK)
	t.Setenv("WE_OLLAMA_URL", srv.URL)
	cfg := testCfgWithModel()
	if len(cfg.ListModels()) == 0 {
		t.Fatal("test config unexpectedly has no models")
	}
	note, cleanup := ApplyFallback(cfg, t.TempDir(), true)
	defer cleanup()
	if note != "" {
		t.Errorf("note = %q, want empty", note)
	}
	if hits.Load() != 0 {
		t.Errorf("ollama probed %d times with configured models", hits.Load())
	}
	if _, exists := cfg.Providers[localProviderName]; exists {
		t.Error("local provider registered despite configured models")
	}
	if cfg.DefaultModel != "" {
		t.Errorf("DefaultModel = %q, want unchanged empty", cfg.DefaultModel)
	}
}

// TestApplyFallbackExistingLocalProvider checks the name collision guard.
func TestApplyFallbackExistingLocalProvider(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "ollama")
	srv, hits := ollamaTestServer(t, `{"models":[{"model":"qwen3:0.6b"}]}`, http.StatusOK)
	t.Setenv("WE_OLLAMA_URL", srv.URL)
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			localProviderName: {API: llm.APIOllama, BaseURL: "http://127.0.0.1:1"},
		},
	}
	note, cleanup := ApplyFallback(cfg, t.TempDir(), true)
	defer cleanup()
	if note != "" {
		t.Errorf("note = %q, want empty", note)
	}
	if hits.Load() != 0 {
		t.Errorf("ollama probed %d times with existing local provider", hits.Load())
	}
	if got := cfg.Providers[localProviderName].BaseURL; got != "http://127.0.0.1:1" {
		t.Errorf("existing local provider BaseURL changed to %q", got)
	}
	if cfg.DefaultModel != "" {
		t.Errorf("DefaultModel = %q, want empty", cfg.DefaultModel)
	}
}

// TestApplyFallbackOllama checks Ollama discovery and registration.
func TestApplyFallbackOllama(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "ollama")
	body := `{"models":[{"name":"qwen3:0.6b","model":"qwen3:0.6b","context_length":4096,"capabilities":["tools"]}]}`
	srv, hits := ollamaTestServer(t, body, http.StatusOK)
	t.Setenv("WE_OLLAMA_URL", srv.URL+"/")
	cfg := &config.Config{}
	note, cleanup := ApplyFallback(cfg, t.TempDir(), false)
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
	provider, exists := cfg.Providers[localProviderName]
	if !exists {
		t.Fatalf("provider %q not registered", localProviderName)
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

// TestApplyFallbackLlamaCpp checks llama.cpp discovery via WE_LLAMACPP_URL.
func TestApplyFallbackLlamaCpp(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "llamacpp")
	srv, hits := openAITestServer(t, `{"data":[{"id":"llama3"}]}`, http.StatusOK)
	t.Setenv("WE_LLAMACPP_URL", srv.URL)
	cfg := &config.Config{}
	note, cleanup := ApplyFallback(cfg, t.TempDir(), false)
	defer cleanup()
	if hits.Load() == 0 {
		t.Error("openai-compatible endpoint was not probed")
	}
	if !strings.Contains(note, "using local llamacpp at "+srv.URL+"/v1") {
		t.Errorf("note = %q, want llamacpp base URL", note)
	}
	provider, exists := cfg.Providers[localProviderName]
	if !exists {
		t.Fatalf("provider %q not registered", localProviderName)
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

// TestApplyFallbackAutoOllamaFirst checks auto mode prefers Ollama.
func TestApplyFallbackAutoOllamaFirst(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "auto")
	ollamaSrv, _ := ollamaTestServer(t, `{"models":[{"model":"qwen3:0.6b","context_length":2048}]}`, http.StatusOK)
	openaiSrv, openaiHits := openAITestServer(t, `{"data":[{"id":"llama3"}]}`, http.StatusOK)
	t.Setenv("WE_OLLAMA_URL", ollamaSrv.URL)
	t.Setenv("WE_LLAMACPP_URL", openaiSrv.URL)
	cfg := &config.Config{}
	note, cleanup := ApplyFallback(cfg, t.TempDir(), false)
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

// TestApplyFallbackAutoLlamaCppFallback checks auto mode falls back to an
// OpenAI-compatible server when Ollama is absent.
func TestApplyFallbackAutoLlamaCppFallback(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "auto")
	// Non-loopback Ollama URL is rejected without any network call.
	t.Setenv("WE_OLLAMA_URL", "http://192.0.2.1:11434")
	openaiSrv, hits := openAITestServer(t, `{"data":[{"id":"llama3"}]}`, http.StatusOK)
	t.Setenv("WE_LLAMACPP_URL", openaiSrv.URL)
	cfg := &config.Config{}
	note, cleanup := ApplyFallback(cfg, t.TempDir(), false)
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

// TestApplyFallbackAutoNoDiscovery checks the no-op when nothing is listening
// and spawning is allowed but no model is present.
func TestApplyFallbackAutoNoDiscovery(t *testing.T) {
	t.Setenv("WE_LOCAL_LLM", "auto")
	t.Setenv("WE_OLLAMA_URL", "http://192.0.2.1:11434")
	t.Setenv("WE_LLAMACPP_URL", "http://192.0.2.1:8080/v1")
	t.Setenv("WE_MINILLM_URL", "http://192.0.2.1:11435")
	t.Setenv("WE_MINILLM_MODEL", "")
	t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
	t.Setenv("HOME", t.TempDir())
	cfg := &config.Config{}
	note, cleanup := ApplyFallback(cfg, t.TempDir(), true)
	defer cleanup()
	if note != "" {
		t.Errorf("note = %q, want empty", note)
	}
	if len(cfg.Providers) != 0 || len(cfg.RuntimeProviders) != 0 {
		t.Errorf("providers = %+v, want none", cfg.Providers)
	}
	if cfg.DefaultModel != "" {
		t.Errorf("DefaultModel = %q, want empty", cfg.DefaultModel)
	}
}

// TestApplyFallbackMinillmMissing checks the minillm no-op paths.
func TestApplyFallbackMinillmMissing(t *testing.T) {
	t.Run("no model and no binary", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "minillm")
		t.Setenv("WE_MINILLM_URL", "http://192.0.2.1:11435")
		t.Setenv("WE_MINILLM_MODEL", "")
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		t.Setenv("HOME", t.TempDir())
		cfg := &config.Config{}
		note, cleanup := ApplyFallback(cfg, t.TempDir(), true)
		defer cleanup()
		if note != "" {
			t.Errorf("note = %q, want empty", note)
		}
		if len(cfg.Providers) != 0 || len(cfg.RuntimeProviders) != 0 || cfg.DefaultModel != "" {
			t.Errorf("cfg mutated on missing model: %+v", cfg)
		}
	})

	t.Run("spawn not allowed", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "minillm")
		t.Setenv("WE_MINILLM_URL", "http://192.0.2.1:11435")
		t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		t.Setenv("HOME", t.TempDir())
		cfg := &config.Config{}
		note, cleanup := ApplyFallback(cfg, t.TempDir(), false)
		defer cleanup()
		if note != "" {
			t.Errorf("note = %q, want empty when spawn is not allowed", note)
		}
		if len(cfg.Providers) != 0 || len(cfg.RuntimeProviders) != 0 {
			t.Errorf("providers = %+v, want none", cfg.Providers)
		}
	})

	t.Run("model present but binary missing", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "minillm")
		t.Setenv("WE_MINILLM_URL", "http://192.0.2.1:11435")
		t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		t.Setenv("HOME", t.TempDir())
		cfg := &config.Config{}
		note, cleanup := ApplyFallback(cfg, t.TempDir(), true)
		defer cleanup()
		if note != "" {
			t.Errorf("note = %q, want empty when spawn fails", note)
		}
		if len(cfg.Providers) != 0 || len(cfg.RuntimeProviders) != 0 || cfg.DefaultModel != "" {
			t.Errorf("cfg mutated on spawn failure: %+v", cfg)
		}
	})
}

// TestApplyFallbackReusesRunningMinillm checks that an already running
// we-minillm is reused, registered as the runtime we/minillm pseudo-model and
// never as the local provider.
func TestApplyFallbackReusesRunningMinillm(t *testing.T) {
	t.Run("minillm mode", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "minillm")
		srv, hits := minillmTestServer(t, minillmRunningBody, http.StatusOK)
		t.Setenv("WE_MINILLM_URL", srv.URL)
		t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
		cfg := &config.Config{}
		note, cleanup := ApplyFallback(cfg, t.TempDir(), true)
		defer cleanup()
		if hits.Load() == 0 {
			t.Error("running we-minillm was not probed")
		}
		if !strings.Contains(note, "using local we-minillm at "+srv.URL+"/v1") {
			t.Errorf("note = %q, want running we-minillm", note)
		}
		if !strings.Contains(note, "model we/minillm") {
			t.Errorf("note = %q, want model we/minillm", note)
		}
		if _, exists := cfg.Providers[localProviderName]; exists {
			t.Errorf("local provider registered for we-minillm: %+v", cfg.Providers)
		}
		provider, ok := cfg.RuntimeProviders[RuntimeProviderName]
		if !ok || provider.BaseURL != srv.URL+"/v1" || provider.API != llm.APIOpenAICompletions {
			t.Errorf("runtime provider = %+v, want openai-completions at %s/v1", provider, srv.URL)
		}
		if _, ok := provider.Models[RuntimeModelID]; !ok {
			t.Errorf("models = %+v, want %s", provider.Models, RuntimeModelID)
		}
		if cfg.DefaultModel != RuntimeRef {
			t.Errorf("DefaultModel = %q, want %s", cfg.DefaultModel, RuntimeRef)
		}
		if entries := cfg.ListModels(); len(entries) != 0 {
			t.Errorf("ListModels = %+v, want runtime model unlisted", entries)
		}
	})

	t.Run("auto mode after ollama and llamacpp", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "auto")
		t.Setenv("WE_OLLAMA_URL", "http://192.0.2.1:11434")
		t.Setenv("WE_LLAMACPP_URL", "http://192.0.2.1:8080/v1")
		srv, hits := minillmTestServer(t, minillmRunningBody, http.StatusOK)
		t.Setenv("WE_MINILLM_URL", srv.URL)
		cfg := &config.Config{}
		note, cleanup := ApplyFallback(cfg, t.TempDir(), false)
		defer cleanup()
		if hits.Load() == 0 {
			t.Error("running we-minillm was not probed in auto mode")
		}
		if !strings.Contains(note, "using local we-minillm at "+srv.URL+"/v1") {
			t.Errorf("note = %q, want running we-minillm", note)
		}
		if cfg.DefaultModel != RuntimeRef {
			t.Errorf("DefaultModel = %q, want %s", cfg.DefaultModel, RuntimeRef)
		}
		if _, ok := cfg.RuntimeProviders[RuntimeProviderName]; !ok {
			t.Errorf("RuntimeProviders = %+v, want we", cfg.RuntimeProviders)
		}
	})

	t.Run("auto mode spawns we-minillm last", func(t *testing.T) {
		t.Setenv("WE_LOCAL_LLM", "auto")
		t.Setenv("WE_OLLAMA_URL", "http://192.0.2.1:11434")
		t.Setenv("WE_LLAMACPP_URL", "http://192.0.2.1:8080/v1")
		t.Setenv("WE_MINILLM_URL", "http://127.0.0.1:1")
		t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
		t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\necho \"listening on http://127.0.0.1:18998\"\nexec sleep 30\n"))
		cfg := &config.Config{}
		note, cleanup := ApplyFallback(cfg, t.TempDir(), true)
		defer cleanup()
		if !strings.Contains(note, "using local we-minillm at http://127.0.0.1:18998/v1") {
			t.Errorf("note = %q, want spawned we-minillm", note)
		}
		if cfg.DefaultModel != RuntimeRef {
			t.Errorf("DefaultModel = %q, want %s", cfg.DefaultModel, RuntimeRef)
		}
		provider, ok := cfg.RuntimeProviders[RuntimeProviderName]
		if !ok || provider.BaseURL != "http://127.0.0.1:18998/v1" {
			t.Errorf("runtime provider = %+v, want spawned we-minillm base", provider)
		}
	})
}

// TestRuntimeRunningServer checks the Runtime lifecycle against a running
// we-minillm test server.
func TestRuntimeRunningServer(t *testing.T) {
	srv, _ := minillmTestServer(t, minillmRunningBody, http.StatusOK)
	t.Setenv("WE_MINILLM_URL", srv.URL)
	rt := NewRuntime(t.TempDir())
	if found := rt.Probe(); found == nil || found.BaseURL != srv.URL+"/v1" {
		t.Fatalf("Probe = %+v, want running we-minillm at %s/v1", found, srv.URL)
	}
	if !rt.Available() {
		t.Error("Available = false, want true for a running server")
	}
	desc, err := rt.Ensure()
	if err != nil {
		t.Fatalf("Ensure error: %v", err)
	}
	if desc != "running at "+srv.URL+"/v1" {
		t.Errorf("Ensure = %q, want running description", desc)
	}
	again, err := rt.Ensure()
	if err != nil || again != desc {
		t.Errorf("second Ensure = %q/%v, want cached %q", again, err, desc)
	}
	cfg := &config.Config{}
	rt.Register(cfg)
	if _, ok := cfg.RuntimeProviders[RuntimeProviderName]; !ok {
		t.Errorf("RuntimeProviders = %+v, want we", cfg.RuntimeProviders)
	}
	status := rt.Status()
	if !strings.Contains(status, "we/minillm: running at "+srv.URL+"/v1") || !strings.Contains(status, "(model qwen3-0.6b)") {
		t.Errorf("Status = %q, want running line", status)
	}
	// Close must never stop a server it did not start.
	rt.Close()
	if ProbeMinillm(srv.URL) == nil {
		t.Error("Close stopped an already running we-minillm server")
	}
}

// TestRuntimeUnavailable checks Runtime with neither server nor install.
func TestRuntimeUnavailable(t *testing.T) {
	t.Setenv("WE_MINILLM_URL", "http://127.0.0.1:1")
	t.Setenv("WE_MINILLM_MODEL", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing-we-minillm"))
	rt := NewRuntime(t.TempDir())
	if found := rt.Probe(); found != nil {
		t.Errorf("Probe = %+v, want nil", found)
	}
	if rt.Available() {
		t.Error("Available = true, want false")
	}
	if _, err := rt.Ensure(); err == nil || err.Error() != unavailableMessage {
		t.Errorf("Ensure error = %v, want %q", err, unavailableMessage)
	}
	cfg := &config.Config{}
	rt.Register(cfg)
	if len(cfg.RuntimeProviders) != 0 {
		t.Errorf("RuntimeProviders = %+v, want none", cfg.RuntimeProviders)
	}
	if status := rt.Status(); status != "we/minillm: unavailable ("+unavailableMessage+")" {
		t.Errorf("Status = %q, want unavailable line", status)
	}
	rt.Close()
}

// TestRuntimeAvailableNotStarted checks Runtime when the executable and the
// weights exist but no server is running.
func TestRuntimeAvailableNotStarted(t *testing.T) {
	t.Setenv("WE_MINILLM_URL", "http://127.0.0.1:1")
	weights := writeModelWeights(t)
	bin := writeFakeMinillm(t, "#!/bin/sh\nexit 0\n")
	t.Setenv("WE_MINILLM_MODEL", weights)
	t.Setenv("WE_MINILLM_BIN", bin)
	rt := NewRuntime(t.TempDir())
	if rt.Probe() != nil {
		t.Error("Probe != nil, want nil without a running server")
	}
	if !rt.Available() {
		t.Error("Available = false, want true with binary and weights")
	}
	wantStatus := "we/minillm: available (not started; binary " + bin + ", weights " + weights + ")"
	if status := rt.Status(); status != wantStatus {
		t.Errorf("Status = %q, want %q", status, wantStatus)
	}
	cfg := &config.Config{}
	rt.Register(cfg)
	provider, ok := cfg.RuntimeProviders[RuntimeProviderName]
	if !ok || provider.BaseURL != "http://127.0.0.1:1/v1" {
		t.Errorf("runtime provider = %+v, want placeholder at http://127.0.0.1:1/v1", provider)
	}
	if _, ok := provider.Models["qwen3-0.6b"]; ok {
		t.Errorf("models = %+v, want only %s", provider.Models, RuntimeModelID)
	}
	// The fake executable exits without printing an address, so spawning fails.
	if _, err := rt.Ensure(); err == nil || err.Error() != unavailableMessage {
		t.Errorf("Ensure error = %v, want %q", err, unavailableMessage)
	}
	rt.Close()
}

// TestRuntimeEnsureStartsAndCloses checks that Ensure spawns a child once and
// that Close terminates it.
func TestRuntimeEnsureStartsAndCloses(t *testing.T) {
	t.Setenv("WE_MINILLM_URL", "http://127.0.0.1:1")
	t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
	t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\necho \"listening on http://127.0.0.1:18999\"\nexec sleep 30\n"))
	rt := NewRuntime(t.TempDir())
	defer rt.Close()
	desc, err := rt.Ensure()
	if err != nil {
		t.Fatalf("Ensure error: %v", err)
	}
	if desc != "started at http://127.0.0.1:18999/v1" {
		t.Errorf("Ensure = %q, want started description", desc)
	}
	again, err := rt.Ensure()
	if err != nil || again != desc {
		t.Errorf("second Ensure = %q/%v, want cached %q", again, err, desc)
	}
	if rt.Probe() == nil {
		t.Error("Probe = nil after Ensure started the child")
	}
	if status := rt.Status(); !strings.Contains(status, "running at http://127.0.0.1:18999/v1") {
		t.Errorf("Status = %q, want running line", status)
	}
	rt.Close()
	rt.Close()
}

// TestProbeMinillmContextWindow checks that the server-advertised
// context_window is used when present and the default otherwise.
func TestProbeMinillmContextWindow(t *testing.T) {
	body := `{"object":"list","data":[{"id":"qwen3-1.7b","object":"model","owned_by":"we-minillm","context_window":24576}]}`
	srv, _ := minillmTestServer(t, body, http.StatusOK)
	found := ProbeMinillm(srv.URL)
	if found == nil || found.ContextWindow != 24576 || found.Model != "qwen3-1.7b" {
		t.Fatalf("ProbeMinillm = %+v, want model qwen3-1.7b context 24576", found)
	}
	// Missing field keeps the default.
	body = `{"object":"list","data":[{"id":"qwen3-0.6b","object":"model","owned_by":"we-minillm"}]}`
	srv2, _ := minillmTestServer(t, body, http.StatusOK)
	if got := ProbeMinillm(srv2.URL); got == nil || got.ContextWindow != DefaultMinillmContext {
		t.Fatalf("ProbeMinillm = %+v, want default context %d", got, DefaultMinillmContext)
	}
}

// TestMinillmModelPathNewest checks that the most recently downloaded catalog
// GGUF wins in the agent models directory.
func TestMinillmModelPathNewest(t *testing.T) {
	t.Setenv("WE_MINILLM_MODEL", "")
	t.Setenv("HOME", t.TempDir())
	agentDir := t.TempDir()
	dir := filepath.Join(agentDir, "models")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(dir, minillmModelFile)
	newFile := filepath.Join(dir, "Qwen3-1.7B-Q4_K_M.gguf")
	for _, f := range []string{oldFile, newFile} {
		if err := os.WriteFile(f, []byte("weights"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	oldTime := time.Now().Add(-time.Hour)
	if err := os.Chtimes(oldFile, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if got := MinillmModelPath(agentDir); got != newFile {
		t.Errorf("MinillmModelPath = %q, want newest %q", got, newFile)
	}
	// Non-GGUF files are ignored.
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := MinillmModelPath(agentDir); got != newFile {
		t.Errorf("MinillmModelPath after txt = %q, want %q", got, newFile)
	}
}

// TestMinillmNeedsDownload checks the first-run download offer predicate.
func TestMinillmNeedsDownload(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("WE_MINILLM_MODEL", "")
	t.Setenv("WE_LOCAL_LLM", "auto")
	t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\nexit 0\n"))
	agentDir := t.TempDir()
	if !MinillmNeedsDownload(agentDir) {
		t.Error("MinillmNeedsDownload = false, want true with executable and no weights")
	}
	t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
	if MinillmNeedsDownload(agentDir) {
		t.Error("MinillmNeedsDownload = true with weights present")
	}
	t.Setenv("WE_MINILLM_MODEL", "")
	t.Setenv("WE_LOCAL_LLM", "off")
	if MinillmNeedsDownload(agentDir) {
		t.Error("MinillmNeedsDownload = true with WE_LOCAL_LLM=off")
	}
}

// TestMinillmModelsAndDownload checks the catalog query and the download
// wrapper around the we-minillm executable.
func TestMinillmModelsAndDownload(t *testing.T) {
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"models\" ]; then\n" +
		"  printf 'qwen3-0.6b\\t396705472\\t16384\\tQwen3-0.6B-Q4_K_M.gguf\\tdefault\\n'\n" +
		"  printf 'qwen3-1.7b\\t1107409472\\t16384\\tQwen3-1.7B-Q4_K_M.gguf\\t-\\n'\n" +
		"  printf 'bad line\\n'\n" +
		"  exit 0\n" +
		"fi\n" +
		"echo 'we-minillm: downloaded 1.0 / 2.0 MB' >&2\n" +
		"echo 'model ready: /tmp/Qwen3-0.6B-Q4_K_M.gguf'\n"
	t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, script))
	models := MinillmModels()
	if len(models) != 2 {
		t.Fatalf("MinillmModels = %+v, want 2 parsed lines", models)
	}
	if models[0].ID != "qwen3-0.6b" || !models[0].Default || models[0].Size != 396705472 || models[0].ContextWindow != 16384 {
		t.Errorf("first model = %+v", models[0])
	}
	if models[1].ID != "qwen3-1.7b" || models[1].Default || models[1].Filename != "Qwen3-1.7B-Q4_K_M.gguf" {
		t.Errorf("second model = %+v", models[1])
	}
	var progress []string
	path, err := DownloadMinillm(context.Background(), t.TempDir(), "qwen3-1.7b", func(line string) { progress = append(progress, line) })
	if err != nil || path != "/tmp/Qwen3-0.6B-Q4_K_M.gguf" {
		t.Fatalf("DownloadMinillm = %q/%v", path, err)
	}
	if len(progress) == 0 || !strings.Contains(progress[0], "downloaded") {
		t.Errorf("progress = %v, want downloader stderr lines", progress)
	}
	// Failure reports the downloader diagnostic line.
	t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\necho 'we-minillm download: boom' >&2\nexit 1\n"))
	if _, err := DownloadMinillm(context.Background(), t.TempDir(), "", nil); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("DownloadMinillm failure = %v, want boom", err)
	}
	// Missing executable and missing output are errors.
	t.Setenv("WE_MINILLM_BIN", filepath.Join(t.TempDir(), "missing"))
	if _, err := DownloadMinillm(context.Background(), t.TempDir(), "", nil); err == nil {
		t.Error("DownloadMinillm without executable = nil error")
	}
	t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\nexit 0\n"))
	if _, err := DownloadMinillm(context.Background(), t.TempDir(), "", nil); err == nil {
		t.Error("DownloadMinillm without model path = nil error")
	}
	t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\nexit 0\n"))
	if got := MinillmModels(); got != nil {
		t.Errorf("MinillmModels on empty output = %+v, want nil", got)
	}
}

// TestStartMinillmWithContext checks that a custom context is passed and
// reported.
func TestStartMinillmWithContext(t *testing.T) {
	t.Setenv("WE_MINILLM_MODEL", writeModelWeights(t))
	t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, "#!/bin/sh\necho \"listening on http://$3\"\nexec sleep 30\n"))
	found, cleanup := StartMinillmWithContext(t.TempDir(), "http://127.0.0.1:18996", 32768)
	defer cleanup()
	if found == nil {
		t.Fatal("StartMinillmWithContext = nil, want found")
	}
	if found.ContextWindow != 32768 {
		t.Errorf("ContextWindow = %d, want 32768", found.ContextWindow)
	}
}

// TestRuntimeOptionsAndDownload checks Runtime context settings and the
// download wrapper.
func TestRuntimeOptionsAndDownload(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("WE_MINILLM_URL", "http://127.0.0.1:1")
	t.Setenv("WE_MINILLM_MODEL", "")
	script := "#!/bin/sh\nif [ \"$1\" = \"models\" ]; then exit 0; fi\n" +
		"echo 'we-minillm: downloaded 1.0 / 2.0 MB' >&2\necho 'model ready: /tmp/m.gguf'\n"
	t.Setenv("WE_MINILLM_BIN", writeFakeMinillm(t, script))
	var nilRuntime *Runtime
	if nilRuntime.NeedsDownload() || nilRuntime.Context() != DefaultMinillmContext {
		t.Error("nil Runtime option helpers returned unexpected values")
	}
	if _, err := nilRuntime.Download(context.Background(), "", nil); err == nil {
		t.Error("nil Runtime Download = nil error")
	}
	rt := NewRuntime(t.TempDir())
	if got := rt.Context(); got != DefaultMinillmContext {
		t.Errorf("Context = %d, want %d", got, DefaultMinillmContext)
	}
	rt.SetContext(32768)
	rt.SetContext(0)
	if got := rt.Context(); got != 32768 {
		t.Errorf("Context after SetContext(0) = %d, want 32768", got)
	}
	rt.Close()
	if !rt.NeedsDownload() {
		t.Error("NeedsDownload = false, want true")
	}
	path, err := rt.Download(context.Background(), "qwen3-0.6b", nil)
	if err != nil || path != "/tmp/m.gguf" {
		t.Errorf("Runtime.Download = %q/%v", path, err)
	}
	rt.Close()
}

// EOF: "localllm_test.go"
