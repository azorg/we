// File: "setup.go"

package config

import (
	"fmt"
	"strings"

	"github.com/azorg/we/internal/llm"
)

// SetupIssue describes missing provider/model/credential setup in zero-config.
type SetupIssue struct {
	// Kind is "models", "model", or "credential".
	Kind string

	// Reason is a short human-readable explanation without secrets.
	Reason string

	// Ref is the resolved model reference, when available.
	Ref string

	// Provider is the provider name, when available.
	Provider string

	// Env is the credential env variable name, when available.
	Env string
}

// MissingSetup reports whether the effective configuration cannot run a
// model request because providers/models or a required credential are absent.
func MissingSetup(cfg Config, agentDir string) *SetupIssue {
	models := cfg.ListModels()
	if len(models) == 0 {
		// A runtime-only pseudo-model (for example we/minillm) is not listed
		// in ListModels but still satisfies model setup.
		if r, err := cfg.Resolve(""); err != nil || !cfg.IsRuntimeProvider(r.Provider) {
			return &SetupIssue{Kind: "models", Reason: "no providers or models configured"}
		}
	}
	resolved, err := cfg.Resolve("")
	if err != nil {
		return &SetupIssue{Kind: "model", Reason: err.Error()}
	}
	key, err := ResolveAPIKey(resolved, agentDir)
	if err != nil {
		return &SetupIssue{Kind: "credential", Reason: "resolve credentials: " + err.Error(), Ref: resolved.Ref, Provider: resolved.Provider, Env: resolved.APIKeyEnv}
	}
	if strings.TrimSpace(key) == "" && llm.APIRequiresKey(resolved.API) {
		env := strings.TrimSpace(resolved.APIKeyEnv)
		if env == "" {
			env = "the provider API key env"
		}
		return &SetupIssue{
			Kind:     "credential",
			Reason:   fmt.Sprintf("missing API key for %s (set %s)", resolved.Ref, env),
			Ref:      resolved.Ref,
			Provider: resolved.Provider,
			Env:      env,
		}
	}
	return nil
}

// EOF: "setup.go"
