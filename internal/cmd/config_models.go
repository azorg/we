// File: "config_models.go"

package cmd

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/config"
)

// headerFlags collects repeated `key=value` HTTP header flags.
type headerFlags map[string]string

// String implements flag.Value.
func (h headerFlags) String() string {
	if len(h) == 0 {
		return ""
	}
	parts := make([]string, 0, len(h))
	for k, v := range h {
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, ",")
}

// Set implements flag.Value.
func (h *headerFlags) Set(value string) error {
	key, val, ok := strings.Cut(value, "=")
	key = strings.TrimSpace(key)
	if !ok || key == "" {
		return fmt.Errorf("header must be key=value, got %q", value)
	}
	if *h == nil {
		*h = map[string]string{}
	}
	(*h)[key] = strings.TrimSpace(val)
	return nil
}

func printConfigError(streams IO, cmd string, err error) int {
	outWritef(streams.Stderr, "%s: %v\n", cmd, err)
	return 1
}

// splitOption parses an option token written with one or two leading dashes
// (the Go flag package convention): -name, --name, -name=value and
// --name=value. It returns ok=false for operands, the bare "-" argument, the
// "--" separator and malformed dash prefixes.
func splitOption(arg string) (name, value string, hasValue, ok bool) {
	if len(arg) < 2 || arg[0] != '-' || arg == "--" {
		return "", "", false, false
	}
	body := arg[1:]
	if body[0] == '-' {
		body = body[1:]
	}
	if body == "" || body[0] == '-' {
		return "", "", false, false
	}
	name, value, hasValue = strings.Cut(body, "=")
	if name == "" {
		return "", "", false, false
	}
	return name, value, hasValue, true
}

// parseInterspersed parses flags that may appear before or after positional
// arguments (the standard flag package stops at the first positional arg).
func parseInterspersed(fs *flag.FlagSet, args []string) error {
	type boolFlag interface{ IsBoolFlag() bool }
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if strings.Contains(name, "=") {
				continue
			}
			f := fs.Lookup(name)
			if f == nil {
				continue
			}
			if bf, ok := f.Value.(boolFlag); ok && bf.IsBoolFlag() {
				continue
			}
			if i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return fs.Parse(append(flags, pos...))
}

func runConfigProvider(streams IO, args []string) int {
	if len(args) == 0 {
		outWriteln(streams.Stderr, "usage: we models provider <add|edit|remove|list> [options]")
		return 2
	}
	sub := args[0]
	switch sub {
	case "add", "edit":
		return runConfigProviderSet(streams, sub, args[1:])
	case "remove":
		fs := flag.NewFlagSet("config models provider remove", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var name, path string
		var noComments bool
		fs.StringVar(&name, "name", "", "provider name")
		fs.StringVar(&path, "path", "", "config file path")
		fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			outWritef(streams.Stderr, "we models provider remove: %v\n", err)
			return 2
		}
		if name == "" && len(fs.Args()) > 0 {
			name = fs.Args()[0]
		}
		if strings.TrimSpace(name) == "" {
			outWriteln(streams.Stderr, "we models provider remove: provider name is required")
			return 2
		}
		return runModelsRemoveAction(streams, "we models provider remove", []string{"--provider=" + name}, path, noComments)
	case "list":
		fs := flag.NewFlagSet("config models provider list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var path string
		var asJSON bool
		fs.StringVar(&path, "path", "", "config file path")
		fs.BoolVar(&asJSON, "json", false, "print JSON")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			outWritef(streams.Stderr, "we models provider list: %v\n", err)
			return 2
		}
		cfg, err := loadConfigForCLI(path)
		if err != nil {
			return printConfigError(streams, "we models provider list", err)
		}
		rows := cfg.ListProviders()
		if asJSON {
			return writeJSON(streams, rows)
		}
		if len(rows) == 0 {
			outWriteln(streams.Stdout, "no providers configured")
			return 0
		}
		for _, r := range rows {
			outWritef(streams.Stdout, "%s\t%s\t%s\tmodels=%s\n", r.Name, r.API, r.BaseURL, strings.Join(r.Models, ","))
		}
		return 0
	default:
		outWritef(streams.Stderr, "we models provider: unknown subcommand %q\n", sub)
		return 2
	}
}

