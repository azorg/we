// File: "redaction_options.go"

package cmd

import (
	"github.com/azorg/we/internal/config"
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
	}
}

// EOF: "redaction_options.go"
