// File: "redaction_options.go"

package cmd

import (
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/redact"
	redactcfg "github.com/azorg/we/redact/config"
)

// redactionOptions builds redaction engine options from configuration,
// including effective inline marker settings and replacement style.
func redactionOptions(cfg config.Config) redact.Options {
	return redactcfg.Options(cfg)
}

func redactionOptionsForWorkspace(cfg config.Config, workDir string) redact.Options {
	return redactcfg.OptionsForWorkspace(cfg, workDir)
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