func runConfigProviderSet(streams IO, sub string, args []string) int {
	fs := flag.NewFlagSet("config models provider "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var name, api, baseURL, authRef, apiKeyEnv, proxyURL, path string
	var noComments, tlsInsecure bool
	headers := headerFlags{}
	fs.StringVar(&name, "name", "", "provider name")
	fs.StringVar(&api, "api", "", "API type: anthropic-messages, openai-completions, google-generative-ai, ollama")
	fs.StringVar(&baseURL, "base-url", "", "provider API base URL")
	fs.StringVar(&authRef, "auth-ref", "", "auth.yaml/auth.json credential entry name")
	fs.StringVar(&apiKeyEnv, "api-key-env", "", "credential environment variable name")
	fs.StringVar(&proxyURL, "proxy", "", "provider HTTP/SOCKS5 proxy URL (http://[user:password@]host[:port] or socks5://[user:password@]host[:port]; empty clears)")
	fs.BoolVar(&tlsInsecure, "tls-insecure", false, "disable TLS certificate verification for this provider LLM requests (explicit opt-in for a self-signed gateway; default false)")
	fs.Var(&headers, "header", "extra HTTP header key=value (repeatable)")
	fs.StringVar(&path, "path", "", "config file path")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we models provider %s: %v\n", sub, err)
		return 2
	}
	if name == "" && len(fs.Args()) > 0 {
		name = fs.Args()[0]
	}
	if strings.TrimSpace(name) == "" {
		outWritef(streams.Stderr, "we models provider %s: provider name is required\n", sub)
		return 2
	}
	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	svc := &config.Service{Dir: config.DefaultDir(), Path: path, NoComments: noComments}
	_, err := svc.Update(func(cfg *config.Config) error {
		var p config.Provider
		if sub == "edit" {
			existing, ok := cfg.Providers[name]
			if !ok {
				return fmt.Errorf("unknown provider %q", name)
			}
			p = existing
		}
		if visited["api"] || sub == "add" {
			p.API = api
		}
		if visited["base-url"] {
			p.BaseURL = baseURL
		}
		if visited["auth-ref"] {
			p.AuthRef = authRef
		}
		if visited["api-key-env"] {
			p.APIKeyEnv = apiKeyEnv
		}
		if visited["proxy"] {
			p.Proxy = strings.TrimSpace(proxyURL)
		}
		if visited["tls-insecure"] {
			p.TLSInsecure = tlsInsecure
		}
		if len(headers) > 0 {
			if p.Headers == nil {
				p.Headers = map[string]string{}
			}
			for k, v := range headers {
				p.Headers[k] = v
			}
		}
		if sub == "add" {
			return cfg.AddProvider(name, p)
		}
		return cfg.UpdateProvider(name, p)
	})
	if err != nil {
		return printConfigError(streams, "we models provider "+sub, err)
	}
	outWritef(streams.Stdout, "provider %s: %s\n", map[string]string{"add": "added", "edit": "updated"}[sub], name)
	return 0
}

func runConfigModel(streams IO, args []string) int {
	if len(args) == 0 {
		outWriteln(streams.Stderr, "usage: we models model <add|edit|remove|list|default> [options]")
		return 2
	}
	sub := args[0]
	switch sub {
	case "add", "edit":
		return runConfigModelSet(streams, sub, args[1:])
	case "remove":
		fs := flag.NewFlagSet("config models model remove", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var provider, id, path string
		var noComments bool
		fs.StringVar(&provider, "provider", "", "provider name")
		fs.StringVar(&id, "id", "", "model identifier")
		fs.StringVar(&path, "path", "", "config file path")
		fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			outWritef(streams.Stderr, "we models model remove: %v\n", err)
			return 2
		}
		rest := fs.Args()
		if provider == "" && len(rest) > 0 {
			provider = rest[0]
			rest = rest[1:]
		}
		if id == "" && len(rest) > 0 {
			id = rest[0]
		}
		if provider == "" || id == "" {
			outWriteln(streams.Stderr, "we models model remove: provider and model id are required")
			return 2
		}
		return runModelsRemoveAction(streams, "we models model remove", []string{"--provider=" + provider, "--model=" + id}, path, noComments)
	case "list":
		fs := flag.NewFlagSet("config models model list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var path, provider string
		var asJSON bool
		fs.StringVar(&path, "path", "", "config file path")
		fs.StringVar(&provider, "provider", "", "filter by provider")
		fs.BoolVar(&asJSON, "json", false, "print JSON")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			outWritef(streams.Stderr, "we models model list: %v\n", err)
			return 2
		}
		cfg, err := loadConfigForCLI(path)
		if err != nil {
			return printConfigError(streams, "we models model list", err)
		}
		entries := config.FilterModels(cfg.ListModels(), strings.Join(fs.Args(), " "))
		entries = filterModelsByProvider(entries, provider)
		if asJSON {
			return writeJSON(streams, entries)
		}
		printModelEntries(streams.Stdout, entries)
		return 0
	case "default":
		fs := flag.NewFlagSet("config models model default", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var ref, path string
		fs.StringVar(&ref, "ref", "", "model reference provider/model[:thinking]")
		fs.StringVar(&path, "path", "", "config file path")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			outWritef(streams.Stderr, "we models model default: %v\n", err)
			return 2
		}
		if ref == "" && len(fs.Args()) > 0 {
			ref = fs.Args()[0]
		}
		if strings.TrimSpace(ref) == "" {
			outWriteln(streams.Stderr, "we models model default: model reference is required")
			return 2
		}
		svc := &config.Service{Dir: config.DefaultDir(), Path: path}
		cfg, err := svc.Update(func(cfg *config.Config) error { return cfg.SetDefaultModel(ref) })
		if err != nil {
			return printConfigError(streams, "we models model default", err)
		}
		outWritef(streams.Stdout, "default-model: %s\n", cfg.DefaultModel)
		return 0
	default:
		outWritef(streams.Stderr, "we models model: unknown subcommand %q\n", sub)
		return 2
	}
}

