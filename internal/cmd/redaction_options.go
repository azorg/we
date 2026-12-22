// File: "redaction_options.go"

package cmd

import (
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/redact"
)

// redactionOptions builds redaction engine options from configuration,
// including effective inline marker settings and replacement style.
func redactionOptions(cfg config.Config) redact.Options {
	markersEnabled, prefix, closeSeq, escape := cfg.Redaction.EffectiveRedactionMarkers()
	useEmbedded, libraries := config.EffectiveRedactionLibraries(cfg, cfg.EffectiveAgentDir())
	return redact.Options{
		Enabled:   true,
		Entities:  cfg.Redaction.Entities,
		Allowlist: cfg.Redaction.Allowlist,
		Tags:      cfg.Redaction.Tags,
		Markers:   &redact.Markers{Enabled: markersEnabled, Prefix: prefix, Close: closeSeq, Escape: escape},
		Style:     cfg.Redaction.Style,
		Policy:    redact.NormalizePolicy(cfg.Redaction.EffectivePolicy()),

		Libraries:       libraries,
		DisableEmbedded: !useEmbedded,
		Dictionaries:    cfg.Redaction.Dictionaries,
		SurrogateGuard:  cfg.Redaction.SurrogateGuard,
	}
}

func redactionOptionsForWorkspace(cfg config.Config, workDir string) redact.Options {
	opts := redactionOptions(cfg)
	opts.Workspace = workDir
	opts.Policy = redact.NormalizePolicy(config.EffectiveRedactionPolicy(cfg, cfg.EffectiveAgentDir(), workDir))
	return opts
}

func redactionPolicyUpdate(workDir string) func(core.RedactionScope, redact.Policy) error {
	return func(scope core.RedactionScope, policy redact.Policy) error {
		switch scope {
		case core.RedactionScopeProject:
			return config.SetProjectRedactionPolicy(loadDefaultConfig().EffectiveAgentDir(), workDir, string(policy))
		case core.RedactionScopeGlobal:
			svc := newConfigService("", false)
			_, err := svc.Update(func(c *config.Config) error {
				c.Redaction.Policy = string(policy)
				return nil
			})
			return err
		default:
			return nil
		}
	}
}

// EOF: "redaction_options.go"
