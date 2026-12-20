// File: "models.go"

package config

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/azorg/cterm/pkg/yconf"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
)

// Provider describes one configured LLM provider endpoint and its models.
type Provider struct {
	// API is the provider API type (anthropic-messages, openai-completions,
	// google-generative-ai, ollama).
	API string `yaml:"api" json:"api"`

	// BaseURL overrides the API base URL; empty uses the API default.
	BaseURL string `yaml:"base-url,omitempty" json:"base-url,omitempty"`

	// AuthRef names an auth.json credential entry; empty uses the provider name.
	AuthRef string `yaml:"auth-ref,omitempty" json:"auth-ref,omitempty"`

	// APIKeyEnv names an environment variable holding the credential.
	APIKeyEnv string `yaml:"api-key-env,omitempty" json:"api-key-env,omitempty"`

	// Headers are extra HTTP headers sent to the provider.
	Headers map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`

	// Models maps model identifiers to model metadata and overrides.
	Models map[string]Model `yaml:"models,omitempty" json:"models,omitempty"`
}

// ParseTokenCount parses a token count or human-readable size such as
// "1000000", "130K" or "1M". K/M suffixes are case-insensitive and may be
// fractional (e.g. 1.5M); a zero value is allowed for clearing limits.
func ParseTokenCount(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("empty token count")
	}
	mult := 1.0
	switch s[len(s)-1] {
	case 'k', 'K':
		mult = TokenKiloMultiplier
		s = strings.TrimSpace(s[:len(s)-1])
	case 'm', 'M':
		mult = TokenMillionMultiplier
		s = strings.TrimSpace(s[:len(s)-1])
	}
	if s == "" {
		return 0, fmt.Errorf("invalid token count %q", raw)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, fmt.Errorf("invalid token count %q", raw)
	}
	result := math.Round(v * mult)
	maxInt := int(^uint(0) >> 1)
	if result > float64(maxInt) {
		return 0, fmt.Errorf("token count %q is too large", raw)
	}
	return int(result), nil
}

// Model describes one model entry within a provider.
type Model struct {
	// Name is an optional human-readable model name.
	Name string `yaml:"name,omitempty" json:"name,omitempty"`

	// API overrides the provider API type for this model.
	API string `yaml:"api,omitempty" json:"api,omitempty"`

	// BaseURL overrides the provider base URL for this model.
	BaseURL string `yaml:"base-url,omitempty" json:"base-url,omitempty"`

	// AuthRef overrides the provider auth reference for this model.
	AuthRef string `yaml:"auth-ref,omitempty" json:"auth-ref,omitempty"`

	// APIKeyEnv overrides the provider credential env variable name.
	APIKeyEnv string `yaml:"api-key-env,omitempty" json:"api-key-env,omitempty"`

	// Headers are extra HTTP headers merged over provider headers.
	Headers map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`

	// ContextWindow is the model context size in tokens (0: unknown).
	ContextWindow int `yaml:"context-window,omitempty" json:"context-window,omitempty"`

	// MaxTokens is the maximum output tokens (0: config/default).
	MaxTokens int `yaml:"max-tokens,omitempty" json:"max-tokens,omitempty"`

	// Input lists supported input modalities (text, image, ...).
	Input []string `yaml:"input,omitempty" json:"input,omitempty"`

	// Output lists supported output modalities (text, ...).
	Output []string `yaml:"output,omitempty" json:"output,omitempty"`

	// Thinking reports whether the model supports thinking/reasoning.
	Thinking bool `yaml:"thinking,omitempty" json:"thinking,omitempty"`

	// Tools reports whether the model supports tool calls.
	Tools bool `yaml:"tools,omitempty" json:"tools,omitempty"`

	// Compat holds provider-specific compatibility flags.
	Compat map[string]string `yaml:"compat,omitempty" json:"compat,omitempty"`

	// InputCost is the API price per 1M uncached input tokens (currency units).
	InputCost float64 `yaml:"input-cost,omitempty" json:"input-cost,omitempty"`

	// OutputCost is the API price per 1M output tokens (currency units).
	OutputCost float64 `yaml:"output-cost,omitempty" json:"output-cost,omitempty"`

	// CacheReadCost is the API price per 1M cache-hit input tokens.
	CacheReadCost float64 `yaml:"cache-read-cost,omitempty" json:"cache-read-cost,omitempty"`

	// CacheWriteCost is the API price per 1M cache-write input tokens.
	CacheWriteCost float64 `yaml:"cache-write-cost,omitempty" json:"cache-write-cost,omitempty"`

	// Currency is the pricing currency code (default USD).
	Currency string `yaml:"currency,omitempty" json:"currency,omitempty"`

	// PowerWatts is the local model power draw for kWh energy-cost accounting.
	PowerWatts float64 `yaml:"power-watts" json:"power-watts"`

	// EnergyPriceKWh is the electricity price per kWh for local models.
	EnergyPriceKWh float64 `yaml:"energy-price-kwh" json:"energy-price-kwh"`

	// EnergyJPerToken is the calibrated energy per token in joules (blended
	// input+output tokens); when positive it takes precedence over PowerWatts.
	EnergyJPerToken float64 `yaml:"energy-j-per-token" json:"energy-j-per-token"`
}