// tokenSizeFlag accepts plain token counts or human sizes like 130K/1M.
type tokenSizeFlag struct {
	value int
}

func (f *tokenSizeFlag) String() string {
	if f == nil {
		return "0"
	}
	return strconv.Itoa(f.value)
}

func (f *tokenSizeFlag) Set(s string) error {
	n, err := config.ParseTokenCount(s)
	if err != nil {
		// Keep negative integers for the model validation error path.
		if v, aerr := strconv.Atoi(strings.TrimSpace(s)); aerr == nil {
			f.value = v
			return nil
		}
		return err
	}
	f.value = n
	return nil
}

func runConfigModelSet(streams IO, sub string, args []string) int {
	fs := flag.NewFlagSet("config models model "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var provider, id, name, api, baseURL, authRef, apiKeyEnv, proxyURL, path, currency string
	var contextWindow, maxTokens tokenSizeFlag
	var thinking, tools, tlsInsecure, noComments bool
	var inputCost, outputCost, cacheReadCost, cacheWriteCost float64
	var powerWatts, energyPriceKWh, energyJPerToken float64
	headers := headerFlags{}
	fs.StringVar(&provider, "provider", "", "provider name")
	fs.StringVar(&id, "id", "", "model identifier")
	fs.StringVar(&name, "name", "", "human-readable model name")
	fs.StringVar(&api, "api", "", "model-specific API override")
	fs.StringVar(&baseURL, "base-url", "", "model-specific base URL override")
	fs.StringVar(&authRef, "auth-ref", "", "model-specific auth reference")
	fs.StringVar(&apiKeyEnv, "api-key-env", "", "model-specific credential env name")
	fs.StringVar(&proxyURL, "proxy", "", "model HTTP/SOCKS5 proxy URL (http://[user:password@]host[:port] or socks5://[user:password@]host[:port]; empty clears)")
	fs.Var(&contextWindow, "context-window", "context window size in tokens (K/M suffixes accepted, e.g. 130K, 1M)")
	fs.Var(&maxTokens, "max-tokens", "maximum output tokens (K/M suffixes accepted)")
	fs.BoolVar(&thinking, "thinking", false, "model supports thinking/reasoning")
	fs.BoolVar(&tools, "tools", false, "model supports tool calls")
	fs.BoolVar(&tlsInsecure, "tls-insecure", false, "disable TLS certificate verification for this model LLM requests (explicit opt-in for a self-signed gateway; default false)")
	fs.Float64Var(&inputCost, "input-cost", 0, "API price per 1M uncached input tokens")
	fs.Float64Var(&outputCost, "output-cost", 0, "API price per 1M output tokens")
	fs.Float64Var(&cacheReadCost, "cache-read-cost", 0, "API price per 1M cache-hit input tokens")
	fs.Float64Var(&cacheWriteCost, "cache-write-cost", 0, "API price per 1M cache-write input tokens")
	fs.StringVar(&currency, "currency", "", "pricing currency code (default USD)")
	fs.Float64Var(&powerWatts, "power-watts", 0, "local model power draw in watts (TDP or measured)")
	fs.Float64Var(&energyPriceKWh, "energy-price-kwh", 0, "electricity price per kWh for local models")
	fs.Float64Var(&energyJPerToken, "energy-j-per-token", 0, "calibrated energy per token in joules (local models)")
	fs.Var(&headers, "header", "extra HTTP header key=value (repeatable)")
	fs.StringVar(&path, "path", "", "config file path")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we models model %s: %v\n", sub, err)
		return 2
	}
	rest := fs.Args()
	if provider == "" && len(rest) > 0 {
		provider = rest[0]
		rest = rest[1:]
	}
	if id == "" && len(rest) > 0 {
		id = rest[0]
	}
	if strings.TrimSpace(provider) == "" || strings.TrimSpace(id) == "" {
		outWritef(streams.Stderr, "we models model %s: provider and model id are required\n", sub)
		return 2
	}
	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	svc := &config.Service{Dir: config.DefaultDir(), Path: path, NoComments: noComments}
	_, err := svc.Update(func(cfg *config.Config) error {
		var m config.Model
		if sub == "edit" {
			p, ok := cfg.Providers[provider]
			if !ok {
				return fmt.Errorf("unknown provider %q", provider)
			}
			existing, ok := p.Models[id]
			if !ok {
				return fmt.Errorf("unknown model %q in provider %q", id, provider)
			}
			m = existing
		}
		if visited["name"] {
			m.Name = name
		}
		if visited["api"] {
			m.API = api
		}
		if visited["base-url"] {
			m.BaseURL = baseURL
		}
		if visited["auth-ref"] {
			m.AuthRef = authRef
		}
		if visited["api-key-env"] {
			m.APIKeyEnv = apiKeyEnv
		}
		if visited["proxy"] {
			m.Proxy = strings.TrimSpace(proxyURL)
		}
		if visited["context-window"] {
			m.ContextWindow = contextWindow.value
		}
		if visited["max-tokens"] {
			m.MaxTokens = maxTokens.value
		}
		if visited["thinking"] {
			m.Thinking = thinking
		}
		if visited["tools"] {
			m.Tools = tools
		}
		if visited["tls-insecure"] {
			m.TLSInsecure = tlsInsecure
		}
		if visited["input-cost"] {
			m.InputCost = inputCost
		}
		if visited["output-cost"] {
			m.OutputCost = outputCost
		}
		if visited["cache-read-cost"] {
			m.CacheReadCost = cacheReadCost
		}
		if visited["cache-write-cost"] {
			m.CacheWriteCost = cacheWriteCost
		}
		if visited["currency"] {
			m.Currency = strings.ToUpper(strings.TrimSpace(currency))
		}
		if visited["power-watts"] {
			m.PowerWatts = powerWatts
		}
		if visited["energy-price-kwh"] {
			m.EnergyPriceKWh = energyPriceKWh
		}
		if visited["energy-j-per-token"] {
			m.EnergyJPerToken = energyJPerToken
		}
		if len(headers) > 0 {
			if m.Headers == nil {
				m.Headers = map[string]string{}
			}
			for k, v := range headers {
				m.Headers[k] = v
			}
		}
		if sub == "add" {
			return cfg.AddModel(provider, id, m)
		}
		return cfg.UpdateModel(provider, id, m)
	})
	if err != nil {
		return printConfigError(streams, "we models model "+sub, err)
	}
	outWritef(streams.Stdout, "model %s: %s/%s\n", map[string]string{"add": "added", "edit": "updated"}[sub], provider, id)
	return 0
}

