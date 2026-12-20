// File: "calibrate.go"

package calibrate

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

const (
	// NeedleCode is the deterministic hidden code used by the benchmark.
	NeedleCode = "NEEDLE-WE-7F3A9C"
	// DefaultContextTokens is the default approximate prompt token budget.
	DefaultContextTokens = 4096
	// DefaultRuns is the default number of benchmark runs.
	DefaultRuns = 3
	// MaxRuns caps repeated benchmark calls.
	MaxRuns = 100
	// MaxContextTokens caps the approximate prompt token budget.
	MaxContextTokens = 1_000_000
	// defaultMaxTokens leaves room for reasoning models to emit the answer.
	defaultMaxTokens = 512
)

// Options configures one calibration run.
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

// Progress describes one calibration progress event.
type Progress struct {
	Run    int
	Total  int
	Phase  string
	Detail string
}

// RunResult holds one benchmark call result.
type RunResult struct {
	Run          int     `json:"run"`
	DurationMs   int64   `json:"duration_ms"`
	InputTokens  int     `json:"input_tokens"`
	OutputTokens int     `json:"output_tokens"`
	TotalTokens  int     `json:"total_tokens"`
	EnergyJ      float64 `json:"energy_j"`
	JPerToken    float64 `json:"j_per_token"`
	KWh          float64 `json:"kwh"`
	NeedleFound  bool    `json:"needle_found"`
}

// Result is the complete calibration result saved to the model configuration.
type Result struct {
	Ref             string      `json:"ref"`
	Provider        string      `json:"provider"`
	Model           string      `json:"model"`
	Benchmark       string      `json:"benchmark"`
	ContextTokens   int         `json:"context_tokens"`
	Runs            int         `json:"runs"`
	PowerWatts      float64     `json:"power_watts"`
	EnergyPriceKWh  float64     `json:"energy_price_kwh,omitempty"`
	Currency        string      `json:"currency"`
	EnergyJPerToken float64     `json:"energy_j_per_token"`
	KWhPer1M        float64     `json:"kwh_per_1m_tokens"`
	EstCostPer1M    float64     `json:"estimated_cost_per_1m,omitempty"`
	CostKnown       bool        `json:"cost_known"`
	RunResults      []RunResult `json:"run_results"`
}

// NeedlePrompt builds a deterministic needle-in-a-haystack prompt with about
// contextTokens words and the hidden code in the middle.
func NeedlePrompt(contextTokens int) string {
	if contextTokens < 64 {
		contextTokens = 64
	}
	const wordsPerLine = 12
	lineCount := (contextTokens + wordsPerLine - 1) / wordsPerLine
	if lineCount < 2 {
		lineCount = 2
	}
	words := []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta", "iota", "kappa", "lambda", "mu"}
	var b strings.Builder
	b.WriteString("You are running a deterministic needle-in-a-haystack calibration test.\n")
	b.WriteString("Find the hidden code in the text below and reply with only the hidden code.\n")
	b.WriteString("Do not explain. Do not add punctuation.\n\n--- BEGIN TEXT ---\n")
	for i := 0; i < lineCount; i++ {
		if i == lineCount/2 {
			fmt.Fprintf(&b, "line %04d: hidden code is %s\n", i+1, NeedleCode)
			continue
		}
		fmt.Fprintf(&b, "line %04d:", i+1)
		for j := 0; j < wordsPerLine; j++ {
			fmt.Fprintf(&b, " %s", words[(i+j)%len(words)])
		}
		b.WriteByte('\n')
	}
	b.WriteString("--- END TEXT ---\n")
	return b.String()
}

func findUsageInt(raw map[string]any, keys ...string) int {
	var walk func(v any, depth int) (int, bool)
	walk = func(v any, depth int) (int, bool) {
		if depth > 4 {
			return 0, false
		}
		m, ok := v.(map[string]any)
		if !ok {
			return 0, false
		}
		for _, k := range keys {
			if val, ok := m[k]; ok {
				switch n := val.(type) {
				case float64:
					return int(n), true
				case int:
					return n, true
				case int64:
					return int(n), true
				}
			}
		}
		for _, val := range m {
			if n, ok := walk(val, depth+1); ok {
				return n, true
			}
		}
		return 0, false
	}
	n, _ := walk(raw, 0)
	return n
}

