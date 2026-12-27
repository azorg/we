package calibrate // import "github.com/azorg/we/internal/calibrate"

Package calibrate implements the deterministic needle-in-a-haystack benchmark
used to estimate local LLM energy per token from a configured power draw and
provider-reported token usage.

CONSTANTS

const (
	// NeedleCode is the deterministic hidden code used by the benchmark.
	NeedleCode = "NEEDLE-WE-7F3A9C"

	// MaxRuns caps repeated benchmark calls.
	MaxRuns = 100

	// MaxContextTokens caps the approximate prompt token budget.
	MaxContextTokens = 1_000_000

	// MinContextTokens is the minimum accepted context token budget.
	MinContextTokens = 64

	// MinMaxTokens is the minimum model max-tokens for the benchmark.
	MinMaxTokens = 32

	// MinRuns is the minimum accepted number of calibration runs.
	MinRuns = 1
)
    Immutable calibration limits and benchmark constants.

const (
	// DefaultContextTokens is the default approximate prompt token budget.
	DefaultContextTokens = 4096

	// DefaultRuns is the default number of benchmark runs.
	DefaultRuns = 3

	// DefaultMaxTokens leaves room for reasoning models to emit the answer.
	DefaultMaxTokens = 512

	// DefaultTimeout bounds each provider request during calibration.
	DefaultTimeout = time.Duration(config.DefaultLLMTimeoutSeconds) * time.Second
)
    Default calibration benchmark parameters.


FUNCTIONS

func NeedlePrompt(contextTokens int) string
    NeedlePrompt builds a deterministic needle-in-a-haystack prompt with about
    contextTokens words and the hidden code in the middle.


TYPES

type Options struct {
	// Cfg is the loaded configuration (used only for model metadata).
	Cfg config.Config

	// Resolved is the selected provider/model and effective endpoint.
	Resolved config.Resolved

	// APIKey is the resolved provider credential (may be empty for local models).
	APIKey string

	// Dir is the agent directory used when saving models.yaml (default: config.DefaultDir()).
	Dir string

	// Path optionally overrides the configuration file path.
	Path string

	// PowerWatts is the assumed power draw; when PowerWattsSet is false the
	// model's configured power-watts is used.
	PowerWatts    float64
	PowerWattsSet bool

	// EnergyPriceKWh optionally updates the model's electricity price.
	EnergyPriceKWh    float64
	EnergyPriceKWhSet bool

	// Currency optionally updates the model currency code.
	Currency string

	// Benchmark is the benchmark name (v1: "needle").
	Benchmark string

	// ContextTokens is the approximate prompt token budget (default 4096).
	ContextTokens int

	// Runs is the number of benchmark calls (default 3).
	Runs int

	// Timeout bounds each provider request (default 90s).
	Timeout time.Duration

	// Progress optionally reports benchmark progress.
	Progress func(Progress)
}
    Options configures one calibration run.

type Progress struct {
	Run    int
	Total  int
	Phase  string
	Detail string
}
    Progress describes one calibration progress event.

type Result struct {
	Ref             string      `json:"ref"`
	Provider        string      `json:"provider"`
	Model           string      `json:"model"`
	Benchmark       string      `json:"benchmark"`
	ContextTokens   int         `json:"context-tokens"`
	Runs            int         `json:"runs"`
	PowerWatts      float64     `json:"power-watts"`
	EnergyPriceKWh  float64     `json:"energy-price-kwh,omitempty"`
	Currency        string      `json:"currency"`
	EnergyJPerToken float64     `json:"energy-j-per-token"`
	KWhPer1M        float64     `json:"kwh-per-1m-tokens"`
	EstCostPer1M    float64     `json:"estimated-cost-per-1m,omitempty"`
	CostKnown       bool        `json:"cost-known"`
	RunResults      []RunResult `json:"run-results"`
}
    Result is the complete calibration result saved to the model configuration.

func Run(ctx context.Context, opts Options) (Result, error)
    Run executes the benchmark, saves energy-j-per-token into models.yaml,
    and returns the computed result.

type RunResult struct {
	Run          int     `json:"run"`
	DurationMs   int64   `json:"duration-ms"`
	InputTokens  int     `json:"input-tokens"`
	OutputTokens int     `json:"output-tokens"`
	TotalTokens  int     `json:"total-tokens"`
	EnergyJ      float64 `json:"energy-j"`
	JPerToken    float64 `json:"j-per-token"`
	KWh          float64 `json:"kwh"`
	NeedleFound  bool    `json:"needle-found"`
}
    RunResult holds one benchmark call result.

