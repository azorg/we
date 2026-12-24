// File: "redaction_options.go"

package tui

import (
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/redact"
)

func redactionOptionsFromConfig(cfg config.Config) redact.Options {
	markersEnabled, prefix, asIsPrefix, closeSeq, escape := cfg.Redaction.EffectiveRedactionMarkers()
	useEmbedded, libraries := config.EffectiveRedactionLibraries(cfg, cfg.EffectiveAgentDir())
	return redact.Options{
		Enabled:   true,
		Entities:  cfg.Redaction.Entities,
		Allowlist: cfg.Redaction.Allowlist,
		Tags:      cfg.Redaction.Tags,
		Markers:   &redact.Markers{Enabled: markersEnabled, Prefix: prefix, AsIsPrefix: asIsPrefix, Close: closeSeq, Escape: escape},
		Style:     cfg.Redaction.Style,
		Policy:    redact.NormalizePolicy(cfg.Redaction.EffectivePolicy()),

		Libraries:       libraries,
		DisableEmbedded: !useEmbedded,
		Dictionaries:    cfg.Redaction.Dictionaries,
		SurrogateGuard:  cfg.Redaction.SurrogateGuard,
	}
}

func redactionOptionsForWorkspace(cfg config.Config, workDir string) redact.Options {
	opts := redactionOptionsFromConfig(cfg)
	opts.Workspace = workDir
	opts.Policy = redact.NormalizePolicy(config.EffectiveRedactionPolicy(cfg, cfg.EffectiveAgentDir(), workDir))
	return opts
}

// EOF: "redaction_options.go"
