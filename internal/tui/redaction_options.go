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
	}
}

// EOF: "redaction_options.go"
