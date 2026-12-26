// File: "energy.go"

package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/azorg/we/internal/calibrate"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

type energyPrompt struct {
	key    string
	prompt string
	def    string
}

func (s *session) energyRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		ref = s.effectiveModelRef()
	}
	return ref
}

func (s *session) energyStatus(ref string) string {
	ref = s.energyRef(ref)
	resolved, err := s.cfg.Resolve(ref)
	if err != nil {
		return "error: " + err.Error()
	}
	m := resolved.ModelConfig
	method := "unset"
	if m.EnergyJPerToken > 0 {
		method = "j-per-token"
	} else if m.PowerWatts > 0 {
		method = "power-duration"
	}
	currency := m.Currency
	if currency == "" {
		currency = "USD"
	}
	lines := []string{
		"energy: " + resolved.Ref,
		"  power-watts:        " + strconv.FormatFloat(m.PowerWatts, 'f', -1, 64),
		"  energy-price-kwh:   " + strconv.FormatFloat(m.EnergyPriceKWh, 'f', -1, 64),
		"  energy-j-per-token: " + strconv.FormatFloat(m.EnergyJPerToken, 'f', -1, 64),
		"  currency:           " + currency,
		"  method:             " + method,
		"hints: /models energy set <ref> [--power-watts N] [--energy-price-kwh N] [--energy-j-per-token N] [--currency CUR]",
		"       /models calibrate <ref> [--power-watts N] [--runs N] [--context-tokens N]",
	}
	return strings.Join(lines, "\n")
}

func parseEnergyFlags(args []string) (positional []string, values map[string]string, err error) {
	values = map[string]string{}
	allowed := map[string]bool{
		"power-watts": true, "energy-price-kwh": true, "energy-j-per-token": true,
		"currency": true, "runs": true, "context-tokens": true, "benchmark": true,
	}
	for i := 0; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if a == "" {
			continue
		}
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		name, val, hasVal, isOption := splitOption(a)
		if isOption {
			if !allowed[name] {
				return nil, nil, fmt.Errorf("unknown option %s", a)
			}
			if !hasVal {
				if i+1 >= len(args) {
					return nil, nil, fmt.Errorf("--%s requires a value", name)
				}
				i++
				val = args[i]
			}
			values[name] = strings.TrimSpace(val)
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			return nil, nil, fmt.Errorf("unknown option %s", a)
		}
		positional = append(positional, a)
	}
	return positional, values, nil
}

func parseEnergyFloat(name, raw string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("%s must be a non-negative number", name)
	}
	return v, nil
}

func (s *session) applyEnergyPatch(ref string, patch config.EnergyPatch) string {
	svc := &config.Service{Dir: config.DefaultDir()}
	if _, err := svc.Update(func(c *config.Config) error {
		return c.PatchModelEnergy(ref, patch)
	}); err != nil {
		return "error: " + err.Error()
	}
	_ = s.reloadConfig()
	return "energy updated\n" + s.energyStatus(ref)
}

func (s *session) applyEnergySet(ref string, flags map[string]string) string {
	patch := config.EnergyPatch{}
	if v, ok := flags["power-watts"]; ok {
		f, err := parseEnergyFloat("power-watts", v)
		if err != nil {
			return "error: " + err.Error()
		}
		patch.PowerWatts = &f
	}
	if v, ok := flags["energy-price-kwh"]; ok {
		f, err := parseEnergyFloat("energy-price-kwh", v)
		if err != nil {
			return "error: " + err.Error()
		}
		patch.EnergyPriceKWh = &f
	}
	if v, ok := flags["energy-j-per-token"]; ok {
		f, err := parseEnergyFloat("energy-j-per-token", v)
		if err != nil {
			return "error: " + err.Error()
		}
		patch.EnergyJPerToken = &f
	}
	if v, ok := flags["currency"]; ok {
		patch.Currency = &v
	}
	if patch.PowerWatts == nil && patch.EnergyPriceKWh == nil && patch.EnergyJPerToken == nil && patch.Currency == nil {
		return "error: no energy fields to set"
	}
	return s.applyEnergyPatch(ref, patch)
}

