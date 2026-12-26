// File: "asis_test.go"

package redact

import (
	"strings"
	"testing"
)

func Test_AsIsMarkerSkipsRedaction(t *testing.T) {
	e := NewDefault()
	in := "mail #as-is[alice@example.com] and bob@example.com"
	out := e.Mask(in)
	if strings.Contains(out, "#as-is[") {
		t.Fatalf("as-is markers were not stripped: %q", out)
	}
	if !strings.Contains(out, "mail alice@example.com and ") {
		t.Errorf("as-is content was not passed literally: %q", out)
	}
	if strings.Contains(out, "bob@example.com") {
		t.Errorf("automatic detector did not mask outside value: %q", out)
	}
	if strings.Count(out, "alice@example.com") != 1 {
		t.Errorf("as-is email count = %d, want 1: %q", strings.Count(out, "alice@example.com"), out)
	}
	if got := e.Unmask(out); got != "mail alice@example.com and bob@example.com" {
		t.Errorf("Unmask(Mask(x)) = %q", got)
	}
	if provider := e.MaskForProvider(in); !strings.Contains(provider, "alice@example.com") || strings.Contains(provider, "bob@example.com") || strings.Contains(provider, "#as-is[") {
		t.Errorf("MaskForProvider as-is output = %q", provider)
	}
	if entities := e.Entities(); len(entities) != 1 || entities[0].Type != "EMAIL" || strings.Contains(entities[0].Token, "alice@example.com") {
		t.Errorf("as-is content leaked into entities: %+v", entities)
	}
}

func Test_AsIsMarkerSkipsTagsAndHideMarkers(t *testing.T) {
	e := New(Options{
		Enabled: true,
		Tags:    map[string]string{"custom-tag": "CUSTOM"},
	})
	inner := "my-login custom-tag alice@example.com sk-ant-abcdefghixklmnop1234567890"
	hide := DefaultMarkerPrefix + "my-login" + DefaultMarkerClose
	in := hide + " asis #as-is[" + inner + "] tail custom-tag bob@example.com"
	out := e.MaskForProvider(in)
	if strings.Contains(out, "#as-is[") {
		t.Errorf("as-is marker was not stripped: %q", out)
	}
	if !strings.Contains(out, "asis "+inner+" tail ") {
		t.Errorf("as-is content was not kept literally: %q", out)
	}
	for _, raw := range []string{"alice@example.com", "sk-ant-abcdefghixklmnop1234567890", "my-login", "custom-tag"} {
		if got := strings.Count(out, raw); got != 1 {
			t.Errorf("%q count = %d, want 1 (only as-is copy): %q", raw, got, out)
		}
	}
	if strings.Contains(out, DefaultMarkerPrefix) || strings.HasPrefix(out, "hide my-login ") {
		t.Errorf("hide marker was not masked: %q", out)
	}
	if strings.Contains(out, "tail custom-tag") {
		t.Errorf("tag outside as-is was not masked: %q", out)
	}
	if strings.Contains(out, "bob@example.com") {
		t.Errorf("automatic detector outside as-is was not applied: %q", out)
	}
}

func Test_AsIsMarkerEscapingAndEdges(t *testing.T) {
	e := NewDefault()
	out := e.MaskForProvider(`#as-is[close \] and slash \\ ok] tail`)
	if out != `close ] and slash \ ok tail` {
		t.Errorf("as-is content escapes = %q", out)
	}
	escaped := e.MaskForProvider(`\#as-is[alice@example.com]`)
	if !strings.HasPrefix(escaped, "#as-is[") || !strings.HasSuffix(escaped, "]") {
		t.Errorf("escaped as-is marker was not literal: %q", escaped)
	}
	if strings.Contains(escaped, "alice@example.com") {
		t.Errorf("escaped as-is marker disabled auto-detectors: %q", escaped)
	}
	if plain := e.MaskForProvider(`\#as-is[plain]`); plain != `#as-is[plain]` {
		t.Errorf("escaped plain as-is marker = %q", plain)
	}
	unclosed := e.MaskForProvider(`#as-is[alice@example.com`)
	if !strings.HasPrefix(unclosed, "#as-is[") || strings.Contains(unclosed, "alice@example.com") {
		t.Errorf("unclosed as-is marker must remain literal and auto-detected: %q", unclosed)
	}
	if empty := e.MaskForProvider(`#as-is[]`); empty != `#as-is[]` {
		t.Errorf("empty as-is marker = %q", empty)
	}
}

