// File: "service.go"

package config

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/azorg/we/internal/llm"
)

// Service is the single configuration mutation service shared by the CLI
// applets and future TUI wizards.
type Service struct {
	// Dir is the agent directory (default: DefaultDir()).
	Dir string

	// Path overrides the config file path; empty uses DefaultPath(Dir).
	Path string

	// NoComments disables generated YAML comments for new keys.
	NoComments bool
}

// NewService returns a Service bound to dir.
func NewService(dir string) *Service {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return &Service{Dir: dir}
}

// FilePath returns the configuration file path used by the service.
func (s *Service) FilePath() string {
	if strings.TrimSpace(s.Path) != "" {
		return s.Path
	}
	return DefaultPath(s.Dir)
}

// Load reads the configuration file without environment overrides.
func (s *Service) Load() (Config, error) {
	cfg, err := LoadFile(s.FilePath())
	if err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Update loads the config, applies fn, validates and saves it atomically
// while preserving YAML comments/order/unknown keys.
func (s *Service) Update(fn func(*Config) error) (Config, error) {
	cfg, err := s.Load()
	if err != nil {
		return cfg, err
	}
	if fn != nil {
		if err := fn(&cfg); err != nil {
			return cfg, err
		}
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	noComments := s.NoComments
	if err := Save(s.FilePath(), cfg, noComments); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// ProvidersMap returns the provider map, allocating it when nil.
func (c *Config) ProvidersMap() map[string]Provider {
	if c.Providers == nil {
		c.Providers = map[string]Provider{}
	}
	return c.Providers
}

func validateName(kind, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("config: %s name is required", kind)
	}
	if strings.ContainsAny(name, "/ \t\r\n") {
		return fmt.Errorf("config: invalid %s name %q", kind, name)
	}
	return nil
}

// AddProvider adds a new provider to the configuration.
func (c *Config) AddProvider(name string, p Provider) error {
	if err := validateName("provider", name); err != nil {
		return err
	}
	if _, exists := c.Providers[name]; exists {
		return fmt.Errorf("config: provider %q already exists", name)
	}
	normalized, err := normalizeProvider(name, p)
	if err != nil {
		return err
	}
	c.ProvidersMap()[name] = normalized
	return nil
}

// UpdateProvider replaces fields of an existing provider.
func (c *Config) UpdateProvider(name string, p Provider) error {
	if err := validateName("provider", name); err != nil {
		return err
	}
	if _, exists := c.Providers[name]; !exists {
		return fmt.Errorf("config: unknown provider %q", name)
	}
	normalized, err := normalizeProvider(name, p)
	if err != nil {
		return err
	}
	c.Providers[name] = normalized
	return nil
}

// RemoveProvider removes a provider that is not referenced as default.
func (c *Config) RemoveProvider(name string) error {
	if _, exists := c.Providers[name]; !exists {
		return fmt.Errorf("config: unknown provider %q", name)
	}
	if prov, _, _, err := ParseModelRef(c.DefaultModel); err == nil && prov == name {
		return fmt.Errorf("config: cannot remove provider %q: it is the default model provider", name)
	}
	if strings.TrimSpace(c.Provider) == name && strings.TrimSpace(c.Model) != "" {
		return fmt.Errorf("config: cannot remove provider %q: it is the default model provider", name)
	}
	delete(c.Providers, name)
	return nil
}

func normalizeProvider(name string, p Provider) (Provider, error) {
	if strings.TrimSpace(p.API) == "" {
		return p, fmt.Errorf("config: provider %q: api is required", name)
	}
	api, ok := llm.NormalizeAPI(p.API)
	if !ok {
		return p, fmt.Errorf("config: provider %q: unsupported api %q (supported: %s)", name, p.API, strings.Join(llm.SupportedAPIs(), ", "))
	}
	p.API = api
	for id, m := range p.Models {
		if strings.TrimSpace(m.API) != "" {
			mapi, ok := llm.NormalizeAPI(m.API)
			if !ok {
				return p, fmt.Errorf("config: provider %q model %q: unsupported api %q", name, id, m.API)
			}
			m.API = mapi
		}
		p.Models[id] = m
	}
	if err := validateProvider(name, p); err != nil {
		return p, err
	}
	return p, nil
}

// AddModel adds a model entry to an existing provider.
func (c *Config) AddModel(provider, id string, m Model) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("config: model id is required")
	}
	p, ok := c.Providers[provider]
	if !ok {
		return fmt.Errorf("config: unknown provider %q", provider)
	}
	if p.Models == nil {
		p.Models = map[string]Model{}
	}
	if _, exists := p.Models[id]; exists {
		return fmt.Errorf("config: model %q already exists in provider %q", id, provider)
	}
	if strings.TrimSpace(m.API) != "" {
		api, ok := llm.NormalizeAPI(m.API)
		if !ok {
			return fmt.Errorf("config: provider %q model %q: unsupported api %q", provider, id, m.API)
		}
		m.API = api
	}
	p.Models[id] = m
	if err := validateProvider(provider, p); err != nil {
		return err
	}
	c.Providers[provider] = p
	return nil
}