func (s *session) applyEnergyClear(ref string) string {
	if _, err := s.cfg.Resolve(ref); err != nil {
		return "error: " + err.Error()
	}
	return s.applyEnergyPatch(ref, config.EnergyPatch{Clear: true})
}

func (s *session) startEnergySet(ref string) string {
	ref = s.energyRef(ref)
	resolved, err := s.cfg.Resolve(ref)
	if err != nil {
		return "error: " + err.Error()
	}
	m := resolved.ModelConfig
	powerDef, priceDef, jDef := "", "", ""
	if m.PowerWatts > 0 {
		powerDef = strconv.FormatFloat(m.PowerWatts, 'f', -1, 64)
	}
	if m.EnergyPriceKWh > 0 {
		priceDef = strconv.FormatFloat(m.EnergyPriceKWh, 'f', -1, 64)
	}
	if m.EnergyJPerToken > 0 {
		jDef = strconv.FormatFloat(m.EnergyJPerToken, 'f', -1, 64)
	}
	currencyDef := m.Currency
	if currencyDef == "" {
		currencyDef = "USD"
	}
	s.energyWizard = true
	s.energyMode = "set"
	s.energyModelRef = ref
	s.energyData = map[string]string{}
	s.energyStep = 0
	s.energySteps = []energyPrompt{
		{"power-watts", "Power draw in watts (TDP or measured, empty=keep):", powerDef},
		{"energy-price-kwh", "Electricity price per kWh (empty=keep):", priceDef},
		{"currency", "Currency code [USD]:", currencyDef},
		{"energy-j-per-token", "Energy in J/token (empty=keep):", jDef},
	}
	return fmt.Sprintf("energy set %s\n%s", ref, s.energySteps[0].prompt)
}

func (s *session) startEnergyCalibrate(ref string) string {
	ref = s.energyRef(ref)
	resolved, err := s.cfg.Resolve(ref)
	if err != nil {
		return "error: " + err.Error()
	}
	m := resolved.ModelConfig
	powerDef, priceDef := "", ""
	if m.PowerWatts > 0 {
		powerDef = strconv.FormatFloat(m.PowerWatts, 'f', -1, 64)
	}
	if m.EnergyPriceKWh > 0 {
		priceDef = strconv.FormatFloat(m.EnergyPriceKWh, 'f', -1, 64)
	}
	currencyDef := m.Currency
	if currencyDef == "" {
		currencyDef = "USD"
	}
	s.energyWizard = true
	s.energyMode = "calibrate"
	s.energyModelRef = ref
	s.energyData = map[string]string{}
	s.energyStep = 0
	s.energySteps = []energyPrompt{
		{"power-watts", "Power draw in watts (TDP or measured, empty=model value):", powerDef},
		{"energy-price-kwh", "Electricity price per kWh (empty=keep):", priceDef},
		{"currency", "Currency code [USD]:", currencyDef},
		{"runs", "Benchmark runs [3]:", strconv.Itoa(calibrate.DefaultRuns)},
		{"context-tokens", "Approximate context tokens [4096]:", strconv.Itoa(calibrate.DefaultContextTokens)},
	}
	return fmt.Sprintf("energy calibrate %s\n%s", ref, s.energySteps[0].prompt)
}

