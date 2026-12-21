// File: "redaction_options.go"

package cmd

import (
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/redact"
)

// redactionOptions builds redaction engine options from configuration,
// including effective inline marker settings and replacement style.
func redactionOptions(cfg config.Config) redact.Options {
	markersEnabled, prefix, closeSeq, escape := cfg.Redaction.EffectiveRedactionMarkers()
	return redact.Options{
		Enabled:   !cfg.Redaction.Disable,
		Entities:  cfg.Redaction.Entities,
		Allowlist: cfg.Redaction.Allowlist,
		Tags:      cfg.Redaction.Tags,
		Markers:   &redact.Markers{Enabled: markersEnabled, Prefix: prefix, Close: closeSeq, Escape: escape},
		Style:     cfg.Redaction.Style,
		Policy:    redact.NormalizePolicy(cfg.Redaction.EffectivePolicy()),
	}
}

func redactionOptionsForWorkspace(cfg config.Config, workDir string) redact.Options {
	opts := redactionOptions(cfg)
	opts.Workspace = workDir
	opts.Policy = redact.NormalizePolicy(config.EffectiveRedactionPolicy(cfg, config.DefaultDir(), workDir))
	return opts
}

func redactionPolicyUpdate(workDir string) func(core.RedactionScope, redact.Policy) error {
	return func(scope core.RedactionScope, policy redact.Policy) error {
		switch scope {
		case core.RedactionScopeProject:
			return config.SetProjectRedactionPolicy(config.DefaultDir(), workDir, string(policy))
		case core.RedactionScopeGlobal:
			svc := newConfigService("", false)
			_, err := svc.Update(func(c *config.Config) error {
				c.Redaction.Policy = string(policy)
				if policy != redact.PolicySend {
					c.Redaction.Disable = false
				}
				return nil
			})
			return err
		default:
			return nil
		}
	}
}

// EOF: "redaction_options.go"