// UpdateModel replaces an existing model entry.
func (c *Config) UpdateModel(provider, id string, m Model) error {
	p, ok := c.Providers[provider]
	if !ok {
		return fmt.Errorf("config: unknown provider %q", provider)
	}
	if _, exists := p.Models[id]; !exists {
		return fmt.Errorf("config: unknown model %q in provider %q", id, provider)
	}
	if strings.TrimSpace(m.API) != "" {
		api, ok := llm.NormalizeAPI(m.API)
		if !ok {
			return fmt.Errorf("config: provider %q model %q: unsupported api %q", provider, id, m.API)
		}
		m.API = api
	}
	p.Models[id] = m
	if err := validateProvider(provider, p); err != nil {
		return err
	}
	c.Providers[provider] = p
	return nil
}

// EnergyPatch describes optional changes to a model's local energy fields.
type EnergyPatch struct {
	// Clear resets power-watts, energy-price-kwh and energy-j-per-token to zero.
	Clear bool
	// PowerWatts, EnergyPriceKWh and EnergyJPerToken set fields when non-nil.
	PowerWatts      *float64
	EnergyPriceKWh  *float64
	EnergyJPerToken *float64
	// Currency optionally updates the model currency code.
	Currency *string
}

// PatchModelEnergy applies patch to an explicit configured model.
func (c *Config) PatchModelEnergy(ref string, patch EnergyPatch) error {
	currency := ""
	if patch.Currency != nil {
		norm, err := NormalizeCurrency(*patch.Currency)
		if err != nil {
			return err
		}
		currency = norm
	}
	return c.MutateModel(ref, func(m *Model) error {
		if patch.Clear {
			m.PowerWatts = 0
			m.EnergyPriceKWh = 0
			m.EnergyJPerToken = 0
		}
		if patch.PowerWatts != nil {
			m.PowerWatts = *patch.PowerWatts
		}
		if patch.EnergyPriceKWh != nil {
			m.EnergyPriceKWh = *patch.EnergyPriceKWh
		}
		if patch.EnergyJPerToken != nil {
			m.EnergyJPerToken = *patch.EnergyJPerToken
		}
		if patch.Currency != nil {
			m.Currency = currency
		}
		return nil
	})
}

// MutateModel resolves ref, applies fn to the explicit provider/model entry,
// and stores the updated model back into the configuration.
func (c *Config) MutateModel(ref string, fn func(*Model) error) error {
	if fn == nil {
		return errors.New("config: mutate model: callback is required")
	}
	r, err := c.Resolve(ref)
	if err != nil {
		return err
	}
	p, ok := c.Providers[r.Provider]
	if !ok {
		return fmt.Errorf("config: model %q is not an explicit configured model", ref)
	}
	m, ok := p.Models[r.Model]
	if !ok {
		return fmt.Errorf("config: unknown model %q in provider %q", r.Model, r.Provider)
	}
	if err := fn(&m); err != nil {
		return err
	}
	p.Models[r.Model] = m
	c.Providers[r.Provider] = p
	return nil
}

// RemoveModel removes a model entry that is not referenced as default.
func (c *Config) RemoveModel(provider, id string) error {
	p, ok := c.Providers[provider]
	if !ok {
		return fmt.Errorf("config: unknown provider %q", provider)
	}
	if _, exists := p.Models[id]; !exists {
		return fmt.Errorf("config: unknown model %q in provider %q", id, provider)
	}
	if prov, mod, _, err := ParseModelRef(c.DefaultModel); err == nil && prov == provider && mod == id {
		return fmt.Errorf("config: cannot remove model %q: it is the default model", provider+"/"+id)
	}
	if strings.TrimSpace(c.Provider) == provider && strings.TrimSpace(c.Model) == id {
		return fmt.Errorf("config: cannot remove model %q: it is the default model", provider+"/"+id)
	}
	delete(p.Models, id)
	c.Providers[provider] = p
	return nil
}