func (s *session) handleEnergyInput(line string) string {
	if s.energyStep < 0 || s.energyStep >= len(s.energySteps) {
		s.energyWizard = false
		return ""
	}
	if strings.EqualFold(strings.TrimSpace(line), "cancel") || strings.TrimSpace(line) == "/cancel" {
		s.energyWizard = false
		return "energy cancelled"
	}
	step := s.energySteps[s.energyStep]
	val := strings.TrimSpace(line)
	if val == "" {
		val = step.def
	}
	if val != "" {
		switch step.key {
		case "power-watts", "energy-price-kwh", "energy-j-per-token":
			if _, err := parseEnergyFloat(step.key, val); err != nil {
				return "error: " + err.Error() + "\n" + step.prompt
			}
		case "runs", "context-tokens":
			if _, err := strconv.Atoi(val); err != nil {
				return "error: " + step.key + " must be an integer\n" + step.prompt
			}
		}
	}
	s.energyData[step.key] = val
	s.energyStep++
	if s.energyStep < len(s.energySteps) {
		return s.energySteps[s.energyStep].prompt
	}
	s.energyWizard = false
	ref := s.energyModelRef
	mode := s.energyMode
	data := s.energyData
	if mode == "set" {
		flags := map[string]string{}
		for _, key := range []string{"power-watts", "energy-price-kwh", "energy-j-per-token", "currency"} {
			if v := strings.TrimSpace(data[key]); v != "" {
				flags[key] = v
			}
		}
		if len(flags) == 0 {
			return "energy: no changes"
		}
		return s.applyEnergySet(ref, flags)
	}
	flags := map[string]string{}
	for _, key := range []string{"power-watts", "energy-price-kwh", "currency", "runs", "context-tokens"} {
		if v := strings.TrimSpace(data[key]); v != "" {
			flags[key] = v
		}
	}
	return s.applyEnergyCalibrate(ref, flags)
}

func (s *session) applyEnergyCalibrate(ref string, flags map[string]string) string {
	ref = s.energyRef(ref)
	curCfg, err := config.LoadWorkspace("", s.opts.WorkDir, s.projectTrusted())
	if err != nil {
		return "error: " + err.Error()
	}
	resolved, err := curCfg.Resolve(ref)
	if err != nil {
		return "error: " + err.Error()
	}
	key, err := config.ResolveAPIKey(resolved, curCfg.EffectiveAgentDir())
	if err != nil {
		return "error: " + err.Error()
	}
	if key == "" && llm.APIRequiresKey(resolved.API) {
		return fmt.Sprintf("error: missing API key for %s (set %s or run /models add)", resolved.Ref, resolved.APIKeyEnv)
	}
	opts := calibrate.Options{
		Cfg: curCfg, Resolved: resolved, APIKey: key,
		Dir:           curCfg.EffectiveAgentDir(),
		Benchmark:     "needle",
		ContextTokens: calibrate.DefaultContextTokens,
		Runs:          calibrate.DefaultRuns,
		Timeout:       time.Duration(curCfg.Limits.LLMTimeoutSeconds) * time.Second,
	}
	if v, ok := flags["power-watts"]; ok {
		f, err := parseEnergyFloat("power-watts", v)
		if err != nil {
			return "error: " + err.Error()
		}
		opts.PowerWatts = f
		opts.PowerWattsSet = true
	}
	if v, ok := flags["energy-price-kwh"]; ok {
		f, err := parseEnergyFloat("energy-price-kwh", v)
		if err != nil {
			return "error: " + err.Error()
		}
		opts.EnergyPriceKWh = f
		opts.EnergyPriceKWhSet = true
	}
	if v, ok := flags["currency"]; ok {
		opts.Currency = v
	}
	if v, ok := flags["runs"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return "error: runs must be an integer"
		}
		opts.Runs = n
	}
	if v, ok := flags["context-tokens"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return "error: context-tokens must be an integer"
		}
		opts.ContextTokens = n
	}
	if v, ok := flags["benchmark"]; ok {
		opts.Benchmark = v
	}
	res, err := calibrate.Run(context.Background(), opts)
	if err != nil {
		return "error: calibrate: " + err.Error()
	}
	_ = s.reloadConfig()
	return formatEnergyCalibration(res)
}