// ModelsFile is the persistent models.yaml models/provider configuration.
type ModelsFile struct {
	// Provider is the legacy single-provider identifier (compatibility).
	Provider string `yaml:"provider,omitempty" json:"provider,omitempty"`

	// Model is the legacy single-model identifier (compatibility).
	Model string `yaml:"model,omitempty" json:"model,omitempty"`

	// BaseURL is the legacy provider API base URL override.
	BaseURL string `yaml:"base-url,omitempty" json:"base-url,omitempty"`

	// DefaultModel selects the default model as provider/model[:thinking] or
	// one of the special selectors last, default, auto.
	DefaultModel string `yaml:"default-model,omitempty" json:"default-model,omitempty"`

	// LastModel records the last user-selected model reference for default-model: last.
	LastModel string `yaml:"last-model,omitempty" json:"last-model,omitempty"`

	// Providers maps provider names to their API endpoints and models.
	Providers map[string]Provider `yaml:"providers,omitempty" json:"providers,omitempty"`
}

// Resolved is a fully resolved model selection.
type Resolved struct {
	// Ref is the normalized provider/model[:thinking] reference.
	Ref string

	// Provider is the provider name.
	Provider string

	// Model is the model identifier without the thinking suffix.
	Model string

	// Thinking is the optional thinking level.
	Thinking string

	// API is the canonical API identifier.
	API string

	// BaseURL is the effective endpoint base URL.
	BaseURL string

	// AuthRef is the effective auth.json reference.
	AuthRef string

	// APIKeyEnv is the effective credential environment variable name.
	APIKeyEnv string

	// Headers are the merged provider/model HTTP headers.
	Headers map[string]string

	// ContextWindow and MaxTokens are effective model limits (0 = unset).
	ContextWindow int
	MaxTokens     int

	// ModelConfig is the model metadata (zero value for dynamic models).
	ModelConfig Model
}

// ModelEntry is one row for model listing and selection UIs.
type ModelEntry struct {
	Provider      string   `json:"provider"`
	Model         string   `json:"model"`
	Ref           string   `json:"ref"`
	Name          string   `json:"name,omitempty"`
	API           string   `json:"api"`
	BaseURL       string   `json:"base-url,omitempty"`
	ContextWindow int      `json:"context-window,omitempty"`
	MaxTokens     int      `json:"max-tokens,omitempty"`
	Thinking      bool     `json:"thinking,omitempty"`
	Tools         bool     `json:"tools,omitempty"`
	Input         []string `json:"input,omitempty"`
	Output        []string `json:"output,omitempty"`
	Default       bool     `json:"default,omitempty"`

	// InputCost/OutputCost/CacheReadCost/CacheWriteCost are prices per 1M tokens.
	InputCost      float64 `json:"input-cost,omitempty"`
	OutputCost     float64 `json:"output-cost,omitempty"`
	CacheReadCost  float64 `json:"cache-read-cost,omitempty"`
	CacheWriteCost float64 `json:"cache-write-cost,omitempty"`
	Currency       string  `json:"currency,omitempty"`

	// PowerWatts/EnergyPriceKWh/EnergyJPerToken configure local energy accounting.
	PowerWatts      float64 `json:"power-watts,omitempty"`
	EnergyPriceKWh  float64 `json:"energy-price-kwh,omitempty"`
	EnergyJPerToken float64 `json:"energy-j-per-token,omitempty"`
}

