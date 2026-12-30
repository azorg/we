// File: "localllm.go"

// Package localllm discovers and manages loopback LLM endpoints: an installed
// Ollama, an OpenAI-compatible llama.cpp server, and the bundled we-minillm
// server exposed as the runtime-only pseudo-model we/minillm.
//
// Runtime-only pseudo-models are registered in Config.RuntimeProviders, so
// they resolve like configured providers but are never listed, persisted or
// validated as file providers.
package localllm

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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

const (
	// RuntimeProviderName is the reserved provider name of runtime-only
	// pseudo-models (never persisted to models.yaml).
	RuntimeProviderName = "we"

	// RuntimeModelID is the model id of the we/minillm pseudo-model.
	RuntimeModelID = "minillm"

	// RuntimeRef is the canonical reference of the runtime we/minillm model.
	RuntimeRef = RuntimeProviderName + "/" + RuntimeModelID
)

// Local discovery defaults and bounds.
const (
	// defaultOllamaURL is the conventional Ollama endpoint.
	defaultOllamaURL = "http://127.0.0.1:11434"

	// defaultOpenAIURL is the conventional llama.cpp/OpenAI-compatible base.
	defaultOpenAIURL = "http://127.0.0.1:8080/v1"

	// defaultMinillmURL is the conventional loopback endpoint of an already
	// running we-minillm server (probed before spawning a new one).
	defaultMinillmURL = "http://127.0.0.1:11435"

	// minillmModelFile is the default Qwen3-0.6B Q4_K_M GGUF file name served
	// by we-minillm.
	minillmModelFile = "Qwen3-0.6B-Q4_K_M.gguf"

	// minillmModelID is the model identifier served by we-minillm.
	minillmModelID = "qwen3-0.6b"

	// minillmSource names the we-minillm discovery source.
	minillmSource = "we-minillm"

	// localProviderName is the provider name registered for a discovered local
	// model when models.yaml has no configured models.
	localProviderName = "local"

	// probeTimeout bounds one loopback probe.
	probeTimeout = 400 * time.Millisecond

	// startTimeout bounds waiting for we-minillm to report its address.
	startTimeout = 30 * time.Second

	// defaultRuntimeContextWindow is the context window assumed for the
	// we/minillm pseudo-model when the discovery reports none.
	defaultRuntimeContextWindow = 8192

	// unavailableMessage explains why the we-minillm pseudo-model cannot run.
	unavailableMessage = "we-minillm is not available (need the we-minillm executable and the model weights; run we-minillm download)"
)

// Found describes one discovered local provider endpoint.
type Found struct {
	// API is the canonical provider API identifier.
	API string

	// BaseURL is the provider base URL (for OpenAI-compatible APIs includes /v1).
	BaseURL string

	// Model is the discovered model identifier.
	Model string

	// ContextWindow is the model context size in tokens (0: unknown).
	ContextWindow int

	// Tools reports whether the endpoint advertises tool-call support.
	Tools bool

	// Source names the discovery source for diagnostics.
	Source string
}

// Mode returns the normalized WE_LOCAL_LLM mode: auto (default), off,
// ollama, llamacpp or minillm.
func Mode() string {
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

// MinillmURL returns the configured we-minillm base URL (WE_MINILLM_URL
// without a trailing slash) or the loopback default.
func MinillmURL() string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("WE_MINILLM_URL")), "/")
	if base == "" {
		return defaultMinillmURL
	}
	return base
}

// MinillmListenAddr returns the loopback host:port to pass to `we-minillm
// serve -addr`, derived from base (default 127.0.0.1:11435).
func MinillmListenAddr(base string) string {
	const fallback = "127.0.0.1:11435"
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Host == "" || !isLoopbackURL(base) {
		return fallback
	}
	return u.Host
}

// envBaseURL returns the trailing-slash-trimmed environment URL or def.
func envBaseURL(env, def string) string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv(env)), "/"); v != "" {
		return v
	}
	return def
}