func formatEnergyCalibration(res calibrate.Result) string {
	lines := []string{
		"calibrated: " + res.Ref,
		"  benchmark: " + res.Benchmark,
		"  context-tokens: " + strconv.Itoa(res.ContextTokens),
		"  runs: " + strconv.Itoa(res.Runs),
		"  power-watts: " + strconv.FormatFloat(res.PowerWatts, 'f', -1, 64),
		"  energy-j-per-token: " + strconv.FormatFloat(res.EnergyJPerToken, 'f', -1, 64),
		"  kwh-per-1m-tokens: " + strconv.FormatFloat(res.KWhPer1M, 'f', -1, 64),
		"  currency: " + res.Currency,
	}
	if res.CostKnown {
		lines = append(lines,
			"  energy-price-kwh: "+strconv.FormatFloat(res.EnergyPriceKWh, 'f', -1, 64),
			"  estimated-cost-per-1m: "+strconv.FormatFloat(res.EstCostPer1M, 'f', -1, 64))
	}
	for _, rr := range res.RunResults {
		lines = append(lines, fmt.Sprintf("  run %d: duration-ms=%d tokens=%d j-per-token=%s", rr.Run, rr.DurationMs, rr.TotalTokens, strconv.FormatFloat(rr.JPerToken, 'f', -1, 64)))
	}
	return strings.Join(lines, "\n")
}

func (s *session) runEnergyArgs(args []string) string {
	if len(args) == 0 {
		return s.energyStatus("")
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch sub {
	case "show":
		pos, _, err := parseEnergyFlags(rest)
		if err != nil {
			return "error: " + err.Error()
		}
		ref := ""
		if len(pos) > 0 {
			ref = pos[0]
		}
		return s.energyStatus(ref)
	case "set":
		pos, flags, err := parseEnergyFlags(rest)
		if err != nil {
			return "error: " + err.Error()
		}
		ref := ""
		if len(pos) > 0 {
			ref = pos[0]
		}
		if len(flags) == 0 {
			return s.startEnergySet(ref)
		}
		return s.applyEnergySet(s.energyRef(ref), flags)
	case "clear":
		pos, flags, err := parseEnergyFlags(rest)
		if err != nil {
			return "error: " + err.Error()
		}
		if len(flags) > 0 {
			return "error: /models energy clear does not accept options"
		}
		ref := ""
		if len(pos) > 0 {
			ref = pos[0]
		}
		return s.applyEnergyClear(s.energyRef(ref))
	case "calibrate":
		pos, flags, err := parseEnergyFlags(rest)
		if err != nil {
			return "error: " + err.Error()
		}
		ref := ""
		if len(pos) > 0 {
			ref = pos[0]
		}
		if len(flags) == 0 {
			return s.startEnergyCalibrate(ref)
		}
		return s.applyEnergyCalibrate(s.energyRef(ref), flags)
	default:
		return "usage: /models energy [show [ref]|set [ref] [--power-watts N] [--energy-price-kwh N] [--energy-j-per-token N] [--currency CUR]|clear [ref]] | /models calibrate [ref] [--power-watts N] [--runs N] [--context-tokens N]"
	}
}

// runModelsEnergyBranch routes models energy operations to MenuSource when
// --provider/--model flags are given and preserves the TUI energy helpers for
// show/set/clear/calibrate flows.
func (s *session) runModelsEnergyBranch(base *config.MenuSource, args []string) string {
	if len(args) > 0 {
		first := strings.TrimSpace(args[0])
		if strings.HasPrefix(first, "-") {
			out, err := base.RunActionArgs("models:energy", args)
			if err != nil {
				return "error: " + err.Error()
			}
			s.refreshConfigFromDisk("models:")
			return out
		}
	}
	return s.runEnergyArgs(args)
}

func (s *session) runModelsCalibrateBranch(args []string) string {
	return s.runEnergyArgs(append([]string{"calibrate"}, args...))
}

// EOF: "energy.go"
