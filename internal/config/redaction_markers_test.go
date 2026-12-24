// File: "redaction_markers_test.go"

package config

import (
	"strings"
	"testing"
)

func boolPtr(v bool) *bool { return &v }

func TestRedactionMarkersDefaultsAndValidation(t *testing.T) {
	cfg := Default()
	enabled, prefix, asIsPrefix, closeSeq, escape := cfg.Redaction.EffectiveRedactionMarkers()
	if !enabled || prefix != "#hide[" || asIsPrefix != "#as-is[" || closeSeq != "]" || escape != "\\" {
		t.Fatalf("default markers = enabled=%v prefix=%q as-is-prefix=%q close=%q escape=%q", enabled, prefix, asIsPrefix, closeSeq, escape)
	}
	custom := Default()
	custom.Redaction.Markers = &RedactionMarkersConfig{
		Enabled:    boolPtr(false),
		Prefix:     "#[",
		AsIsPrefix: "#asis[",
		Close:      "]]",
		Escape:     "~",
	}
	custom.Redaction.Style = "surrogate"
	if err := custom.Validate(); err != nil {
		t.Fatalf("custom markers Validate: %v", err)
	}
	enabled, prefix, asIsPrefix, closeSeq, escape = custom.Redaction.EffectiveRedactionMarkers()
	if enabled || prefix != "#[" || asIsPrefix != "#asis[" || closeSeq != "]]" || escape != "~" {
		t.Fatalf("effective custom markers = %v %q %q %q %q", enabled, prefix, asIsPrefix, closeSeq, escape)
	}
	// Prefix/as-is-prefix/close/escape must be distinct and not contain each other.
	for _, bad := range []RedactionMarkersConfig{
		{Prefix: "#[", Close: "#[", Escape: "\\"},
		{Prefix: "#[", Close: "]", Escape: "#"},
		{Prefix: "#[", Close: "]", Escape: "#[]"},
		{Prefix: "#[", AsIsPrefix: "#[", Close: "]", Escape: "\\"},
		{Prefix: "#keep[", AsIsPrefix: "#keep[inner[", Close: "]", Escape: "\\"},
		{Prefix: "#[", AsIsPrefix: "#as-is[", Close: "#as-is[", Escape: "\\"},
	} {
		c := Default()
		m := bad
		c.Redaction.Markers = &m
		if err := c.Validate(); err == nil {
			t.Errorf("invalid markers accepted: %+v", bad)
		}
	}
	badStyle := Default()
	badStyle.Redaction.Style = "fuzzy"
	if err := badStyle.Validate(); err == nil || !strings.Contains(err.Error(), "redaction.style") {
		t.Errorf("invalid redaction.style accepted: %v", err)
	}
}

func TestProjectRedactionCannotOverrideMarkers(t *testing.T) {
	user := Default()
	user.Redaction.Markers = &RedactionMarkersConfig{Enabled: boolPtr(true), Prefix: "#user[", Close: "]", Escape: "\\"}
	user.Redaction.Style = "surrogate"
	proj := RedactionConfig{
		Policy:  "send",
		Markers: &RedactionMarkersConfig{Enabled: boolPtr(false), Prefix: "#proj[", Close: "]", Escape: "\\"},
		Style:   "placeholder",
	}
	got := narrowerRedaction(user.Redaction, proj)
	if got.EffectivePolicy() != RedactionPolicyAsk || got.Markers != user.Redaction.Markers || got.Style != "surrogate" {
		t.Errorf("project overrode markers/style/policy: %+v", got)
	}
}

// EOF: "redaction_markers_test.go"