func runConfigModelsSave(streams IO, cmd, op string, args []string) int {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var opts config.WizardOptions
	var proxyURL, providerProxyURL string
	var contextWindow, maxTokens tokenSizeFlag
	var path string
	var noComments, apiKeyStdin, noDefault, probe, interactive bool
	var tlsInsecure, providerTLSInsecure bool
	headers := headerFlags{}
	fs.StringVar(&opts.Provider, "provider", "", "provider name")
	fs.StringVar(&opts.API, "api", "", "API type (default for a new provider: anthropic-messages)")
	fs.StringVar(&opts.BaseURL, "base-url", "", "provider API base URL")
	fs.StringVar(&opts.AuthRef, "auth-ref", "", "auth.yaml/auth.json credential entry name")
	fs.StringVar(&opts.APIKeyEnv, "api-key-env", "", "credential environment variable name")
	fs.StringVar(&proxyURL, "proxy", "", "model HTTP/SOCKS5 proxy URL (http://[user:password@]host[:port] or socks5://[user:password@]host[:port]; empty clears)")
	fs.StringVar(&providerProxyURL, "provider-proxy", "", "provider HTTP/SOCKS5 proxy URL (http://[user:password@]host[:port] or socks5://[user:password@]host[:port]; empty clears)")
	fs.BoolVar(&tlsInsecure, "tls-insecure", false, "disable TLS certificate verification for this model LLM requests (explicit opt-in for a self-signed gateway; default false)")
	fs.BoolVar(&providerTLSInsecure, "provider-tls-insecure", false, "disable TLS certificate verification for this provider LLM requests (explicit opt-in for a self-signed gateway; default false)")
	fs.StringVar(&opts.Model, "model", "", "model identifier")
	fs.StringVar(&opts.Name, "name", "", "human-readable model name")
	fs.StringVar(&opts.ModelAPI, "model-api", "", "model-specific API override")
	fs.Var(&contextWindow, "context-window", "context window size in tokens (K/M suffixes accepted, e.g. 130K, 1M)")
	fs.Var(&maxTokens, "max-tokens", "maximum output tokens (K/M suffixes accepted)")
	fs.BoolVar(&opts.Thinking, "thinking", false, "model supports thinking/reasoning")
	fs.BoolVar(&opts.Tools, "tools", false, "model supports tool calls")
	fs.Float64Var(&opts.InputCost, "input-cost", 0, "API price per 1M uncached input tokens")
	fs.Float64Var(&opts.OutputCost, "output-cost", 0, "API price per 1M output tokens")
	fs.Float64Var(&opts.CacheReadCost, "cache-read-cost", 0, "API price per 1M cache-hit input tokens")
	fs.Float64Var(&opts.CacheWriteCost, "cache-write-cost", 0, "API price per 1M cache-write input tokens")
	fs.StringVar(&opts.Currency, "currency", "", "pricing currency code (default USD)")
	fs.Float64Var(&opts.PowerWatts, "power-watts", 0, "local model power draw in watts (TDP or measured)")
	fs.Float64Var(&opts.EnergyPriceKWh, "energy-price-kwh", 0, "electricity price per kWh for local models")
	fs.Float64Var(&opts.EnergyJPerToken, "energy-j-per-token", 0, "calibrated energy per token in joules (local models)")
	fs.BoolVar(&opts.SetDefault, "set-default", true, "set the model as default-model")
	fs.BoolVar(&noDefault, "no-default", false, "do not change default-model")
	fs.StringVar(&opts.DefaultModel, "default-model", "", "default-model value: provider/model[:thinking], last, default or auto")
	fs.BoolVar(&apiKeyStdin, "api-key-stdin", false, "read the API key from stdin (never echoed)")
	fs.Var(&headers, "header", "extra HTTP header key=value (repeatable)")
	fs.StringVar(&path, "path", "", "config file path")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	fs.BoolVar(&probe, "probe", false, "probe the provider base URL reachability after saving")
	fs.BoolVar(&interactive, "interactive", false, "start the interactive model/provider wizard")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "%s: %v\n", cmd, err)
		return 2
	}
	opts.ContextWindow = contextWindow.value
	opts.MaxTokens = maxTokens.value
	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	opts.ThinkingSet = visited["thinking"]
	opts.ToolsSet = visited["tools"]
	opts.ProxySet = visited["proxy"]
	opts.Proxy = strings.TrimSpace(proxyURL)
	opts.ProviderProxySet = visited["provider-proxy"]
	opts.ProviderProxy = strings.TrimSpace(providerProxyURL)
	opts.TLSInsecureSet = visited["tls-insecure"]
	opts.TLSInsecure = tlsInsecure
	opts.ProviderTLSInsecureSet = visited["provider-tls-insecure"]
	opts.ProviderTLSInsecure = providerTLSInsecure
	rest := fs.Args()
	if opts.Provider == "" && len(rest) > 0 {
		opts.Provider = rest[0]
		rest = rest[1:]
	}
	if opts.Model == "" && len(rest) > 0 {
		opts.Model = rest[0]
	}
	interactiveAllowed := map[string]bool{"interactive": true, "path": true, "no-comments": true, "probe": true}
	hasDataFlag := false
	fs.Visit(func(f *flag.Flag) {
		if !interactiveAllowed[f.Name] {
			hasDataFlag = true
		}
	})
	if interactive {
		if strings.TrimSpace(opts.Provider) != "" || strings.TrimSpace(opts.Model) != "" || hasDataFlag {
			outWritef(streams.Stderr, "%s: --interactive cannot be combined with model value flags or positional provider/model\n", cmd)
			return 2
		}
		return runConfigWizardInteractive(streams, path, noComments, true)
	}
	if strings.TrimSpace(opts.Provider) == "" && strings.TrimSpace(opts.Model) == "" && !hasDataFlag && streamIsTerminal(streams) {
		return runConfigWizardInteractive(streams, path, noComments, true)
	}
	if strings.TrimSpace(opts.Provider) == "" || strings.TrimSpace(opts.Model) == "" {
		outWritef(streams.Stderr, "%s: --provider and --model are required (or --interactive on a TTY)\n", cmd)
		return 2
	}
	opts.Headers = map[string]string(headers)
	if noDefault {
		opts.SetDefault = false
	}
	if opts.DefaultModel != "" {
		opts.SetDefault = true
	}
	if op == "edit" {
		cfg, lerr := loadConfigForCLI(path)
		if lerr != nil {
			return printConfigError(streams, cmd, lerr)
		}
		if _, ok := cfg.Providers[opts.Provider]; !ok {
			return printConfigError(streams, cmd, fmt.Errorf("unknown provider %q", opts.Provider))
		}
		if _, ok := cfg.Providers[opts.Provider].Models[opts.Model]; !ok {
			return printConfigError(streams, cmd, fmt.Errorf("unknown model %q in provider %q", opts.Model, opts.Provider))
		}
	}
	if apiKeyStdin {
		data, err := io.ReadAll(streams.Stdin)
		if err != nil {
			outWritef(streams.Stderr, "%s: read stdin: %v\n", cmd, err)
			return 1
		}
		opts.APIKey = strings.TrimSpace(string(data))
		if opts.APIKey == "" {
			outWritef(streams.Stderr, "%s: empty API key on stdin\n", cmd)
			return 2
		}
	}
	svc := &config.Service{Dir: config.DefaultDir(), Path: path, NoComments: noComments}
	cfg, err := svc.Wizard(opts)
	if err != nil {
		return printConfigError(streams, cmd, err)
	}
	outWritef(streams.Stdout, "model saved: provider=%s api=%s model=%s default=%s\n",
		opts.Provider, cfg.Providers[opts.Provider].API, opts.Model, cfg.DefaultModel)
	outWritef(streams.Stdout, "config written: %s\n", config.ModelsPathFor(svc.FilePath()))
	if opts.APIKey != "" {
		authName := opts.AuthRef
		if authName == "" {
			authName = opts.Provider
		}
		outWritef(streams.Stdout, "auth: saved credentials for %s\n", authName)
	}
	if probe {
		ok, detail := config.ProbeEndpoint(cfg.Providers[opts.Provider].BaseURL)
		status := "unreachable"
		if ok {
			status = "reachable"
		}
		outWritef(streams.Stdout, "probe: %s (%s)\n", status, detail)
	}
	return 0
}

