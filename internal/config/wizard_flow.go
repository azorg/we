// File: "wizard_flow.go"

package config

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/azorg/we/pkg/proxy"
)

// ErrFlowCancelled reports that an interactive wizard or setup prompt was
// cancelled by the user without applying changes.
var ErrFlowCancelled = errors.New("cancelled")

// WizardStep is one prompt of the shared provider/model wizard engine.
type WizardStep struct {
	// Key is the wizard answer key.
	Key string

	// Prompt is the rendered question shown at the input line.
	Prompt string

	// Default is the value accepted when the answer is empty.
	Default string

	// Required rejects empty answers that have no default value.
	Required bool
}

// BaseWizardSteps returns the base provider/model wizard steps shared by the
// TUI and the interactive CLI.
func BaseWizardSteps() []WizardStep {
	return []WizardStep{
		{Key: "provider", Prompt: "Provider name [local]:", Default: DefaultWizardProvider, Required: true},
		{Key: "api", Prompt: "API (anthropic|openai|google|ollama) [ollama]:", Default: DefaultWizardAPI, Required: true},
		{Key: "base-url", Prompt: "Base URL [http://localhost:11434]:", Default: DefaultWizardBaseURL, Required: true},
		{Key: "provider-proxy", Prompt: "Provider proxy (optional; formats http://user:password@host:port or socks5://user:password@host:port; anonymous: omit user:password@; default ports 3128/1080; empty=none; not needed by default; inherits global http-proxy):"},
		{Key: "provider-tls-insecure", Prompt: "Provider TLS insecure (true|false; disable certificate verification for a self-signed gateway; default false) [false]:", Default: "false"},
		{Key: "model", Prompt: "Model id (e.g. llama3.1):", Required: true},
		{Key: "proxy", Prompt: "Model proxy (optional; formats http://user:password@host:port or socks5://user:password@host:port; anonymous: omit user:password@; default ports 3128/1080; empty=none; not needed by default; inherits provider/global proxy):"},
		{Key: "tls-insecure", Prompt: "Model TLS insecure (true|false; disable certificate verification for a self-signed gateway; default false) [false]:", Default: "false"},
		{Key: "name", Prompt: "Model name (optional):"},
		{Key: "context-window", Prompt: "Context window tokens (optional; empty=unset, e.g. 1000000):"},
		{Key: "max-tokens", Prompt: "Max output tokens (optional; empty=unset, e.g. 32768):"},
		{Key: "thinking", Prompt: "Thinking (true|false) [false]:", Default: "false"},
		{Key: "tools", Prompt: "Tools (true|false) [false]:", Default: "false"},
		{Key: "api-key", Prompt: "API key (optional, hidden; empty=skip):"},
		{Key: "pricing", Prompt: "Pricing (1=cloud, 2=local, 3=skip) [3]:", Default: DefaultWizardPricing},
		{Key: "save", Prompt: "Save and set default? [Y/last/default/auto/n]:", Default: DefaultWizardSave},
	}
}

// CloudPricingSteps returns the optional cloud pricing wizard steps.
func CloudPricingSteps() []WizardStep {
	return []WizardStep{
		{Key: "input-cost", Prompt: "Input price per 1M tokens (optional; empty=skip):"},
		{Key: "output-cost", Prompt: "Output price per 1M tokens (optional; empty=skip):"},
		{Key: "cache-read-cost", Prompt: "Cache read price per 1M tokens (optional; empty=skip):"},
		{Key: "cache-write-cost", Prompt: "Cache write price per 1M tokens (optional; empty=skip):"},
		{Key: "currency", Prompt: "Currency [USD]:", Default: DefaultWizardCurrency},
	}
}

// LocalEnergySteps returns the optional local energy wizard steps.
func LocalEnergySteps() []WizardStep {
	return []WizardStep{
		{Key: "power-watts", Prompt: "Power draw watts (optional):"},
		{Key: "energy-price-kwh", Prompt: "Electricity price per kWh (optional):"},
		{Key: "currency", Prompt: "Currency [USD]:", Default: DefaultWizardCurrency},
		{Key: "energy-j-per-token", Prompt: "Energy J/token (optional):"},
	}
}