// Special default-model selectors (REQ-CFG-012).
const (
	// DefaultModelLast selects the last user-selected model, falling back to
	// the default model when it is absent or unavailable.
	DefaultModelLast = "last"
	// DefaultModelDefault selects the explicit default model or the built-in one.
	DefaultModelDefault = "default"
	// DefaultModelAuto selects the first available configured model in
	// deterministic provider/model order.
	DefaultModelAuto = "auto"
)

// NormalizeDefaultModelSpecial returns the canonical special selector value.
func NormalizeDefaultModelSpecial(ref string) (string, bool) {
	switch v := strings.ToLower(strings.TrimSpace(ref)); v {
	case DefaultModelLast, DefaultModelDefault, DefaultModelAuto:
		return v, true
	default:
		return "", false
	}
}

// IsDefaultModelSpecial reports whether ref is last, default or auto.
func IsDefaultModelSpecial(ref string) bool {
	_, ok := NormalizeDefaultModelSpecial(ref)
	return ok
}

func (c Config) defaultFallbackRef() string {
	if p := strings.TrimSpace(c.Provider); p != "" {
		if m := strings.TrimSpace(c.Model); m != "" {
			return p + "/" + m
		}
	}
	return ""
}

// firstAvailableModelRef returns the first configured model in deterministic
// provider/model order for default-model: auto.
func (c Config) firstAvailableModelRef() (string, bool) {
	if len(c.Providers) > 0 {
		names := make([]string, 0, len(c.Providers))
		for name := range c.Providers {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			p := c.Providers[name]
			ids := make([]string, 0, len(p.Models))
			for id := range p.Models {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				ref := name + "/" + id
				if _, err := c.resolveConcreteRef(ref); err == nil {
					return ref, true
				}
			}
		}
		return "", false
	}
	if p, m := strings.TrimSpace(c.Provider), strings.TrimSpace(c.Model); p != "" && m != "" {
		return p + "/" + m, true
	}
	return "", false
}

// DefaultModelRef resolves default-model (including last/default/auto) into a
// concrete provider/model[:thinking] reference.
func (c Config) DefaultModelRef() (string, error) {
	r, err := c.Resolve("")
	if err != nil {
		return "", err
	}
	return r.Ref, nil
}

// RecordLastModel persists ref as the last user-selected model in the models
// file under dir. default-model: last resolves it on later launches.
func RecordLastModel(dir, ref string) error {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	if err := os.MkdirAll(dir, AgentDirPerm); err != nil {
		return fmt.Errorf("config: mkdir: %w", err)
	}
	path := ModelsPath(dir)
	var mf ModelsFile
	if _, err := os.Stat(path); err == nil {
		if err := yconf.Read(&mf, path); err != nil {
			return fmt.Errorf("config: read models %s: %w", path, err)
		}
	}
	if mf.LastModel == ref {
		return nil
	}
	mf.LastModel = ref
	if err := yconf.RewriteCommented(mf, path, false, Docs()); err != nil {
		return fmt.Errorf("config: write models %s: %w", path, err)
	}
	return nil
}

// thinkingLevels lists the accepted thinking suffix values.
var thinkingLevels = map[string]bool{
	"off": true, "minimal": true, "low": true, "medium": true,
	"high": true, "xhigh": true, "max": true,
}

