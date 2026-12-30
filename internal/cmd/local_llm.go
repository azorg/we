// File: "local_llm.go"

package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

// Local zero-config LLM fallback defaults and bounds.
const (
	// defaultLocalOllamaURL is the conventional Ollama endpoint.
	defaultLocalOllamaURL = "http://127.0.0.1:11434"

	// defaultLocalOpenAIURL is the conventional llama.cpp/OpenAI-compatible base.
	defaultLocalOpenAIURL = "http://127.0.0.1:8080/v1"

	// defaultLocalMinillmURL is the conventional loopback endpoint of an
	// already running we-minillm server (probed before spawning a new one).
	defaultLocalMinillmURL = "http://127.0.0.1:11435"

	// localLLMMinillmModelFile is the default Qwen3-0.6B Q4_K_M GGUF file name
	// served by we-minillm.
	localLLMMinillmModelFile = "Qwen3-0.6B-Q4_K_M.gguf"

	// localLLMMinillmModelID is the model identifier served by we-minillm.
	localLLMMinillmModelID = "qwen3-0.6b"

	// localLLMProviderName is the provider name registered for the discovered
	// local model when models.yaml has no configured models.
	localLLMProviderName = "local"

	// localLLMProbeTimeout bounds one loopback probe.
	localLLMProbeTimeout = 400 * time.Millisecond

	// localLLMStartTimeout bounds waiting for we-minillm to report its address.
	localLLMStartTimeout = 30 * time.Second
)

// localLLMMode returns the normalized WE_LOCAL_LLM mode: auto (default), off,
// ollama, llamacpp or minillm.
func localLLMMode() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WE_LOCAL_LLM"))) {
	case "", "auto", "on", "1", "true", "yes":
		return "auto"
	case "off", "0", "false", "no", "disabled":
		return "off"
	case "ollama":
		return "ollama"
	case "llamacpp", "llama.cpp", "llama-cpp", "openai":
		return "llamacpp"
	case "minillm", "we-minillm":
		return "minillm"
	default:
		return "auto"
	}
}

// localLLMFound describes one discovered local provider endpoint.
type localLLMFound struct {
	// api is the canonical provider API identifier.
	api string

	// baseURL is the provider base URL (for OpenAI-compatible APIs includes /v1).
	baseURL string

	// model is the discovered model identifier.
	model string

	// contextWindow is the model context size in tokens (0: unknown).
	contextWindow int

	// tools reports whether the endpoint advertises tool-call support.
	tools bool

	// source names the discovery source for diagnostics.
	source string
}

// applyLocalLLMFallback registers a loopback local LLM provider when the
// effective configuration has no models: an installed Ollama, an installed
// llama.cpp/OpenAI-compatible server on the default port, or a started
// we-minillm binary when the compact model weights are present. It returns a
// diagnostic note and a cleanup function for a started child process.
func applyLocalLLMFallback(cfg *config.Config, agentDir string, allowSpawn bool) (string, func()) {
	noop := func() {}
	if cfg == nil {
		return "", noop
	}
	mode := localLLMMode()
	if mode == "off" || len(cfg.ListModels()) > 0 {
		return "", noop
	}
	if _, exists := cfg.Providers[localLLMProviderName]; exists {
		return "", noop
	}
	ollamaURL := strings.TrimRight(strings.TrimSpace(os.Getenv("WE_OLLAMA_URL")), "/")
	if ollamaURL == "" {
		ollamaURL = defaultLocalOllamaURL
	}
	openaiURL := strings.TrimRight(strings.TrimSpace(os.Getenv("WE_LLAMACPP_URL")), "/")
	if openaiURL == "" {
		openaiURL = defaultLocalOpenAIURL
	}
	minillmURL := strings.TrimRight(strings.TrimSpace(os.Getenv("WE_MINILLM_URL")), "/")
	if minillmURL == "" {
		minillmURL = defaultLocalMinillmURL
	}
	var found *localLLMFound
	cleanup := noop
	switch mode {
	case "ollama":
		found = probeOllama(ollamaURL)
	case "llamacpp":
		found = probeOpenAICompatible(openaiURL, "llamacpp")
	case "minillm":
		found = probeMinillm(minillmURL)
		if found == nil && allowSpawn {
			found, cleanup = startMinillm(agentDir, minillmURL)
			if found == nil {
				found = probeMinillm(minillmURL)
			}
		}
	default:
		if found = probeOllama(ollamaURL); found == nil {
			found = probeOpenAICompatible(openaiURL, "llamacpp")
		}
		if found == nil {
			found = probeMinillm(minillmURL)
		}
		if found == nil && allowSpawn {
			found, cleanup = startMinillm(agentDir, minillmURL)
			if found == nil {
				found = probeMinillm(minillmURL)
			}
		}
	}
	if found == nil {
		return "", noop
	}
	modelCfg := config.Model{
		Name:          found.source + " " + found.model,
		ContextWindow: found.contextWindow,
		Tools:         found.tools,
	}
	provider := config.Provider{
		API:     found.api,
		BaseURL: found.baseURL,
		Models:  map[string]config.Model{found.model: modelCfg},
	}
	cfg.ProvidersMap()[localLLMProviderName] = provider
	ref := localLLMProviderName + "/" + found.model
	if strings.TrimSpace(cfg.DefaultModel) == "" {
		cfg.DefaultModel = ref
	}
	note := fmt.Sprintf("no models configured: using local %s at %s (model %s); set WE_LOCAL_LLM=off to disable", found.source, found.baseURL, found.model)
	return note, cleanup
}