func Test_AsIsMarkerConfigAndDisabled(t *testing.T) {
	disabled := New(Options{Enabled: true, Markers: &Markers{Enabled: false}})
	out := disabled.MaskForProvider("#as-is[alice@example.com]")
	if !strings.HasPrefix(out, "#as-is[") || !strings.HasSuffix(out, "]") {
		t.Errorf("disabled markers must keep as-is literal: %q", out)
	}
	if strings.Contains(out, "alice@example.com") {
		t.Errorf("disabled markers must still auto-detect content: %q", out)
	}
	custom := New(Options{Enabled: true, Markers: &Markers{Enabled: true, Prefix: "#mask[", Close: ")", Escape: "~"}})
	if out := custom.MaskForProvider("#as-is[alice@example.com)"); out != "alice@example.com" {
		t.Errorf("custom close as-is output = %q", out)
	}
	escaped := custom.MaskForProvider("~#as-is[alice@example.com)")
	if !strings.HasPrefix(escaped, "#as-is[") || !strings.HasSuffix(escaped, ")") || strings.Contains(escaped, "alice@example.com") {
		t.Errorf("custom escape as-is output = %q", escaped)
	}
}

func Test_AsIsMarkerTwoStageScanAndFinalize(t *testing.T) {
	e := NewDefault()
	prepared := e.MaskExplicitForScan("mail #as-is[alice@example.com] and bob@example.com")
	if strings.Contains(prepared, "alice@example.com") || strings.Contains(prepared, "#as-is[") {
		t.Fatalf("MaskExplicitForScan did not hide as-is content: %q", prepared)
	}
	cands := e.ScanCandidates(prepared)
	if len(cands) != 1 || cands[0].Value != "bob@example.com" {
		t.Fatalf("ScanCandidates found as-is or missed outside value: %+v", cands)
	}
	if got := e.FinalizeAsIs(prepared); !strings.HasPrefix(got, "mail alice@example.com and bob@example.com") {
		t.Errorf("FinalizeAsIs restored = %q", got)
	}

	prepared2 := e.MaskExplicitForScan("mail #as-is[alice@example.com] and bob@example.com")
	got := e.MaskCandidates(prepared2)
	if !strings.HasPrefix(got, "mail alice@example.com and ") || strings.Contains(got, "bob@example.com") {
		t.Errorf("MaskCandidates as-is output = %q", got)
	}
}

func Test_AsIsMarkerCustomPrefix(t *testing.T) {
	e := New(Options{Enabled: true, Markers: &Markers{
		Enabled:    true,
		Prefix:     "#mask[",
		AsIsPrefix: "#keep[",
		Close:      ")",
		Escape:     "~",
	}})
	out := e.MaskForProvider("keep #keep[alice@example.com) and hide bob@example.com")
	if !strings.Contains(out, "keep alice@example.com and hide ") {
		t.Errorf("custom as-is prefix did not keep literal content: %q", out)
	}
	if strings.Contains(out, "#keep[") || strings.Contains(out, "bob@example.com") {
		t.Errorf("custom as-is marker was not stripped or outside value leaked: %q", out)
	}
	// The default prefix is not special once a custom exemption prefix is set.
	legacy := e.MaskForProvider("#as-is[alice@example.com)")
	if strings.Contains(legacy, "alice@example.com") {
		t.Errorf("default as-is prefix bypassed masking after customization: %q", legacy)
	}
	escaped := e.MaskForProvider("~#keep[alice@example.com)")
	if !strings.Contains(escaped, "#keep[") || strings.Contains(escaped, "alice@example.com") {
		t.Errorf("escaped custom as-is marker must stay literal and auto-detect content: %q", escaped)
	}
}

// EOF: "asis_test.go"