// ParseModelRef parses provider/model[:thinking].
func ParseModelRef(ref string) (provider, model, thinking string, err error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", "", "", errors.New("config: empty model reference")
	}
	slash := strings.Index(ref, "/")
	if slash <= 0 || slash == len(ref)-1 {
		return "", "", "", fmt.Errorf("config: invalid model reference %q (want provider/model[:thinking])", ref)
	}
	provider = strings.TrimSpace(ref[:slash])
	rest := ref[slash+1:]
	if idx := strings.LastIndex(rest, ":"); idx > 0 && idx < len(rest)-1 {
		suffix := strings.ToLower(rest[idx+1:])
		if thinkingLevels[suffix] {
			thinking = suffix
			rest = rest[:idx]
		}
	}
	model = strings.TrimSpace(rest)
	if provider == "" || model == "" {
		return "", "", "", fmt.Errorf("config: invalid model reference %q (want provider/model[:thinking])", ref)
	}
	return provider, model, thinking, nil
}

// Normalize fills compatibility fields and canonical API aliases in place.
func (c *Config) Normalize() {
	if strings.TrimSpace(c.PermissionMode) != "" {
		if m, err := perm.ParseMode(c.PermissionMode); err == nil {
			c.PermissionMode = string(m)
		}
	}
	if strings.TrimSpace(c.DefaultModel) == "" {
		if strings.TrimSpace(c.Provider) != "" && strings.TrimSpace(c.Model) != "" {
			c.DefaultModel = c.Provider + "/" + c.Model
		} else if len(c.Providers) == 1 {
			for name, p := range c.Providers {
				if len(p.Models) == 1 {
					for id := range p.Models {
						c.DefaultModel = name + "/" + id
					}
				} else if strings.TrimSpace(c.Model) != "" {
					c.DefaultModel = name + "/" + c.Model
				}
			}
		}
	}
	if strings.TrimSpace(c.DefaultModel) != "" {
		if prov, mod, _, err := ParseModelRef(c.DefaultModel); err == nil {
			c.Provider = prov
			c.Model = mod
		}
	}
	for name, p := range c.Providers {
		if api, ok := llm.NormalizeAPI(p.API); ok {
			p.API = api
		}
		for id, m := range p.Models {
			if api, ok := llm.NormalizeAPI(m.API); ok {
				m.API = api
			}
			p.Models[id] = m
		}
		c.Providers[name] = p
	}
	if p, ok := c.Providers[c.Provider]; ok {
		c.BaseURL = p.BaseURL
		if m, ok := p.Models[c.Model]; ok && strings.TrimSpace(m.BaseURL) != "" {
			c.BaseURL = m.BaseURL
		}
	}
}

// validateModels validates providers, models and default-model.
func (c Config) validateModels() error {
	defaultModel := strings.TrimSpace(c.DefaultModel)
	provider := strings.TrimSpace(c.Provider)
	model := strings.TrimSpace(c.Model)
	if defaultModel == "" && provider == "" && model == "" && len(c.Providers) == 0 {
		// An empty configuration is valid; setup is completed by the wizard
		// or by adding providers/models later.
		return nil
	}
	if len(c.Providers) == 0 {
		if defaultModel == "" {
			if provider == "" {
				return errors.New("config: provider is required")
			}
			if model == "" {
				return errors.New("config: model is required")
			}
			return errors.New("config: default-model is required")
		}
		if provider == "" {
			return errors.New("config: provider is required")
		}
		if model == "" {
			return errors.New("config: model is required")
		}
		if _, err := legacyAPI(provider); err != nil {
			return err
		}
	} else {
		for name, p := range c.Providers {
			if err := validateProvider(name, p); err != nil {
				return err
			}
		}
		if defaultModel == "" && provider == "" && model == "" {
			hasModels := false
			for _, p := range c.Providers {
				if len(p.Models) > 0 {
					hasModels = true
					break
				}
			}
			if !hasModels {
				return nil
			}
			return errors.New("config: default-model is required")
		}
	}
	ref, err := c.resolveRef("")
	if err != nil {
		return err
	}
	// A configured provider with an explicit model list must contain the
	// referenced model; providers without a list accept dynamic model IDs.
	if p, ok := c.Providers[ref.Provider]; ok && len(p.Models) > 0 {
		if _, exists := p.Models[ref.Model]; !exists {
			return fmt.Errorf("config: unknown model %q for provider %q", ref.Model, ref.Provider)
		}
	}
	return nil
}