// loopbackHTTPClient returns a short-timeout client for loopback probes.
func loopbackHTTPClient() *http.Client {
	return &http.Client{Timeout: localLLMProbeTimeout}
}

// isLoopbackURL reports whether raw is an http URL pointing at a loopback host.
func isLoopbackURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "http" || u.Host == "" {
		return false
	}
	host := strings.Trim(strings.ToLower(u.Hostname()), "[]")
	if host == "localhost" {
		return true
	}
	ip := parseIP(host)
	return ip != nil && ip.IsLoopback()
}

// probeOllama checks the Ollama /api/tags endpoint on a loopback address.
func probeOllama(base string) *localLLMFound {
	if !isLoopbackURL(base) {
		return nil
	}
	body, ok := getLoopbackJSON(strings.TrimRight(base, "/") + "/api/tags")
	if !ok {
		return nil
	}
	var tags struct {
		Models []struct {
			Name          string   `json:"name"`
			Model         string   `json:"model"`
			ContextLength int      `json:"context_length"`
			Capabilities  []string `json:"capabilities"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &tags); err != nil || len(tags.Models) == 0 {
		return nil
	}
	first := tags.Models[0]
	name := strings.TrimSpace(first.Model)
	if name == "" {
		name = strings.TrimSpace(first.Name)
	}
	if name == "" {
		return nil
	}
	tools := false
	for _, c := range first.Capabilities {
		if strings.EqualFold(strings.TrimSpace(c), "tools") {
			tools = true
		}
	}
	ctxWindow := first.ContextLength
	if ctxWindow <= 0 {
		ctxWindow = 8192
	}
	return &localLLMFound{
		api:           llm.APIOllama,
		baseURL:       strings.TrimRight(base, "/"),
		model:         name,
		contextWindow: ctxWindow,
		tools:         tools,
		source:        "ollama",
	}
}

// probeOpenAICompatible checks an OpenAI-compatible /models endpoint on a
// loopback address.
func probeOpenAICompatible(base, source string) *localLLMFound {
	if !isLoopbackURL(base) {
		return nil
	}
	base = strings.TrimRight(base, "/")
	endpoint := base + "/models"
	if strings.HasSuffix(base, "/v1") {
		endpoint = base + "/models"
	} else {
		endpoint = base + "/v1/models"
		base = base + "/v1"
	}
	body, ok := getLoopbackJSON(endpoint)
	if !ok {
		return nil
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil || len(list.Data) == 0 {
		return nil
	}
	id := strings.TrimSpace(list.Data[0].ID)
	if id == "" {
		return nil
	}
	return &localLLMFound{
		api:           llm.APIOpenAICompletions,
		baseURL:       base,
		model:         id,
		contextWindow: 8192,
		tools:         false,
		source:        source,
	}
}

// probeMinillm checks whether a we-minillm server is already running at base.
// Only a loopback http URL is probed, and only a server answering its model
// list with owned_by "we-minillm" is recognised.
func probeMinillm(base string) *localLLMFound {
	if !isLoopbackURL(base) {
		return nil
	}
	base = strings.TrimRight(base, "/")
	endpoint := base + "/v1/models"
	if strings.HasSuffix(base, "/v1") {
		endpoint = base + "/models"
	} else {
		base = base + "/v1"
	}
	body, ok := getLoopbackJSON(endpoint)
	if !ok {
		return nil
	}
	var list struct {
		Data []struct {
			ID      string `json:"id"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil || len(list.Data) == 0 {
		return nil
	}
	first := list.Data[0]
	if strings.TrimSpace(first.OwnedBy) != "we-minillm" {
		return nil
	}
	id := strings.TrimSpace(first.ID)
	if id == "" {
		return nil
	}
	return &localLLMFound{
		api:           llm.APIOpenAICompletions,
		baseURL:       base,
		model:         id,
		contextWindow: 8192,
		tools:         false,
		source:        "we-minillm",
	}
}

// minillmListenAddr returns the loopback host:port to pass to `we-minillm
// serve -addr`, derived from the probe URL (default 127.0.0.1:11435).
func minillmListenAddr(base string) string {
	const fallback = "127.0.0.1:11435"
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Host == "" || !isLoopbackURL(base) {
		return fallback
	}
	return u.Host
}

// getLoopbackJSON performs a bounded loopback GET and returns the body.
func getLoopbackJSON(endpoint string) ([]byte, bool) {
	// #nosec G107 -- endpoint is a loopback-local URL validated by isLoopbackURL
	resp, err := loopbackHTTPClient().Get(endpoint)
	if err != nil {
		return nil, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, false
	}
	return body, true
}

// findMinillmBinary locates the we-minillm executable: WE_MINILLM_BIN, next to
// the current we executable, or on PATH.
func findMinillmBinary() string {
	if v := strings.TrimSpace(os.Getenv("WE_MINILLM_BIN")); v != "" {
		return v
	}
	name := "we-minillm"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), name)
		if info, statErr := os.Stat(cand); statErr == nil && !info.IsDir() {
			return cand
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}

// minillmModelPath resolves the compact model weights path: WE_MINILLM_MODEL,
// then <agent dir>/models/<default file>, then ~/.we/models/<default file>.
func minillmModelPath(agentDir string) string {
	if v := strings.TrimSpace(os.Getenv("WE_MINILLM_MODEL")); v != "" {
		return v
	}
	candidates := []string{}
	if strings.TrimSpace(agentDir) != "" {
		candidates = append(candidates, filepath.Join(agentDir, "models", localLLMMinillmModelFile))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".we", "models", localLLMMinillmModelFile))
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.Mode().IsRegular() {
			return c
		}
	}
	return ""
}

