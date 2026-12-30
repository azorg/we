package localllm // import "github.com/azorg/we/internal/localllm"

Package localllm discovers and manages loopback LLM endpoints: an installed
Ollama, an OpenAI-compatible llama.cpp server, and the bundled we-minillm server
exposed as the runtime-only pseudo-model we/minillm.

Runtime-only pseudo-models are registered in Config.RuntimeProviders, so they
resolve like configured providers but are never listed, persisted or validated
as file providers.

CONSTANTS

const (
	// RuntimeProviderName is the reserved provider name of runtime-only
	// pseudo-models (never persisted to models.yaml).
	RuntimeProviderName = "we"

	// RuntimeModelID is the model id of the we/minillm pseudo-model.
	RuntimeModelID = "minillm"

	// RuntimeRef is the canonical reference of the runtime we/minillm model.
	RuntimeRef = RuntimeProviderName + "/" + RuntimeModelID
)

FUNCTIONS

func ApplyFallback(cfg *config.Config, agentDir string, allowSpawn bool) (string, func())
    ApplyFallback registers a loopback local LLM provider when the
    effective configuration has no models: an installed Ollama, an installed
    llama.cpp/OpenAI-compatible server on the default port, or a started
    we-minillm binary when the compact model weights are present. A we-minillm
    server is registered as the runtime-only pseudo-model we/minillm. It returns
    a diagnostic note and a cleanup function for a started child process.

func AvailableMinillm(agentDir string) bool
    AvailableMinillm reports whether a we-minillm endpoint is running or can be
    started (the executable and the model weights are present).

func FindMinillmBinary() string
    FindMinillmBinary locates the we-minillm executable: WE_MINILLM_BIN, next to
    the current we executable, or on PATH.

func MinillmListenAddr(base string) string
    MinillmListenAddr returns the loopback host:port to pass to `we-minillm
    serve -addr`, derived from base (default 127.0.0.1:11435).

func MinillmModelPath(agentDir string) string
    MinillmModelPath resolves the compact model weights path: WE_MINILLM_MODEL,
    then <agent dir>/models/<default file>, then ~/.we/models/<default file>.

func MinillmURL() string
    MinillmURL returns the configured we-minillm base URL (WE_MINILLM_URL
    without a trailing slash) or the loopback default.

func Mode() string
    Mode returns the normalized WE_LOCAL_LLM mode: auto (default), off, ollama,
    llamacpp or minillm.

func RegisterMinillm(cfg *config.Config, found *Found)
    RegisterMinillm registers the runtime we/minillm pseudo-model in cfg using
    the provider discovered as found.

func RuntimeProvider(found *Found) config.Provider
    RuntimeProvider returns the runtime-only provider definition for the
    we/minillm pseudo-model discovered as found.


TYPES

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
    Found describes one discovered local provider endpoint.

func EnsureMinillm(agentDir string) (*Found, func(), error)
    EnsureMinillm reuses a we-minillm server already running at MinillmURL or
    spawns a new one. It returns the discovery error when neither is possible.

func ProbeMinillm(base string) *Found
    ProbeMinillm checks whether a we-minillm server is already running at base.
    Only a loopback http URL is probed, and only a server answering its model
    list with owned_by "we-minillm" is recognised.

func ProbeOllama(base string) *Found
    ProbeOllama checks the Ollama /api/tags endpoint on a loopback address.

func ProbeOpenAICompatible(base, source string) *Found
    ProbeOpenAICompatible checks an OpenAI-compatible /models endpoint on a
    loopback address.

func StartMinillm(agentDir, base string) (*Found, func())
    StartMinillm launches we-minillm serve on the loopback address derived
    from base (or the default 127.0.0.1:11435) and waits for its address line.
    The cleanup function terminates the child.

type Runtime struct {
	// Has unexported fields.
}
    Runtime tracks the runtime we/minillm pseudo-model for one we process.

func NewRuntime(agentDir string) *Runtime
    NewRuntime returns a Runtime for agentDir that has not probed yet.

func (r *Runtime) Available() bool
    Available reports whether we-minillm is running or its executable and model
    weights are present. It never spawns a process.

func (r *Runtime) Close()
    Close stops the child process started by Ensure. An already running
    we-minillm instance is never stopped.

func (r *Runtime) Ensure() (string, error)
    Ensure makes the runtime we/minillm pseudo-model usable: it reuses a
    running server or spawns we-minillm, and returns a short description of
    the outcome such as "running at http://127.0.0.1:11435/v1" or "started at
    http://127.0.0.1:11435/v1". Ensure is idempotent.

func (r *Runtime) Probe() *Found
    Probe performs a loopback probe of the running we-minillm server and caches
    the result. It never spawns a process.

func (r *Runtime) Register(cfg *config.Config)
    Register registers the runtime we/minillm pseudo-model in cfg. When the
    server was not discovered yet but is available, a placeholder endpoint
    on the configured base URL is registered so the pseudo-model can still be
    selected.

func (r *Runtime) Status() string
    Status returns a one-line human-readable state of the runtime pseudo-model.