func loadConfigForCLI(path string) (config.Config, error) {
	if strings.TrimSpace(path) != "" {
		return config.Load(path)
	}
	return config.Load("")
}

func filterModelsByProvider(entries []config.ModelEntry, provider string) []config.ModelEntry {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return entries
	}
	out := make([]config.ModelEntry, 0, len(entries))
	for _, e := range entries {
		if strings.EqualFold(e.Provider, provider) {
			out = append(out, e)
		}
	}
	return out
}

func printModelEntries(w io.Writer, entries []config.ModelEntry) {
	if len(entries) == 0 {
		outWriteln(w, "no models configured")
		return
	}
	for _, e := range entries {
		mark := ""
		if e.Default {
			mark = "*"
		}
		extra := ""
		if e.Name != "" {
			extra = "  " + e.Name
		}
		outWritef(w, "%s\t%s\t%s\t%s%s\n", e.Ref, e.API, mark, e.BaseURL, extra)
	}
}

func writeJSON(streams IO, v any) int {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		outWritef(streams.Stderr, "we: encode JSON: %v\n", err)
		return 1
	}
	data = append(data, '\n')
	if _, err := streams.Stdout.Write(data); err != nil {
		outWritef(streams.Stderr, "we: write JSON: %v\n", err)
		return 1
	}
	return 0
}

// EOF: "config_models.go"
