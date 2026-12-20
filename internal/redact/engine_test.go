// File: "engine_test.go"

package redact

import (
	"strings"
	"testing"
)

func validINN10() string {
	// Find a valid 10-digit INN for tests using the checksum function itself.
	base := []int{7, 7, 0, 7, 0, 8, 3, 8, 9}
	c := []int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
	sum := 0
	for i := 0; i < 9; i++ {
		sum += base[i] * c[i]
	}
	base = append(base, sum%11%10)
	var b strings.Builder
	for _, d := range base {
		b.WriteByte(byte('0' + d))
	}
	return b.String()
}

func Test_DefaultMaskingRoundTripAndEntities(t *testing.T) {
	e := NewDefault()
	inn := validINN10()
	input := strings.Join([]string{
		"secret=sk-ant-abcdefghijklmnop1234567890",
		"email: alice@example.com",
		"url: https://example.com/path?token=abc",
		"path: /home/alice/project/internal/main.go",
		"FIO: Иванов Иван Иванович",
		"snils: 123-456-789 01",
		"inn: " + inn,
	}, "\n")
	masked := e.Mask(input)
	for _, raw := range []string{"sk-ant-abcdefghijklmnop1234567890", "alice@example.com", "https://example.com/path?token=abc", "/home/alice/project/internal/main.go", "Иванов Иван Иванович", "123-456-789 01", inn} {
		if strings.Contains(masked, raw) {
			t.Errorf("masked text still contains raw %q:\n%s", raw, masked)
		}
	}
	if !strings.Contains(masked, "__WE_") {
		t.Errorf("masked text has no placeholders:\n%s", masked)
	}
	if got := e.Unmask(masked); got != input {
		t.Errorf("Unmask(Mask(x)) != x:\n got: %q\nwant: %q", got, input)
	}
	// Same value maps to the same token across calls.
	tok1 := e.Mask("alice@example.com")
	tok2 := e.Mask("repeat alice@example.com again")
	if !strings.Contains(tok2, tok1) {
		t.Errorf("same value got different tokens: %q vs %q", tok1, tok2)
	}
	// Entities listing exposes types/tokens but no raw values.
	ents := e.Entities()
	if len(ents) == 0 {
		t.Errorf("Entities() is empty")
	}
	for _, ent := range ents {
		if strings.Contains(ent.Token, "alice") || strings.Contains(ent.Token, "sk-ant") {
			t.Errorf("entity token leaks raw value: %+v", ent)
		}
	}
}

func Test_OptionsAllowlistTagsDisabled(t *testing.T) {
	e := New(Options{
		Enabled:   true,
		Allowlist: []string{"keep@example.com"},
		Tags:      map[string]string{"project-codename": "CUSTOM"},
	})
	out := e.Mask("mail keep@example.com and codename project-codename")
	if !strings.Contains(out, "keep@example.com") {
		t.Errorf("allowlisted value was masked: %q", out)
	}
	if strings.Contains(out, "project-codename") || !strings.Contains(out, "CUSTOM") {
		t.Errorf("custom tag not masked: %q", out)
	}
	if got := e.Unmask(out); got != "mail keep@example.com and codename project-codename" {
		t.Errorf("custom unmask = %q", got)
	}
	off := New(Options{Enabled: false})
	if off.Mask("alice@example.com") != "alice@example.com" {
		t.Errorf("disabled engine masked text")
	}
	off.SetEnabled(true)
	if !strings.Contains(off.Mask("alice@example.com"), "__WE_") {
		t.Errorf("SetEnabled(true) did not mask")
	}
}

func Test_NoMaskForInvalidINNAndNoCollision(t *testing.T) {
	e := NewDefault()
	if got := e.Mask("order 1234567890 maybe"); got != "order 1234567890 maybe" {
		t.Errorf("invalid INN was masked: %q", got)
	}
	// Existing placeholder text should not be remasked into nested tokens.
	first := e.Mask("alice@example.com")
	second := e.Mask(first)
	if second != first {
		t.Errorf("placeholder was re-masked: %q -> %q", first, second)
	}
	if got := e.Unmask(second); got != "alice@example.com" {
		t.Errorf("unmask placeholder = %q", got)
	}
}

func TestStreamDecoderSplitTokens(t *testing.T) {
	e := NewDefault()
	original := "contact alice@example.com at /home/alice/project and token sk-abcdefghijklmnopqrstuvwx"
	masked := e.Mask(original)
	if masked == original || !strings.Contains(masked, "__WE_") {
		t.Fatalf("masked = %q", masked)
	}
	dec := e.StreamDecoder()
	var out strings.Builder
	for _, r := range masked {
		out.WriteString(dec.Write(string(r)))
	}
	out.WriteString(dec.Flush())
	if out.String() != original {
		t.Fatalf("decoded = %q, want %q", out.String(), original)
	}
	// Sparse chunks with longer text around markers.
	dec = e.StreamDecoder()
	parts := []string{"prefix ", masked[0 : len(masked)/2], masked[len(masked)/2:], " suffix"}
	out.Reset()
	for _, p := range parts {
		out.WriteString(dec.Write(p))
	}
	out.WriteString(dec.Flush())
	if out.String() != "prefix "+original+" suffix" {
		t.Fatalf("split decoded = %q", out.String())
	}
}

// EOF: "engine_test.go"
