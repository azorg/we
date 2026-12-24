// File: "redactcfg.go"

package redactcfg

import (
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/redact"
)

// Options builds redaction engine options from configuration, including
// effective inline marker settings and replacement style. The helper is shared
// by we and redact so their masking behavior cannot diverge.
func Options(cfg config.Config) redact.Options {
	markersEnabled, prefix, asIsPrefix, closeSeq, escape := cfg.Redaction.EffectiveRedactionMarkers()
	useEmbedded, libraries := config.EffectiveRedactionLibraries(cfg, cfg.EffectiveAgentDir())
	return redact.Options{
		Enabled:         true,
		Entities:        cfg.Redaction.Entities,
		Allowlist:       cfg.Redaction.Allowlist,
		Tags:            cfg.Redaction.Tags,
		Markers:         &redact.Markers{Enabled: markersEnabled, Prefix: prefix, AsIsPrefix: asIsPrefix, Close: closeSeq, Escape: escape},
		Style:           cfg.Redaction.Style,
		Policy:          redact.NormalizePolicy(cfg.Redaction.EffectivePolicy()),
		Libraries:       libraries,
		DisableEmbedded: !useEmbedded,
		Dictionaries:    cfg.Redaction.Dictionaries,
		SurrogateGuard:  cfg.Redaction.SurrogateGuard,
	}
}

// OptionsForWorkspace builds engine options for workDir, including the
// effective per-workspace redaction policy.
func OptionsForWorkspace(cfg config.Config, workDir string) redact.Options {
	opts := Options(cfg)
	opts.Workspace = workDir
	opts.Policy = redact.NormalizePolicy(config.EffectiveRedactionPolicy(cfg, cfg.EffectiveAgentDir(), workDir))
	return opts
}

// EOF: "redactcfg.go"