func defaultWizardDefaults() map[string]string {
	return map[string]string{
		"provider":              DefaultWizardProvider,
		"api":                   DefaultWizardAPI,
		"base-url":              DefaultWizardBaseURL,
		"provider-proxy":        "",
		"provider-tls-insecure": "false",
		"model":                 "",
		"proxy":                 "",
		"tls-insecure":          "false",
		"name":                  "",
		"context-window":        strconv.Itoa(DefaultWizardContextWindow),
		"max-tokens":            strconv.Itoa(DefaultWizardMaxTokens),
		"thinking":              "false",
		"tools":                 "false",
		"api-key":               "",
		"pricing":               DefaultWizardPricing,
		"input-cost":            "",
		"output-cost":           "",
		"cache-read-cost":       "",
		"cache-write-cost":      "",
		"currency":              DefaultWizardCurrency,
		"power-watts":           "",
		"energy-price-kwh":      "",
		"energy-j-per-token":    "",
		"save":                  DefaultWizardSave,
	}
}

// WizardDefaults builds the default wizard answers for the supplied
// configuration and current model reference so Enter keeps existing values
// and edits update only changed fields.
func WizardDefaults(cfg Config, modelRef string) map[string]string {
	d := defaultWizardDefaults()
	r, err := cfg.Resolve(modelRef)
	if err != nil {
		r, err = cfg.Resolve("")
	}
	if err != nil {
		return d
	}
	d["provider"] = r.Provider
	d["api"] = r.API
	if strings.TrimSpace(r.BaseURL) != "" {
		d["base-url"] = r.BaseURL
	}
	if p, ok := cfg.Providers[r.Provider]; ok {
		if v := strings.TrimSpace(p.Proxy); v != "" {
			d["provider-proxy"] = v
		}
		d["provider-tls-insecure"] = strconv.FormatBool(p.TLSInsecure)
		if m, ok := p.Models[r.Model]; ok && strings.TrimSpace(m.Proxy) != "" {
			d["proxy"] = strings.TrimSpace(m.Proxy)
		}
	}
	if strings.TrimSpace(r.ModelConfig.Proxy) != "" {
		d["proxy"] = strings.TrimSpace(r.ModelConfig.Proxy)
	}
	d["model"] = r.Model
	m := r.ModelConfig
	if strings.TrimSpace(m.Name) != "" {
		d["name"] = m.Name
	}
	d["context-window"] = ""
	if m.ContextWindow > 0 {
		d["context-window"] = strconv.Itoa(m.ContextWindow)
	}
	d["max-tokens"] = ""
	if m.MaxTokens > 0 {
		d["max-tokens"] = strconv.Itoa(m.MaxTokens)
	}
	d["thinking"] = strconv.FormatBool(m.Thinking)
	d["tools"] = strconv.FormatBool(m.Tools)
	d["tls-insecure"] = strconv.FormatBool(m.TLSInsecure)
	d["input-cost"] = wizardFloatString(m.InputCost)
	d["output-cost"] = wizardFloatString(m.OutputCost)
	d["cache-read-cost"] = wizardFloatString(m.CacheReadCost)
	d["cache-write-cost"] = wizardFloatString(m.CacheWriteCost)
	d["power-watts"] = wizardFloatString(m.PowerWatts)
	d["energy-price-kwh"] = wizardFloatString(m.EnergyPriceKWh)
	d["energy-j-per-token"] = wizardFloatString(m.EnergyJPerToken)
	if strings.TrimSpace(m.Currency) != "" {
		d["currency"] = strings.ToUpper(strings.TrimSpace(m.Currency))
	}
	if m.InputCost > 0 || m.OutputCost > 0 || m.CacheReadCost > 0 || m.CacheWriteCost > 0 {
		d["pricing"] = "1"
	} else if m.PowerWatts > 0 || m.EnergyPriceKWh > 0 || m.EnergyJPerToken > 0 {
		d["pricing"] = "2"
	}
	if strings.TrimSpace(cfg.DefaultModel) != "" {
		if _, special := NormalizeDefaultModelSpecial(cfg.DefaultModel); special {
			d["save"] = "n"
		} else if rr, rerr := cfg.Resolve(""); rerr == nil && rr.Provider == r.Provider && rr.Model == r.Model {
			d["save"] = DefaultWizardSave
		} else {
			d["save"] = "n"
		}
	}
	return d
}