// SetDefaultModel sets default-model (provider/model[:thinking], last,
// default or auto) and keeps legacy provider/model fields as the explicit
// default reference.
func (c *Config) SetDefaultModel(ref string) error {
	if special, ok := NormalizeDefaultModelSpecial(ref); ok {
		if prov, mod, _, err := ParseModelRef(c.DefaultModel); err == nil {
			c.Provider = prov
			c.Model = mod
		}
		if strings.TrimSpace(c.Provider) == "" || strings.TrimSpace(c.Model) == "" {
			c.Provider = llm.DefaultOpenCodeGoProvider
			c.Model = llm.DefaultOpenCodeGoModel
		}
		c.DefaultModel = special
		return nil
	}
	prov, mod, thinking, err := ParseModelRef(ref)
	if err != nil {
		return fmt.Errorf("config: invalid model reference %q (want provider/model[:thinking], last, default, or auto)", strings.TrimSpace(ref))
	}
	normalized := prov + "/" + mod
	if thinking != "" {
		normalized += ":" + thinking
	}
	r, err := c.Resolve(normalized)
	if err != nil {
		return err
	}
	c.DefaultModel = r.Ref
	c.Provider = r.Provider
	c.Model = r.Model
	c.LastModel = r.Ref
	return nil
}

// ProviderInfo is a provider listing row.
type ProviderInfo struct {
	Name      string   `json:"name"`
	API       string   `json:"api"`
	BaseURL   string   `json:"base-url,omitempty"`
	AuthRef   string   `json:"auth-ref,omitempty"`
	APIKeyEnv string   `json:"api-key-env,omitempty"`
	Models    []string `json:"models,omitempty"`
}

// ListProviders returns sorted provider rows (including the implicit legacy
// provider when no explicit providers are configured).
func (c Config) ListProviders() []ProviderInfo {
	if len(c.Providers) == 0 && strings.TrimSpace(c.Provider) != "" {
		if api, err := legacyAPI(c.Provider); err == nil {
			base := c.BaseURL
			if base == "" {
				base = llm.DefaultBaseURL(api)
			}
			models := []string{}
			if strings.TrimSpace(c.Model) != "" {
				models = append(models, c.Model)
			}
			authRef := ""
			apiKeyEnv := ""
			if c.Provider == llm.DefaultOpenCodeGoProvider {
				apiKeyEnv = "OPENCODE_API_KEY"
			}
			return []ProviderInfo{{
				Name:      c.Provider,
				API:       api,
				BaseURL:   base,
				AuthRef:   authRef,
				APIKeyEnv: apiKeyEnv,
				Models:    models,
			}}
		}
	}
	names := make([]string, 0, len(c.Providers))
	for name := range c.Providers {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]ProviderInfo, 0, len(names))
	for _, name := range names {
		p := c.Providers[name]
		api, _ := llm.NormalizeAPI(p.API)
		base := p.BaseURL
		if base == "" {
			base = llm.DefaultBaseURL(api)
		}
		models := make([]string, 0, len(p.Models))
		for id := range p.Models {
			models = append(models, id)
		}
		sort.Strings(models)
		out = append(out, ProviderInfo{
			Name:      name,
			API:       api,
			BaseURL:   base,
			AuthRef:   p.AuthRef,
			APIKeyEnv: p.APIKeyEnv,
			Models:    models,
		})
	}
	return out
}

// WizardOptions describes a CLI/TUI wizard update for one provider/model.
type WizardOptions struct {
	Provider        string
	API             string
	BaseURL         string
	AuthRef         string
	APIKeyEnv       string
	Headers         map[string]string
	Model           string
	Name            string
	ModelAPI        string
	ContextWindow   int
	MaxTokens       int
	Thinking        bool
	Tools           bool
	InputCost       float64
	OutputCost      float64
	CacheReadCost   float64
	CacheWriteCost  float64
	Currency        string
	PowerWatts      float64
	EnergyPriceKWh  float64
	EnergyJPerToken float64
	SetDefault      bool
	// DefaultModel optionally overrides default-model (provider/model[:thinking],
	// last, default or auto) when SetDefault is true.
	DefaultModel string
	APIKey       string
}