// startMinillm launches we-minillm serve on the loopback address derived from
// base (or the default 127.0.0.1:11435) and waits for its address line. The
// cleanup function terminates the child.
func startMinillm(agentDir, base string) (*localLLMFound, func()) {
	noop := func() {}
	modelPath := minillmModelPath(agentDir)
	if modelPath == "" {
		return nil, noop
	}
	bin := findMinillmBinary()
	if bin == "" {
		return nil, noop
	}
	ctx, cancel := context.WithCancel(context.Background())
	// #nosec G304 G204 -- binary path comes from WE_MINILLM_BIN, the we
	// executable directory, or PATH; arguments are fixed flags only
	cmd := exec.CommandContext(ctx, bin, "serve", "-addr", minillmListenAddr(base), "-model", modelPath)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, noop
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, noop
	}
	cleanup := func() {
		cancel()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}
	lines := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		if sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	select {
	case line, ok := <-lines:
		if !ok {
			cleanup()
			return nil, noop
		}
		const prefix = "listening on "
		idx := strings.Index(line, prefix)
		if idx < 0 {
			cleanup()
			return nil, noop
		}
		addr := strings.TrimSpace(line[idx+len(prefix):])
		if !isLoopbackURL(addr) {
			cleanup()
			return nil, noop
		}
		return &localLLMFound{
			api:           llm.APIOpenAICompletions,
			baseURL:       strings.TrimRight(addr, "/") + "/v1",
			model:         localLLMMinillmModelID,
			contextWindow: 8192,
			tools:         false,
			source:        "we-minillm",
		}, cleanup
	case <-time.After(localLLMStartTimeout):
		cleanup()
		return nil, noop
	}
}

// EOF: "local_llm.go"
