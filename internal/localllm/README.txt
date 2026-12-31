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
const (

	// DefaultMinillmContext is the context window used for the we/minillm
	// pseudo-model when neither the server nor the caller specifies one.
	DefaultMinillmContext = 16384
)
    Local discovery defaults and bounds.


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

func DownloadMinillm(ctx context.Context, agentDir, modelID string, progress func(string)) (string, error)
    DownloadMinillm runs `we-minillm download -model modelID` into the agent's
    models directory and returns the ready model path. progress receives
    diagnostic lines from the downloader when non-nil.

func FindMinillmBinary() string
    FindMinillmBinary locates the we-minillm executable: WE_MINILLM_BIN, next to
    the current we executable, or on PATH.

func MinillmListenAddr(base string) string
    MinillmListenAddr returns the loopback host:port to pass to `we-minillm
    serve -addr`, derived from base (default 127.0.0.1:11435).

func MinillmModelPath(agentDir string) string
    MinillmModelPath resolves the model weights path: WE_MINILLM_MODEL, then the
    most recently downloaded catalog GGUF in <agent dir>/models and ~/.we/models
    (the default 0.6B file wins ties in modification time).

func MinillmNeedsDownload(agentDir string) bool
    MinillmNeedsDownload reports whether the zero-config fallback offers the
    we/minillm executable but its model weights are not downloaded yet.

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
    StartMinillm launches we-minillm serve on the loopback address derived from
    base (or the default 127.0.0.1:11435) with the default context window and
    waits for its address line. The cleanup function terminates the child.

func StartMinillmWithContext(agentDir, base string, contextWindow int) (*Found, func())
    StartMinillmWithContext launches we-minillm serve like StartMinillm but with
    an explicit context window in tokens (0 uses the default).

type MinillmModel struct {
	// ID is the model identifier accepted by `we-minillm download -model`.
	ID string

	// Filename is the GGUF file name in the models directory.
	Filename string

	// Size is the download size in bytes.
	Size int64

	// ContextWindow is the default serving context in tokens.
	ContextWindow int

	// Default reports whether this is the default model.
	Default bool
}
    MinillmModel describes one downloadable we-minillm model.

func MinillmModels() []MinillmModel
    MinillmModels asks the we-minillm executable for its download catalog.
    It returns nil when the executable is missing or its output is unusable.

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

func (r *Runtime) Context() int
    Context reports the context window used when Ensure spawns we-minillm.

func (r *Runtime) Download(ctx context.Context, modelID string, progress func(string)) (string, error)
    Download downloads the given catalog model into the agent models directory
    and returns the ready path. progress receives diagnostic lines when non-nil.

func (r *Runtime) Ensure() (string, error)
    Ensure makes the runtime we/minillm pseudo-model usable: it reuses a
    running server or spawns we-minillm, and returns a short description of
    the outcome such as "running at http://127.0.0.1:11435/v1" or "started at
    http://127.0.0.1:11435/v1". Ensure is idempotent.

func (r *Runtime) NeedsDownload() bool
    NeedsDownload reports whether the we-minillm executable is present but the
    model weights are not downloaded yet, so the first-run offer should ask.
    A running server never needs a download.

func (r *Runtime) Probe() *Found
    Probe performs a loopback probe of the running we-minillm server and caches
    the result. It never spawns a process.

func (r *Runtime) Register(cfg *config.Config)
    Register registers the runtime we/minillm pseudo-model in cfg. When the
    server was not discovered yet but is available, a placeholder endpoint
    on the configured base URL is registered so the pseudo-model can still be
    selected.

func (r *Runtime) SetContext(n int)
    SetContext sets the context window in tokens used when Ensure spawns a new
    we-minillm server. An already running server keeps its own context window.

func (r *Runtime) Status() string
    Status returns a one-line human-readable state of the runtime pseudo-model.