func validateProvider(name string, p Provider) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("config: provider name is required")
	}
	if strings.TrimSpace(p.API) == "" {
		return fmt.Errorf("config: provider %q: api is required", name)
	}
	if _, ok := llm.NormalizeAPI(p.API); !ok {
		return fmt.Errorf("config: provider %q: unsupported api %q (supported: %s)", name, p.API, strings.Join(llm.SupportedAPIs(), ", "))
	}
	if err := validateBaseURL(name, p.BaseURL); err != nil {
		return err
	}
	for id, m := range p.Models {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("config: provider %q: model id is required", name)
		}
		if strings.TrimSpace(m.API) != "" {
			if _, ok := llm.NormalizeAPI(m.API); !ok {
				return fmt.Errorf("config: provider %q model %q: unsupported api %q", name, id, m.API)
			}
		}
		if err := validateBaseURL(name+"/"+id, m.BaseURL); err != nil {
			return err
		}
		if m.ContextWindow < 0 {
			return fmt.Errorf("config: provider %q model %q: context-window must be positive", name, id)
		}
		if m.MaxTokens < 0 {
			return fmt.Errorf("config: provider %q model %q: max-tokens must be positive", name, id)
		}
	}
	return nil
}

func validateBaseURL(owner, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("config: %s: invalid base-url %q", owner, raw)
	}
	return nil
}

// legacyAPI returns the canonical API for an implicit legacy provider name.
func legacyAPI(provider string) (string, error) {
	if api, ok := llm.NormalizeAPI(provider); ok {
		return api, nil
	}
	return "", fmt.Errorf("config: provider %q is not configured (add providers.%s)", provider, provider)
}

// Resolve resolves a model reference (empty uses default-model) into a full
// provider/model/API selection.
func (c Config) Resolve(ref string) (Resolved, error) {
	r, err := c.resolveRef(ref)
	if err != nil {
		return Resolved{}, err
	}
	if api, ok := llm.NormalizeAPI(r.API); ok {
		r.API = api
	}
	if r.BaseURL == "" {
		r.BaseURL = llm.DefaultBaseURL(r.API)
	}
	if r.APIKeyEnv == "" {
		r.APIKeyEnv = llm.DefaultAPIKeyEnv(r.API)
	}
	if r.Headers == nil {
		r.Headers = map[string]string{}
	}
	thinking := r.Thinking
	r.Ref = r.Provider + "/" + r.Model
	if thinking != "" {
		r.Ref += ":" + thinking
	}
	return r, nil
}

func (c Config) resolveRef(ref string) (Resolved, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		ref = strings.TrimSpace(c.DefaultModel)
	}
	if ref == "" && c.Provider != "" && c.Model != "" {
		ref = c.Provider + "/" + c.Model
	}
	if special, ok := NormalizeDefaultModelSpecial(ref); ok {
		switch special {
		case DefaultModelDefault:
			ref = c.defaultFallbackRef()
			if ref == "" {
				return Resolved{}, fmt.Errorf("config: default-model default: no default model configured")
			}
		case DefaultModelAuto:
			autoRef, ok := c.firstAvailableModelRef()
			if !ok {
				return Resolved{}, fmt.Errorf("config: default-model auto: no configured models")
			}
			ref = autoRef
		case DefaultModelLast:
			if last := strings.TrimSpace(c.LastModel); last != "" {
				if r, err := c.resolveConcreteRef(last); err == nil {
					return r, nil
				}
			}
			fallback := c.defaultFallbackRef()
			if fallback == "" {
				return Resolved{}, fmt.Errorf("config: default-model last: no default model configured")
			}
			if _, err := c.resolveConcreteRef(fallback); err == nil {
				ref = fallback
			} else {
				return Resolved{}, fmt.Errorf("config: default-model last: no usable default model configured")
			}
		}
	}
	if strings.TrimSpace(ref) == "" {
		return Resolved{}, fmt.Errorf("config: no model configured (set default-model, pass --model, or run we config wizard)")
	}
	return c.resolveConcreteRef(ref)
}