func wizardFloatString(v float64) string {
	if v <= 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// WizardPrompt renders the prompt for one wizard step, showing the effective
// default/current value when one exists.
func WizardPrompt(key, def string) string {
	switch key {
	case "provider":
		if def == "" {
			def = DefaultWizardProvider
		}
		return fmt.Sprintf("Provider name [%s]:", def)
	case "api":
		if def == "" {
			def = DefaultWizardAPI
		}
		return fmt.Sprintf("API (anthropic|openai|google|ollama) [%s]:", def)
	case "base-url":
		if def == "" {
			def = DefaultWizardBaseURL
		}
		return fmt.Sprintf("Base URL [%s]:", def)
	case "provider-proxy":
		base := "Provider proxy (optional; formats http://user:password@host:port or socks5://user:password@host:port; anonymous: omit user:password@; default ports 3128/1080; empty=none; not needed by default; inherits global http-proxy)"
		if safe := proxy.Redact(def); safe != "" {
			return fmt.Sprintf("%s [%s]:", base, safe)
		}
		return base + ":"
	case "proxy":
		base := "Model proxy (optional; formats http://user:password@host:port or socks5://user:password@host:port; anonymous: omit user:password@; default ports 3128/1080; empty=none; not needed by default; inherits provider/global proxy)"
		if safe := proxy.Redact(def); safe != "" {
			return fmt.Sprintf("%s [%s]:", base, safe)
		}
		return base + ":"
	case "provider-tls-insecure":
		if def == "" {
			def = "false"
		}
		return fmt.Sprintf("Provider TLS insecure (true|false; disable certificate verification for a self-signed gateway; default false) [%s]:", def)
	case "tls-insecure":
		if def == "" {
			def = "false"
		}
		return fmt.Sprintf("Model TLS insecure (true|false; disable certificate verification for a self-signed gateway; default false) [%s]:", def)
	case "model":
		if def != "" {
			return fmt.Sprintf("Model id [%s]:", def)
		}
		return "Model id (e.g. llama3.1):"
	case "name":
		if def != "" {
			return fmt.Sprintf("Model name (optional) [%s]:", def)
		}
		return "Model name (optional):"
	case "context-window":
		if def != "" {
			return fmt.Sprintf("Context window tokens [%s] (Enter=keep; 0=unset; K/M ok):", def)
		}
		return "Context window tokens (optional; empty=unset; e.g. 1M or 130K):"
	case "max-tokens":
		if def != "" {
			return fmt.Sprintf("Max output tokens [%s] (Enter=keep; 0=unset; K/M ok):", def)
		}
		return "Max output tokens (optional; empty=unset; e.g. 32768 or 32K):"
	case "thinking":
		if def == "" {
			def = "false"
		}
		return fmt.Sprintf("Thinking (true|false) [%s]:", def)
	case "tools":
		if def == "" {
			def = "false"
		}
		return fmt.Sprintf("Tools (true|false) [%s]:", def)
	case "api-key":
		return "API key (optional, hidden; empty=keep/skip):"
	case "pricing":
		if def == "" {
			def = DefaultWizardPricing
		}
		return fmt.Sprintf("Pricing (1=cloud, 2=local, 3=skip) [%s]:", def)
	case "input-cost":
		if def != "" {
			return fmt.Sprintf("Input price per 1M tokens [%s] (Enter=keep):", def)
		}
		return "Input price per 1M tokens (optional; empty=skip):"
	case "output-cost":
		if def != "" {
			return fmt.Sprintf("Output price per 1M tokens [%s] (Enter=keep):", def)
		}
		return "Output price per 1M tokens (optional; empty=skip):"
	case "cache-read-cost":
		if def != "" {
			return fmt.Sprintf("Cache read price per 1M tokens [%s] (Enter=keep):", def)
		}
		return "Cache read price per 1M tokens (optional; empty=skip):"
	case "cache-write-cost":
		if def != "" {
			return fmt.Sprintf("Cache write price per 1M tokens [%s] (Enter=keep):", def)
		}
		return "Cache write price per 1M tokens (optional; empty=skip):"
	case "currency":
		if def == "" {
			def = DefaultWizardCurrency
		}
		return fmt.Sprintf("Currency [%s]:", def)
	case "power-watts":
		if def != "" {
			return fmt.Sprintf("Power draw watts [%s] (Enter=keep):", def)
		}
		return "Power draw watts (optional):"
	case "energy-price-kwh":
		if def != "" {
			return fmt.Sprintf("Electricity price per kWh [%s] (Enter=keep):", def)
		}
		return "Electricity price per kWh (optional):"
	case "energy-j-per-token":
		if def != "" {
			return fmt.Sprintf("Energy J/token [%s] (Enter=keep):", def)
		}
		return "Energy J/token (optional):"
	case "save":
		if def == "" {
			def = DefaultWizardSave
		}
		return fmt.Sprintf("Save and set default? [Y/last/default/auto/n] [%s]:", def)
	default:
		return key
	}
}

// WizardChoices returns Tab-completion candidates for one wizard step. The
// provider step returns the supplied configured provider names (deduplicated
// and sorted) so Tab can cycle through them without blocking new provider IDs.
func WizardChoices(key string, providers ...string) []string {
	switch key {
	case "provider":
		seen := map[string]bool{}
		out := make([]string, 0, len(providers))
		for _, raw := range providers {
			name := strings.TrimSpace(raw)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
		sort.Strings(out)
		if len(out) == 0 {
			return nil
		}
		return out
	case "api":
		return []string{"anthropic-messages", "openai-completions", "google-generative-ai", "ollama"}
	case "pricing":
		return []string{"1", "2", "3"}
	case "thinking", "tools", "tls-insecure", "provider-tls-insecure":
		return []string{"true", "false"}
	case "save":
		return []string{DefaultWizardSave, "last", "default", "auto", "n"}
	case "currency":
		return []string{DefaultWizardCurrency}
	default:
		return nil
	}
}

// WizardEcho formats one answered wizard line; API keys, proxy passwords and
// other secret values are never echoed.
func WizardEcho(prompt, key, val string) string {
	if key == "api-key" {
		if strings.TrimSpace(val) == "" {
			return prompt + " (skipped)"
		}
		return prompt + " " + WizardMaskedSecret
	}
	if key == "provider-proxy" || key == "proxy" {
		if strings.TrimSpace(val) == "" {
			return prompt + " (empty)"
		}
		return prompt + " " + proxy.Redact(val)
	}
	if strings.TrimSpace(val) == "" {
		return prompt + " (empty)"
	}
	return prompt + " " + val
}

// PrepareWizardSteps copies base steps with defaults and prompts filled from
// the current configuration.
func PrepareWizardSteps(base []WizardStep, defaults map[string]string) []WizardStep {
	out := make([]WizardStep, len(base))
	for i, st := range base {
		if v, ok := defaults[st.Key]; ok {
			st.Default = v
		}
		st.Prompt = WizardPrompt(st.Key, st.Default)
		out[i] = st
	}
	return out
}

// WizardState holds the shared step state for the interactive wizard used by
// both the TUI and the CLI.
type WizardState struct {
	// Steps are the remaining wizard steps including conditional pricing steps.
	Steps []WizardStep

	// Step is the current step index.
	Step int

	// Data collects answers keyed by step key.
	Data map[string]string

	// Defaults is the prefill map used for inserted pricing steps.
	Defaults map[string]string

	// Providers lists configured provider names for provider-step Tab completion.
	Providers []string
}

// NewWizardState creates a wizard state pre-filled from defaults.
func NewWizardState(defaults map[string]string) *WizardState {
	if defaults == nil {
		defaults = map[string]string{}
	}
	return &WizardState{
		Steps:    PrepareWizardSteps(BaseWizardSteps(), defaults),
		Data:     map[string]string{},
		Defaults: defaults,
	}
}

// NewWizardStateForConfig creates a wizard state pre-filled from cfg and the
// current model reference, including configured provider completion choices.
func NewWizardStateForConfig(cfg Config, modelRef string) *WizardState {
	st := NewWizardState(WizardDefaults(cfg, modelRef))
	st.Providers = cfg.ProviderNames()
	return st
}

// Current returns the active step.
func (st *WizardState) Current() (WizardStep, bool) {
	if st.Step < 0 || st.Step >= len(st.Steps) {
		return WizardStep{}, false
	}
	return st.Steps[st.Step], true
}

// Choices returns completion candidates for the active step.
func (st *WizardState) Choices() []string {
	step, ok := st.Current()
	if !ok {
		return nil
	}
	return WizardChoices(step.Key, st.Providers...)
}

// Submit applies one line answer, inserts conditional pricing steps when
// needed and reports the TUI-style echo. Empty answers keep the step default.
// The state is not advanced on validation errors or cancellation.
func (st *WizardState) Submit(line string) (echo string, done bool, err error) {
	step, ok := st.Current()
	if !ok {
		return "", true, nil
	}
	trimmed := strings.TrimSpace(line)
	if strings.EqualFold(trimmed, "cancel") || trimmed == "/cancel" {
		return "", false, ErrFlowCancelled
	}
	val := trimmed
	if val == "" {
		val = step.Default
	}
	if step.Required && val == "" {
		return "", false, errors.New("value is required")
	}
	switch step.Key {
	case "provider-proxy", "proxy":
		switch strings.ToLower(val) {
		case "-", "none", "unset":
			val = ""
		}
		if val != "" {
			if _, perr := proxy.Parse(val); perr != nil {
				return "", false, perr
			}
		}
	case "input-cost", "output-cost", "cache-read-cost", "cache-write-cost",
		"power-watts", "energy-price-kwh", "energy-j-per-token":
		if _, ok := parseWizardFloat(val); !ok {
			return "", false, fmt.Errorf("%s must be a non-negative number", step.Key)
		}
	case "context-window", "max-tokens":
		if isWizardUnsetToken(val) {
			val = ""
		} else if _, ok := parseWizardPositiveInt(val); !ok {
			return "", false, fmt.Errorf("%s must be a positive integer", step.Key)
		}
	case "thinking", "tools", "tls-insecure", "provider-tls-insecure":
		b, berr := ParseBool(step.Key, val)
		if berr != nil {
			return "", false, berr
		}
		val = strconv.FormatBool(b)
	case "pricing":
		if val != "1" && val != "2" && val != "3" {
			return "", false, errors.New("pricing must be 1, 2 or 3")
		}
	case "save":
		switch strings.ToLower(val) {
		case "y", "yes", "last", "default", "auto", "n", "no":
		default:
			return "", false, errors.New("save must be Y, last, default, auto or n")
		}
	}
	if st.Data == nil {
		st.Data = map[string]string{}
	}
	providerChanged := step.Key == "provider" && strings.TrimSpace(val) != strings.TrimSpace(step.Default)
	st.Data[step.Key] = val
	st.Step++
	if providerChanged {
		st.resetAfterProviderChange()
	}
	if step.Key == "pricing" {
		switch val {
		case "1":
			st.insertSteps(st.Step, PrepareWizardSteps(CloudPricingSteps(), st.Defaults))
		case "2":
			st.insertSteps(st.Step, PrepareWizardSteps(LocalEnergySteps(), st.Defaults))
		}
	}
	return WizardEcho(step.Prompt, step.Key, val), st.Step >= len(st.Steps), nil
}

// resetAfterProviderChange clears the previous model/provider prefill when
// the user enters a different provider name so a new provider cannot inherit
// another provider's model id, URL, credentials or pricing.
func (st *WizardState) resetAfterProviderChange() {
	fresh := defaultWizardDefaults()
	if st.Defaults == nil {
		st.Defaults = map[string]string{}
	}
	for key, value := range fresh {
		if key == "provider" {
			continue
		}
		st.Defaults[key] = value
	}
	if provider := strings.TrimSpace(st.Data["provider"]); provider != "" {
		st.Defaults["provider"] = provider
	}
	for key := range st.Data {
		if key != "provider" {
			delete(st.Data, key)
		}
	}
	for i := st.Step; i < len(st.Steps); i++ {
		key := st.Steps[i].Key
		def := st.Defaults[key]
		st.Steps[i].Default = def
		st.Steps[i].Prompt = WizardPrompt(key, def)
	}
}

func (st *WizardState) insertSteps(at int, extra []WizardStep) {
	if at < 0 || at > len(st.Steps) {
		at = len(st.Steps)
	}
	out := make([]WizardStep, 0, len(st.Steps)+len(extra))
	out = append(out, st.Steps[:at]...)
	out = append(out, extra...)
	out = append(out, st.Steps[at:]...)
	st.Steps = out
}

// Options builds the service options from collected answers.
func (st *WizardState) Options() WizardOptions {
	save := strings.ToLower(st.Data["save"])
	noDefault := save == "n" || save == "no"
	if save == "" {
		noDefault = false
	}
	opts := WizardOptions{
		Provider:         st.Data["provider"],
		API:              st.Data["api"],
		BaseURL:          st.Data["base-url"],
		ProviderProxy:    st.Data["provider-proxy"],
		ProviderProxySet: true,
		Model:            st.Data["model"],
		Proxy:            st.Data["proxy"],
		ProxySet:         true,
		Name:             st.Data["name"],
		SetDefault:       !noDefault,
		APIKey:           st.Data["api-key"],
		Currency:         strings.ToUpper(strings.TrimSpace(st.Data["currency"])),
	}
	if _, ok := st.Data["provider-proxy"]; !ok {
		opts.ProviderProxySet = false
	}
	if _, ok := st.Data["proxy"]; !ok {
		opts.ProxySet = false
	}
	if v, ok := parseWizardPositiveInt(st.Data["context-window"]); ok {
		opts.ContextWindow = v
	}
	if v, ok := parseWizardPositiveInt(st.Data["max-tokens"]); ok {
		opts.MaxTokens = v
	}
	if raw, ok := st.Data["provider-tls-insecure"]; ok {
		if b, berr := ParseBool("provider-tls-insecure", raw); berr == nil {
			opts.ProviderTLSInsecure = b
			opts.ProviderTLSInsecureSet = true
		}
	}
	if raw, ok := st.Data["tls-insecure"]; ok {
		if b, berr := ParseBool("tls-insecure", raw); berr == nil {
			opts.TLSInsecure = b
			opts.TLSInsecureSet = true
		}
	}
	if raw, ok := st.Data["thinking"]; ok {
		if b, berr := ParseBool("thinking", raw); berr == nil {
			opts.Thinking = b
			opts.ThinkingSet = true
		}
	}
	if raw, ok := st.Data["tools"]; ok {
		if b, berr := ParseBool("tools", raw); berr == nil {
			opts.Tools = b
			opts.ToolsSet = true
		}
	}
	for _, key := range []string{"input-cost", "output-cost", "cache-read-cost", "cache-write-cost", "power-watts", "energy-price-kwh", "energy-j-per-token"} {
		if v, ok := parseWizardFloat(st.Data[key]); ok {
			switch key {
			case "input-cost":
				opts.InputCost = v
			case "output-cost":
				opts.OutputCost = v
			case "cache-read-cost":
				opts.CacheReadCost = v
			case "cache-write-cost":
				opts.CacheWriteCost = v
			case "power-watts":
				opts.PowerWatts = v
			case "energy-price-kwh":
				opts.EnergyPriceKWh = v
			case "energy-j-per-token":
				opts.EnergyJPerToken = v
			}
		}
	}
	if !noDefault {
		if special := strings.ToLower(strings.TrimSpace(st.Data["save"])); special == DefaultModelLast || special == DefaultModelDefault || special == DefaultModelAuto {
			opts.DefaultModel = special
		}
	}
	return opts
}

func isWizardUnsetToken(value string) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	return v == "0" || v == "none" || v == "unset" || v == "-"
}

func parseWizardFloat(value string) (float64, bool) {
	if strings.TrimSpace(value) == "" {
		return 0, true
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

func parseWizardPositiveInt(value string) (int, bool) {
	if strings.TrimSpace(value) == "" {
		return 0, true
	}
	v, err := ParseTokenCount(value)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

// EOF: "wizard_flow.go"
