// File: "redaction_options.go"

package tui

import (
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/redact"
)

func redactionOptionsFromConfig(cfg config.Config) redact.Options {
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
	opts := redactionOptionsFromConfig(cfg)
	opts.Workspace = workDir
	opts.Policy = redact.NormalizePolicy(config.EffectiveRedactionPolicy(cfg, config.DefaultDir(), workDir))
	return opts
}

// EOF: "redaction_options.go"