func (c Config) resolveConcreteRef(ref string) (Resolved, error) {
	providerName, modelID, thinking, err := ParseModelRef(ref)
	if err != nil {
		return Resolved{}, fmt.Errorf("config: invalid model reference %q (want provider/model[:thinking], last, default, or auto)", ref)
	}
	var (
		prov    Provider
		model   Model
		exists  bool
		dynamic bool
	)
	if c.Providers != nil {
		prov, exists = c.Providers[providerName]
	}
	if !exists {
		api, lerr := legacyAPI(providerName)
		if lerr == nil {
			// Implicit legacy provider (zero-config / old provider/model fields).
			base := ""
			if providerName == c.Provider {
				base = c.BaseURL
			}
			prov = Provider{
				API:       api,
				BaseURL:   base,
				APIKeyEnv: "",
			}
			dynamic = true
			exists = true
		}
	}
	if !exists {
		return Resolved{}, fmt.Errorf("config: unknown provider %q in model reference %q", providerName, ref)
	}
	if prov.Models != nil {
		if m, ok := prov.Models[modelID]; ok {
			model = m
		} else if len(prov.Models) > 0 && !dynamic {
			return Resolved{}, fmt.Errorf("config: unknown model %q for provider %q", modelID, providerName)
		}
	}
	api := prov.API
	if strings.TrimSpace(model.API) != "" {
		api = model.API
	}
	api, ok := llm.NormalizeAPI(api)
	if !ok {
		return Resolved{}, fmt.Errorf("config: provider %q: unsupported api %q", providerName, api)
	}
	baseURL := prov.BaseURL
	if strings.TrimSpace(model.BaseURL) != "" {
		baseURL = model.BaseURL
	}
	authRef := prov.AuthRef
	if strings.TrimSpace(model.AuthRef) != "" {
		authRef = model.AuthRef
	}
	apiKeyEnv := prov.APIKeyEnv
	if strings.TrimSpace(model.APIKeyEnv) != "" {
		apiKeyEnv = model.APIKeyEnv
	}
	headers := map[string]string{}
	for k, v := range prov.Headers {
		headers[k] = v
	}
	for k, v := range model.Headers {
		headers[k] = v
	}
	return Resolved{
		Provider:      providerName,
		Model:         modelID,
		Thinking:      thinking,
		API:           api,
		BaseURL:       baseURL,
		AuthRef:       authRef,
		APIKeyEnv:     apiKeyEnv,
		Headers:       headers,
		ContextWindow: model.ContextWindow,
		MaxTokens:     model.MaxTokens,
		ModelConfig:   model,
	}, nil
}

// ResolveAPIKey returns the credential for a resolved model using the order:
// explicit env var (APIKeyEnv), conventional env var, auth.json entry.
// Local providers that do not require credentials may return an empty key.
func ResolveAPIKey(r Resolved, dir string) (string, error) {
	if r.APIKeyEnv != "" {
		if v := strings.TrimSpace(os.Getenv(r.APIKeyEnv)); v != "" {
			return v, nil
		}
	}
	if env := llm.DefaultAPIKeyEnv(r.API); env != "" && env != r.APIKeyEnv {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return v, nil
		}
	}
	if r.API == llm.APIGoogleGenerative {
		if v := strings.TrimSpace(os.Getenv("GEMINI_API_KEY")); v != "" {
			return v, nil
		}
	}
	name := r.AuthRef
	if name == "" {
		name = r.Provider
	}
	key, err := LoadAPIKey(dir, name)
	if err != nil {
		return "", err
	}
	return key, nil
}