func hasUsageKey(raw map[string]any, key string) bool {
	if _, ok := raw[key]; ok {
		return true
	}
	for _, v := range raw {
		if m, ok := v.(map[string]any); ok {
			if hasUsageKey(m, key) {
				return true
			}
		}
	}
	return false
}

func usageTokens(raw map[string]any) (in, out, total int) {
	in = findUsageInt(raw, "input_tokens", "prompt_tokens", "promptTokenCount")
	out = findUsageInt(raw, "output_tokens", "completion_tokens", "candidatesTokenCount")
	cached := findUsageInt(raw, "cache_read_input_tokens", "cache_read_tokens", "prompt_cache_hit_tokens", "cached_tokens", "cachedContentTokenCount")
	cacheWrite := findUsageInt(raw, "cache_creation_input_tokens", "cache_write_tokens", "cache_creation_tokens")
	prompt := in
	if hasUsageKey(raw, "prompt_tokens") {
		if cached > prompt {
			prompt = cached
		}
	} else {
		prompt = in + cached + cacheWrite
	}
	total = prompt + out
	if total == 0 {
		total = findUsageInt(raw, "total_tokens", "totalTokenCount")
	}
	return in, out, total
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	cp := append([]float64(nil), values...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2
}

// Run executes the benchmark, saves energy-j-per-token into models.yaml, and
// returns the computed result.
func Run(ctx context.Context, opts Options) (Result, error) {
	if strings.TrimSpace(opts.Resolved.Provider) == "" || strings.TrimSpace(opts.Resolved.Model) == "" {
		return Result{}, errors.New("calibrate: model reference is required")
	}
	benchmark := strings.ToLower(strings.TrimSpace(opts.Benchmark))
	if benchmark == "" {
		benchmark = "needle"
	}
	if benchmark != "needle" {
		return Result{}, fmt.Errorf("calibrate: unsupported benchmark %q (supported: needle)", opts.Benchmark)
	}
	contextTokens := opts.ContextTokens
	if contextTokens == 0 {
		contextTokens = DefaultContextTokens
	}
	if contextTokens < 64 || contextTokens > MaxContextTokens {
		return Result{}, fmt.Errorf("calibrate: context-tokens must be between 64 and %d", MaxContextTokens)
	}
	runs := opts.Runs
	if runs == 0 {
		runs = DefaultRuns
	}
	if runs < 1 || runs > MaxRuns {
		return Result{}, fmt.Errorf("calibrate: runs must be between 1 and %d", MaxRuns)
	}
	maxTokens := defaultMaxTokens
	if opts.Resolved.MaxTokens > 0 && opts.Resolved.MaxTokens < maxTokens {
		maxTokens = opts.Resolved.MaxTokens
	}
	if maxTokens < 32 {
		return Result{}, fmt.Errorf("calibrate: model max-tokens %d is too small for the needle benchmark", opts.Resolved.MaxTokens)
	}
	if opts.Resolved.ContextWindow > 0 && contextTokens+maxTokens > opts.Resolved.ContextWindow {
		return Result{}, fmt.Errorf("calibrate: context-tokens %d + max-tokens %d exceeds model context-window %d", contextTokens, maxTokens, opts.Resolved.ContextWindow)
	}
	power := opts.PowerWatts
	if !opts.PowerWattsSet {
		power = opts.Resolved.ModelConfig.PowerWatts
	}
	if power <= 0 {
		return Result{}, errors.New("calibrate: power-watts must be positive (pass --power-watts or set power-watts on the model)")
	}
	if math.IsNaN(power) || math.IsInf(power, 0) {
		return Result{}, errors.New("calibrate: power-watts must be a finite number")
	}
	if opts.EnergyPriceKWhSet && (opts.EnergyPriceKWh < 0 || math.IsNaN(opts.EnergyPriceKWh) || math.IsInf(opts.EnergyPriceKWh, 0)) {
		return Result{}, errors.New("calibrate: energy-price-kwh must be a non-negative finite number")
	}
	currency, err := config.NormalizeCurrency(opts.Currency)
	if err != nil {
		return Result{}, fmt.Errorf("calibrate: %w", err)
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	client, err := llm.NewClient(llm.ProviderSpec{
		API:     opts.Resolved.API,
		BaseURL: opts.Resolved.BaseURL,
		APIKey:  opts.APIKey,
		Headers: opts.Resolved.Headers,
		Timeout: timeout,
	}, opts.Resolved.Model)
	if err != nil {
		return Result{}, err
	}
	prompt := NeedlePrompt(contextTokens)
	results := make([]RunResult, 0, runs)
	jValues := make([]float64, 0, runs)
	for i := 1; i <= runs; i++ {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if opts.Progress != nil {
			opts.Progress(Progress{Run: i, Total: runs, Phase: "start", Detail: "needle benchmark"})
		}
		runCtx, cancel := context.WithTimeout(ctx, timeout)
		start := time.Now()
		resp, callErr := client.Messages(runCtx, llm.Request{
			Model:     opts.Resolved.Model,
			MaxTokens: maxTokens,
			Messages:  []llm.Message{{Role: "user", Content: prompt}},
			Thinking:  "off",
		})
		dur := time.Since(start)
		cancel()
		if callErr != nil {
			return Result{}, fmt.Errorf("calibrate: run %d: %w", i, callErr)
		}
		if resp == nil {
			return Result{}, fmt.Errorf("calibrate: run %d: empty response", i)
		}
		if !strings.Contains(strings.ToUpper(resp.Text()), NeedleCode) {
			return Result{}, fmt.Errorf("calibrate: run %d: model did not return the hidden code", i)
		}
		in, out, total := usageTokens(resp.Usage)
		if total <= 0 {
			return Result{}, fmt.Errorf("calibrate: run %d: provider returned no token usage", i)
		}
		energyJ := power * dur.Seconds()
		jPerToken := energyJ / float64(total)
		kwh := energyJ / 3_600_000
		rr := RunResult{
			Run: i, DurationMs: dur.Milliseconds(), InputTokens: in, OutputTokens: out,
			TotalTokens: total, EnergyJ: energyJ, JPerToken: jPerToken, KWh: kwh,
			NeedleFound: true,
		}
		results = append(results, rr)
		jValues = append(jValues, jPerToken)
		if opts.Progress != nil {
			opts.Progress(Progress{Run: i, Total: runs, Phase: "done", Detail: fmt.Sprintf("%.3f J/token", jPerToken)})
		}
	}
	med := median(jValues)
	kwhPer1M := med * 1e6 / 3_600_000
	dir := opts.Dir
	if strings.TrimSpace(dir) == "" {
		dir = config.DefaultDir()
	}
	svc := &config.Service{Dir: dir, Path: opts.Path}
	updated, err := svc.Update(func(c *config.Config) error {
		ref := opts.Resolved.Provider + "/" + opts.Resolved.Model
		return c.MutateModel(ref, func(m *config.Model) error {
			m.EnergyJPerToken = med
			if opts.EnergyPriceKWhSet {
				m.EnergyPriceKWh = opts.EnergyPriceKWh
			}
			if currency != "" {
				m.Currency = currency
			}
			return nil
		})
	})
	if err != nil {
		return Result{}, err
	}
	price := opts.Resolved.ModelConfig.EnergyPriceKWh
	effectiveCurrency := opts.Resolved.ModelConfig.Currency
	if opts.EnergyPriceKWhSet {
		price = opts.EnergyPriceKWh
	}
	if currency != "" {
		effectiveCurrency = currency
	}
	if r, rerr := updated.Resolve(opts.Resolved.Provider + "/" + opts.Resolved.Model); rerr == nil {
		price = r.ModelConfig.EnergyPriceKWh
		if strings.TrimSpace(r.ModelConfig.Currency) != "" {
			effectiveCurrency = r.ModelConfig.Currency
		}
	}
	effectiveCurrency, _ = config.NormalizeCurrency(effectiveCurrency)
	if effectiveCurrency == "" {
		effectiveCurrency = "USD"
	}
	res := Result{
		Ref:      opts.Resolved.Provider + "/" + opts.Resolved.Model,
		Provider: opts.Resolved.Provider, Model: opts.Resolved.Model,
		Benchmark: benchmark, ContextTokens: contextTokens, Runs: runs,
		PowerWatts: power, EnergyPriceKWh: price, Currency: effectiveCurrency,
		EnergyJPerToken: med, KWhPer1M: kwhPer1M, CostKnown: price > 0,
		RunResults: results,
	}
	if price > 0 {
		res.EstCostPer1M = kwhPer1M * price
	}
	return res, nil
}

// EOF: "calibrate.go"