// loopbackHTTPClient returns a short-timeout client for loopback probes.
func loopbackHTTPClient() *http.Client {
	return &http.Client{Timeout: probeTimeout}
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
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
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

// ProbeOllama checks the Ollama /api/tags endpoint on a loopback address.
func ProbeOllama(base string) *Found {
	if !isLoopbackURL(base) {
		return nil
	}
	body, ok := getLoopbackJSON(strings.TrimRight(base, "/") + "/api/tags")
	if !ok {
		return nil
	}
	var tags struct {
		Models []map[string]json.RawMessage `json:"models"`
	}
	if err := json.Unmarshal(body, &tags); err != nil || len(tags.Models) == 0 {
		return nil
	}
	first := tags.Models[0]
	name := strings.TrimSpace(rawString(first["model"]))
	if name == "" {
		name = strings.TrimSpace(rawString(first["name"]))
	}
	if name == "" {
		return nil
	}
	tools := false
	var capabilities []string
	if raw, ok := first["capabilities"]; ok {
		if err := json.Unmarshal(raw, &capabilities); err != nil {
			return nil
		}
	}
	for _, c := range capabilities {
		if strings.EqualFold(strings.TrimSpace(c), "tools") {
			tools = true
		}
	}
	ctxWindow := rawInt(first["context_length"])
	if ctxWindow <= 0 {
		ctxWindow = defaultRuntimeContextWindow
	}
	return &Found{
		API:           llm.APIOllama,
		BaseURL:       strings.TrimRight(base, "/"),
		Model:         name,
		ContextWindow: ctxWindow,
		Tools:         tools,
		Source:        "ollama",
	}
}

// rawString decodes a JSON string value from a raw object member.
func rawString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

// rawInt decodes a JSON number value from a raw object member (0 when the
// member is absent or not a number).
func rawInt(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0
	}
	return n
}

// ProbeOpenAICompatible checks an OpenAI-compatible /models endpoint on a
// loopback address.
func ProbeOpenAICompatible(base, source string) *Found {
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
		Data []map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil || len(list.Data) == 0 {
		return nil
	}
	id := strings.TrimSpace(rawString(list.Data[0]["id"]))
	if id == "" {
		return nil
	}
	return &Found{
		API:           llm.APIOpenAICompletions,
		BaseURL:       base,
		Model:         id,
		ContextWindow: defaultRuntimeContextWindow,
		Tools:         false,
		Source:        source,
	}
}

// ProbeMinillm checks whether a we-minillm server is already running at base.
// Only a loopback http URL is probed, and only a server answering its model
// list with owned_by "we-minillm" is recognised.
func ProbeMinillm(base string) *Found {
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
		Data []map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil || len(list.Data) == 0 {
		return nil
	}
	first := list.Data[0]
	if strings.TrimSpace(rawString(first["owned_by"])) != minillmSource {
		return nil
	}
	id := strings.TrimSpace(rawString(first["id"]))
	if id == "" {
		return nil
	}
	return &Found{
		API:           llm.APIOpenAICompletions,
		BaseURL:       base,
		Model:         id,
		ContextWindow: defaultRuntimeContextWindow,
		Tools:         false,
		Source:        minillmSource,
	}
}

// FindMinillmBinary locates the we-minillm executable: WE_MINILLM_BIN, next to
// the current we executable, or on PATH.
func FindMinillmBinary() string {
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

// MinillmModelPath resolves the compact model weights path: WE_MINILLM_MODEL,
// then <agent dir>/models/<default file>, then ~/.we/models/<default file>.
func MinillmModelPath(agentDir string) string {
	if v := strings.TrimSpace(os.Getenv("WE_MINILLM_MODEL")); v != "" {
		return v
	}
	candidates := []string{}
	if strings.TrimSpace(agentDir) != "" {
		candidates = append(candidates, filepath.Join(agentDir, "models", minillmModelFile))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".we", "models", minillmModelFile))
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.Mode().IsRegular() {
			return c
		}
	}
	return ""
}

// StartMinillm launches we-minillm serve on the loopback address derived from
// base (or the default 127.0.0.1:11435) and waits for its address line. The
// cleanup function terminates the child.
func StartMinillm(agentDir, base string) (*Found, func()) {
	noop := func() {}
	modelPath := MinillmModelPath(agentDir)
	if modelPath == "" {
		return nil, noop
	}
	bin := FindMinillmBinary()
	if bin == "" {
		return nil, noop
	}
	ctx, cancel := context.WithCancel(context.Background())
	// #nosec G304 G204 -- binary path comes from WE_MINILLM_BIN, the we
	// executable directory, or PATH; arguments are fixed flags only
	cmd := exec.CommandContext(ctx, bin, "serve", "-addr", MinillmListenAddr(base), "-model", modelPath)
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
		return &Found{
			API:           llm.APIOpenAICompletions,
			BaseURL:       ensureV1(addr),
			Model:         minillmModelID,
			ContextWindow: defaultRuntimeContextWindow,
			Tools:         false,
			Source:        minillmSource,
		}, cleanup
	case <-time.After(startTimeout):
		cleanup()
		return nil, noop
	}
}

// EnsureMinillm reuses a we-minillm server already running at MinillmURL or
// spawns a new one. It returns the discovery error when neither is possible.
func EnsureMinillm(agentDir string) (*Found, func(), error) {
	noop := func() {}
	if found := ProbeMinillm(MinillmURL()); found != nil {
		return found, noop, nil
	}
	if found, cleanup := StartMinillm(agentDir, MinillmURL()); found != nil {
		return found, cleanup, nil
	}
	return nil, noop, errors.New(unavailableMessage)
}

