// File: "models_energy.go"

package cmd

import (
	"context"
	"flag"
	"io"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/calibrate"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

type energyView struct {
	Ref             string  `json:"ref"`
	Provider        string  `json:"provider"`
	Model           string  `json:"model"`
	PowerWatts      float64 `json:"power-watts,omitempty"`
	EnergyPriceKWh  float64 `json:"energy-price-kwh,omitempty"`
	EnergyJPerToken float64 `json:"energy-j-per-token,omitempty"`
	Currency        string  `json:"currency,omitempty"`
	Method          string  `json:"method"`
}

func energyViewFor(resolved config.Resolved) energyView {
	m := resolved.ModelConfig
	method := "unset"
	if m.EnergyJPerToken > 0 {
		method = "j-per-token"
	} else if m.PowerWatts > 0 {
		method = "power-duration"
	}
	return energyView{
		Ref: resolved.Ref, Provider: resolved.Provider, Model: resolved.Model,
		PowerWatts: m.PowerWatts, EnergyPriceKWh: m.EnergyPriceKWh,
		EnergyJPerToken: m.EnergyJPerToken, Currency: m.Currency, Method: method,
	}
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func printEnergyView(w io.Writer, v energyView) {
	outWritef(w, "model: %s\n", v.Ref)
	outWritef(w, "power-watts: %s\n", formatFloat(v.PowerWatts))
	outWritef(w, "energy-price-kwh: %s\n", formatFloat(v.EnergyPriceKWh))
	outWritef(w, "energy-j-per-token: %s\n", formatFloat(v.EnergyJPerToken))
	if strings.TrimSpace(v.Currency) != "" {
		outWritef(w, "currency: %s\n", v.Currency)
	}
	outWritef(w, "method: %s\n", v.Method)
}

func runModelsEnergy(streams IO, args []string) int {
	fs := flag.NewFlagSet("models energy", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path, currency string
	var powerWatts, energyPriceKWh, energyJPerToken float64
	var clear, asJSON bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.Float64Var(&powerWatts, "power-watts", 0, "power draw in watts (TDP or measured)")
	fs.Float64Var(&energyPriceKWh, "energy-price-kwh", 0, "electricity price per kWh")
	fs.Float64Var(&energyJPerToken, "energy-j-per-token", 0, "calibrated energy per token in joules")
	fs.StringVar(&currency, "currency", "", "pricing currency code (default USD)")
	fs.BoolVar(&clear, "clear", false, "clear power-watts, energy-price-kwh and energy-j-per-token")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we models energy: %v\n", err)
		return 2
	}
	if len(fs.Args()) == 0 || strings.TrimSpace(fs.Args()[0]) == "" {
		outWriteln(streams.Stderr, "we models energy: model reference is required (provider/model)")
		return 2
	}
	ref := strings.TrimSpace(fs.Args()[0])
	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	if clear && (visited["power-watts"] || visited["energy-price-kwh"] || visited["energy-j-per-token"] || visited["currency"]) {
		outWriteln(streams.Stderr, "we models energy: --clear cannot be combined with set flags")
		return 2
	}
	cfg, err := loadConfigForCLI(path)
	if err != nil {
		return printConfigError(streams, "we models energy", err)
	}
	resolved, err := cfg.Resolve(ref)
	if err != nil {
		return printConfigError(streams, "we models energy", err)
	}
	if !clear && !visited["power-watts"] && !visited["energy-price-kwh"] && !visited["energy-j-per-token"] && !visited["currency"] {
		view := energyViewFor(resolved)
		if asJSON {
			return writeJSON(streams, view)
		}
		printEnergyView(streams.Stdout, view)
		return 0
	}
	patch := config.EnergyPatch{Clear: clear}
	if visited["power-watts"] {
		patch.PowerWatts = &powerWatts
	}
	if visited["energy-price-kwh"] {
		patch.EnergyPriceKWh = &energyPriceKWh
	}
	if visited["energy-j-per-token"] {
		patch.EnergyJPerToken = &energyJPerToken
	}
	if visited["currency"] {
		patch.Currency = &currency
	}
	svc := &config.Service{Dir: config.DefaultDir(), Path: path}
	updated, err := svc.Update(func(c *config.Config) error {
		return c.PatchModelEnergy(ref, patch)
	})
	if err != nil {
		return printConfigError(streams, "we models energy", err)
	}
	resolved, err = updated.Resolve(ref)
	if err != nil {
		return printConfigError(streams, "we models energy", err)
	}
	view := energyViewFor(resolved)
	if asJSON {
		return writeJSON(streams, view)
	}
	printEnergyView(streams.Stdout, view)
	return 0
}

func runModelsCalibrate(ctx context.Context, streams IO, args []string) int {
	fs := flag.NewFlagSet("models calibrate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path, currency, benchmark string
	var powerWatts, energyPriceKWh float64
	var contextTokens, runs int
	var asJSON bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.Float64Var(&powerWatts, "power-watts", 0, "power draw in watts (default: model power-watts)")
	fs.Float64Var(&energyPriceKWh, "energy-price-kwh", 0, "electricity price per kWh to save")
	fs.StringVar(&currency, "currency", "", "pricing currency code to save")
	fs.StringVar(&benchmark, "benchmark", "needle", "benchmark name (needle)")
	fs.IntVar(&contextTokens, "context-tokens", calibrate.DefaultContextTokens, "approximate prompt token budget")
	fs.IntVar(&runs, "runs", calibrate.DefaultRuns, "number of benchmark runs")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we models calibrate: %v\n", err)
		return 2
	}
	if len(fs.Args()) == 0 || strings.TrimSpace(fs.Args()[0]) == "" {
		outWriteln(streams.Stderr, "we models calibrate: model reference is required (provider/model)")
		return 2
	}
	ref := strings.TrimSpace(fs.Args()[0])
	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	cfg, err := loadConfigForCLI(path)
	if err != nil {
		return printConfigError(streams, "we models calibrate", err)
	}
	resolved, err := cfg.Resolve(ref)
	if err != nil {
		return printConfigError(streams, "we models calibrate", err)
	}
	key, err := config.ResolveAPIKey(resolved, config.DefaultDir())
	if err != nil {
		return printConfigError(streams, "we models calibrate", err)
	}
	if key == "" && llm.APIRequiresKey(resolved.API) {
		outWritef(streams.Stderr, "we models calibrate: missing API key for %s (set %s or run we auth set)\n", resolved.Ref, resolved.APIKeyEnv)
		return 2
	}
	opts := calibrate.Options{
		Cfg: cfg, Resolved: resolved, APIKey: key,
		Dir: config.DefaultDir(), Path: path,
		PowerWatts: powerWatts, PowerWattsSet: visited["power-watts"],
		EnergyPriceKWh: energyPriceKWh, EnergyPriceKWhSet: visited["energy-price-kwh"],
		Currency: currency, Benchmark: benchmark,
		ContextTokens: contextTokens, Runs: runs,
		Timeout: llmTimeoutFromConfig(cfg),
	}
	res, err := calibrate.Run(ctx, opts)
	if err != nil {
		outWritef(streams.Stderr, "we models calibrate: %v\n", err)
		return 1
	}
	if asJSON {
		return writeJSON(streams, res)
	}
	outWritef(streams.Stdout, "model: %s\n", res.Ref)
	outWritef(streams.Stdout, "benchmark: %s\n", res.Benchmark)
	outWritef(streams.Stdout, "context-tokens: %d\n", res.ContextTokens)
	outWritef(streams.Stdout, "runs: %d\n", res.Runs)
	outWritef(streams.Stdout, "power-watts: %s\n", formatFloat(res.PowerWatts))
	outWritef(streams.Stdout, "energy-j-per-token: %s\n", formatFloat(res.EnergyJPerToken))
	outWritef(streams.Stdout, "kwh-per-1m-tokens: %s\n", formatFloat(res.KWhPer1M))
	outWritef(streams.Stdout, "currency: %s\n", res.Currency)
	if res.CostKnown {
		outWritef(streams.Stdout, "energy-price-kwh: %s\n", formatFloat(res.EnergyPriceKWh))
		outWritef(streams.Stdout, "estimated-cost-per-1m: %s\n", formatFloat(res.EstCostPer1M))
	}
	for _, rr := range res.RunResults {
		outWritef(streams.Stdout, "run %d: duration-ms=%d tokens=%d j-per-token=%s\n", rr.Run, rr.DurationMs, rr.TotalTokens, formatFloat(rr.JPerToken))
	}
	return 0
}

// EOF: "models_energy.go"