// Wizard creates or updates a provider and a model, optionally stores the
// credential in auth.yaml/auth.json (never in the config) and selects default-model.
func (s *Service) Wizard(opts WizardOptions) (Config, error) {
	if strings.TrimSpace(opts.Provider) == "" {
		return Config{}, errors.New("config: wizard: provider is required")
	}
	if strings.TrimSpace(opts.Model) == "" {
		return Config{}, errors.New("config: wizard: model is required")
	}
	var updated Config
	_, err := s.Update(func(cfg *Config) error {
		p, exists := cfg.Providers[opts.Provider]
		if !exists {
			api := opts.API
			if strings.TrimSpace(api) == "" {
				api = llm.APIAnthropicMessages
			}
			p = Provider{API: api}
		}
		if strings.TrimSpace(opts.API) != "" {
			api, ok := llm.NormalizeAPI(opts.API)
			if !ok {
				return fmt.Errorf("config: provider %q: unsupported api %q (supported: %s)", opts.Provider, opts.API, strings.Join(llm.SupportedAPIs(), ", "))
			}
			p.API = api
		}
		if opts.BaseURL != "" {
			p.BaseURL = opts.BaseURL
		}
		if opts.AuthRef != "" {
			p.AuthRef = opts.AuthRef
		}
		if opts.APIKeyEnv != "" {
			p.APIKeyEnv = opts.APIKeyEnv
		}
		if len(opts.Headers) > 0 {
			if p.Headers == nil {
				p.Headers = map[string]string{}
			}
			for k, v := range opts.Headers {
				p.Headers[k] = v
			}
		}
		m := Model{}
		if p.Models != nil {
			if existing, ok := p.Models[opts.Model]; ok {
				m = existing
			}
		}
		if opts.Name != "" {
			m.Name = opts.Name
		}
		if opts.ModelAPI != "" {
			m.API = opts.ModelAPI
		}
		if opts.ContextWindow > 0 {
			m.ContextWindow = opts.ContextWindow
		}
		if opts.MaxTokens > 0 {
			m.MaxTokens = opts.MaxTokens
		}
		if opts.Thinking {
			m.Thinking = true
		}
		if opts.Tools {
			m.Tools = true
		}
		if opts.InputCost > 0 {
			m.InputCost = opts.InputCost
		}
		if opts.OutputCost > 0 {
			m.OutputCost = opts.OutputCost
		}
		if opts.CacheReadCost > 0 {
			m.CacheReadCost = opts.CacheReadCost
		}
		if opts.CacheWriteCost > 0 {
			m.CacheWriteCost = opts.CacheWriteCost
		}
		if strings.TrimSpace(opts.Currency) != "" {
			m.Currency = strings.ToUpper(strings.TrimSpace(opts.Currency))
		}
		if opts.PowerWatts > 0 {
			m.PowerWatts = opts.PowerWatts
		}
		if opts.EnergyPriceKWh > 0 {
			m.EnergyPriceKWh = opts.EnergyPriceKWh
		}
		if opts.EnergyJPerToken > 0 {
			m.EnergyJPerToken = opts.EnergyJPerToken
		}
		if p.Models == nil {
			p.Models = map[string]Model{}
		}
		p.Models[opts.Model] = m
		if exists {
			if err := cfg.UpdateProvider(opts.Provider, p); err != nil {
				return err
			}
		} else {
			if err := cfg.AddProvider(opts.Provider, p); err != nil {
				return err
			}
		}
		if opts.SetDefault || cfg.DefaultModel == "" {
			ref := opts.Provider + "/" + opts.Model
			if strings.TrimSpace(opts.DefaultModel) != "" {
				ref = strings.TrimSpace(opts.DefaultModel)
				if _, special := NormalizeDefaultModelSpecial(ref); special {
					cfg.DefaultModel = opts.Provider + "/" + opts.Model
				}
			}
			if err := cfg.SetDefaultModel(ref); err != nil {
				return err
			}
		}
		updated = *cfg
		return nil
	})
	if err != nil {
		return Config{}, err
	}
	if strings.TrimSpace(opts.APIKey) != "" {
		authName := opts.AuthRef
		if authName == "" {
			authName = opts.Provider
		}
		dir := s.Dir
		if strings.TrimSpace(dir) == "" {
			dir = DefaultDir()
		}
		if err := SaveAPIKey(dir, authName, opts.APIKey); err != nil {
			return updated, err
		}
	}
	return updated, nil
}

// EOF: "service.go"