// AvailableMinillm reports whether a we-minillm endpoint is running or can be
// started (the executable and the model weights are present).
func AvailableMinillm(agentDir string) bool {
	if ProbeMinillm(MinillmURL()) != nil {
		return true
	}
	return FindMinillmBinary() != "" && MinillmModelPath(agentDir) != ""
}

// ensureV1 normalises base to an OpenAI-compatible .../v1 base URL.
func ensureV1(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return ""
	}
	if strings.HasSuffix(base, "/v1") {
		return base
	}
	return base + "/v1"
}

// RuntimeProvider returns the runtime-only provider definition for the
// we/minillm pseudo-model discovered as found.
func RuntimeProvider(found *Found) config.Provider {
	ctxWindow := 0
	base := ""
	if found != nil {
		ctxWindow = found.ContextWindow
		base = ensureV1(found.BaseURL)
	}
	if ctxWindow <= 0 {
		ctxWindow = defaultRuntimeContextWindow
	}
	return config.Provider{
		API:     llm.APIOpenAICompletions,
		BaseURL: base,
		Models: map[string]config.Model{
			RuntimeModelID: {
				Name:          minillmSource,
				ContextWindow: ctxWindow,
				Tools:         false,
			},
		},
	}
}

// RegisterMinillm registers the runtime we/minillm pseudo-model in cfg using
// the provider discovered as found.
func RegisterMinillm(cfg *config.Config, found *Found) {
	if cfg == nil || found == nil {
		return
	}
	if cfg.RuntimeProviders == nil {
		cfg.RuntimeProviders = map[string]config.Provider{}
	}
	cfg.RuntimeProviders[RuntimeProviderName] = RuntimeProvider(found)
}

// ApplyFallback registers a loopback local LLM provider when the effective
// configuration has no models: an installed Ollama, an installed
// llama.cpp/OpenAI-compatible server on the default port, or a started
// we-minillm binary when the compact model weights are present. A we-minillm
// server is registered as the runtime-only pseudo-model we/minillm. It returns
// a diagnostic note and a cleanup function for a started child process.
func ApplyFallback(cfg *config.Config, agentDir string, allowSpawn bool) (string, func()) {
	noop := func() {}
	if cfg == nil {
		return "", noop
	}
	mode := Mode()
	if mode == "off" || len(cfg.ListModels()) > 0 {
		return "", noop
	}
	if _, exists := cfg.Providers[localProviderName]; exists {
		return "", noop
	}
	ollamaURL := envBaseURL("WE_OLLAMA_URL", defaultOllamaURL)
	openaiURL := envBaseURL("WE_LLAMACPP_URL", defaultOpenAIURL)
	minillmURL := MinillmURL()
	var found *Found
	cleanup := noop
	switch mode {
	case "ollama":
		found = ProbeOllama(ollamaURL)
	case "llamacpp":
		found = ProbeOpenAICompatible(openaiURL, "llamacpp")
	case "minillm":
		found = ProbeMinillm(minillmURL)
		if found == nil && allowSpawn {
			if f, c, err := EnsureMinillm(agentDir); err == nil {
				found, cleanup = f, c
			}
		}
	default:
		if found = ProbeOllama(ollamaURL); found == nil {
			found = ProbeOpenAICompatible(openaiURL, "llamacpp")
		}
		if found == nil {
			found = ProbeMinillm(minillmURL)
		}
		if found == nil && allowSpawn {
			if f, c, err := EnsureMinillm(agentDir); err == nil {
				found, cleanup = f, c
			}
		}
	}
	if found == nil {
		return "", noop
	}
	if found.Source == minillmSource {
		RegisterMinillm(cfg, found)
		if strings.TrimSpace(cfg.DefaultModel) == "" {
			cfg.DefaultModel = RuntimeRef
		}
		note := fmt.Sprintf("no models configured: using local %s at %s (model %s); set WE_LOCAL_LLM=off to disable", minillmSource, found.BaseURL, RuntimeRef)
		return note, cleanup
	}
	modelCfg := config.Model{
		Name:          found.Source + " " + found.Model,
		ContextWindow: found.ContextWindow,
		Tools:         found.Tools,
	}
	provider := config.Provider{
		API:     found.API,
		BaseURL: found.BaseURL,
		Models:  map[string]config.Model{found.Model: modelCfg},
	}
	cfg.ProvidersMap()[localProviderName] = provider
	ref := localProviderName + "/" + found.Model
	if strings.TrimSpace(cfg.DefaultModel) == "" {
		cfg.DefaultModel = ref
	}
	note := fmt.Sprintf("no models configured: using local %s at %s (model %s); set WE_LOCAL_LLM=off to disable", found.Source, found.BaseURL, found.Model)
	return note, cleanup
}

// EOF: "localllm.go"