// ListModels returns sorted configured models (including the implicit
// legacy provider).
func (c Config) ListModels() []ModelEntry {
	var out []ModelEntry
	defaultRef := ""
	if r, err := c.Resolve(""); err == nil {
		defaultRef = r.Provider + "/" + r.Model
	}
	if len(c.Providers) == 0 && strings.TrimSpace(c.Provider) != "" && strings.TrimSpace(c.Model) != "" {
		api, err := legacyAPI(c.Provider)
		if err == nil {
			base := c.BaseURL
			if base == "" {
				base = llm.DefaultBaseURL(api)
			}
			out = append(out, ModelEntry{
				Provider: c.Provider,
				Model:    c.Model,
				Ref:      c.Provider + "/" + c.Model,
				API:      api,
				BaseURL:  base,
				Default:  defaultRef == "" || defaultRef == c.Provider+"/"+c.Model,
			})
		}
	}
	for name, p := range c.Providers {
		api, _ := llm.NormalizeAPI(p.API)
		base := p.BaseURL
		if base == "" {
			base = llm.DefaultBaseURL(api)
		}
		for id, m := range p.Models {
			mapi := api
			if strings.TrimSpace(m.API) != "" {
				if normalized, ok := llm.NormalizeAPI(m.API); ok {
					mapi = normalized
				}
			}
			mbase := base
			if strings.TrimSpace(m.BaseURL) != "" {
				mbase = m.BaseURL
			}
			out = append(out, ModelEntry{
				Provider:        name,
				Model:           id,
				Ref:             name + "/" + id,
				Name:            m.Name,
				API:             mapi,
				BaseURL:         mbase,
				ContextWindow:   m.ContextWindow,
				MaxTokens:       m.MaxTokens,
				Thinking:        m.Thinking,
				Tools:           m.Tools,
				Input:           m.Input,
				Output:          m.Output,
				Default:         defaultRef == name+"/"+id,
				InputCost:       m.InputCost,
				OutputCost:      m.OutputCost,
				CacheReadCost:   m.CacheReadCost,
				CacheWriteCost:  m.CacheWriteCost,
				Currency:        m.Currency,
				PowerWatts:      m.PowerWatts,
				EnergyPriceKWh:  m.EnergyPriceKWh,
				EnergyJPerToken: m.EnergyJPerToken,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Provider != out[j].Provider {
			return out[i].Provider < out[j].Provider
		}
		return out[i].Model < out[j].Model
	})
	return out
}

// FilterModels returns entries whose ref/provider/model/name contains query
// (case-insensitive). An empty query returns all entries.
func FilterModels(entries []ModelEntry, query string) []ModelEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return entries
	}
	out := make([]ModelEntry, 0, len(entries))
	for _, e := range entries {
		hay := strings.ToLower(strings.Join([]string{e.Ref, e.Provider, e.Model, e.Name}, " "))
		if strings.Contains(hay, q) {
			out = append(out, e)
		}
	}
	return out
}

// ParseModelPatterns splits a comma-separated --models pattern list and
// trims empty entries.
func ParseModelPatterns(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// MatchModelPattern reports whether one --models pattern matches entry.
// Patterns accept provider/model or model globs (*, ?), exact or fuzzy
// case-insensitive names, and an optional :thinking suffix which is ignored
// for matching.
func MatchModelPattern(pattern string, entry ModelEntry) bool {
	p := strings.ToLower(strings.TrimSpace(pattern))
	if p == "" {
		return false
	}
	if idx := strings.LastIndex(p, ":"); idx > 0 && idx < len(p)-1 {
		if thinkingLevels[p[idx+1:]] {
			p = p[:idx]
		}
	}
	if p == "" {
		return false
	}
	candidates := []string{
		strings.ToLower(entry.Ref),
		strings.ToLower(entry.Model),
		strings.ToLower(entry.Provider + "/" + entry.Model),
		strings.ToLower(entry.Name),
	}
	hasGlob := strings.ContainsAny(p, "*?[")
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if ok, err := path.Match(p, c); err == nil && ok {
			return true
		}
	}
	if hasGlob {
		return false
	}
	for _, c := range candidates {
		if c != "" && strings.Contains(c, p) {
			return true
		}
	}
	return false
}

// FilterModelsByPatterns keeps entries matching any --models pattern. An
// empty pattern list returns all entries.
func FilterModelsByPatterns(entries []ModelEntry, patterns []string) []ModelEntry {
	if len(patterns) == 0 {
		return entries
	}
	out := make([]ModelEntry, 0, len(entries))
	for _, e := range entries {
		for _, p := range patterns {
			if MatchModelPattern(p, e) {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// EOF: "models.go"
