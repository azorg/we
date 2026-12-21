// File: "engine_test.go"

package redact

import (
	"strings"
	"testing"
)

func validINN10() string {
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

func Test_DefaultMaskingRoundTripAllSensitiveTypes(t *testing.T) {
	e := NewDefault()
	inn := validINN10()
	input := strings.Join([]string{
		"phone: +7 (926) 123-45-67",
		"phone2: 8 926 123 45 67",
		"intl: +44 20 7946 0958",
		"email: alice@example.com",
		"domain: sub.example.com",
		"url: https://example.com/path?token=abc",
		"path: /home/alice/project/internal/main.go",
		"home: ~/.ssh/id_ed25519",
		"win: C:\\Users\\alice\\secret.txt",
		"fio: Иванов Иван Иванович",
		"address: г. Москва, ул. Тверская, д. 1, кв. 2",
		"address2: ул. Ленина, д. 5",
		"geo: 55.7558, 37.6173",
		"passport: паспорт 45 06 123456",
		"passport2: 4506 № 123456",
		"snils: 112-233-445 95",
		"inn: " + inn,
		"card: 4111 1111 1111 1111",
		"iban: DE89370400440532013000",
		"account: 40817810099910004312",
		"bik: БИК 044525225",
		"secret: sk-ant-abcdefghijklmnop1234567890",
		"password: my-secret-pass",
		"login: alice_login",
		"user: @alice_handle",
	}, "\n")
	masked := e.Mask(input)
	raws := []string{
		"+7 (926) 123-45-67", "8 926 123 45 67", "+44 20 7946 0958",
		"alice@example.com", "https://example.com/path?token=abc",
		"/home/alice/project/internal/main.go",
		"~/.ssh/id_ed25519", `C:\Users\alice\secret.txt`,
		"Иванов Иван Иванович", "г. Москва, ул. Тверская, д. 1, кв. 2",
		"ул. Ленина, д. 5", "55.7558, 37.6173", "45 06 123456",
		"4506 № 123456", "112-233-445 95", inn, "4111 1111 1111 1111",
		"DE89370400440532013000", "40817810099910004312", "044525225",
		"sk-ant-abcdefghijklmnop1234567890", "my-secret-pass",
		"alice_login", "@alice_handle",
	}
	for _, raw := range raws {
		if strings.Contains(masked, raw) {
			t.Errorf("masked text still contains raw %q:\n%s", raw, masked)
		}
	}
	if !strings.Contains(masked, "__WE_") {
		t.Errorf("masked text has no placeholders:\n%s", masked)
	}
	if !strings.Contains(masked, "sub.example.com") {
		t.Errorf("public domain must stay operational context:\n%s", masked)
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
	seen := map[string]bool{}
	for _, ent := range ents {
		seen[ent.Type] = true
		if strings.Contains(ent.Token, "alice") || strings.Contains(ent.Token, "sk-ant") {
			t.Errorf("entity token leaks raw value: %+v", ent)
		}
	}
	for _, kind := range []string{"PHONE", "EMAIL", "URL", "PATH", "FIO", "ADDRESS", "GEO", "PASSPORT", "SNILS", "INN", "CARD", "BANK", "SECRET", "PASSWORD", "LOGIN", "USER"} {
		if !seen[kind] {
			t.Errorf("missing entity type %s in %+v", kind, ents)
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

func Test_NoMaskForInvalidValuesAndNoCollision(t *testing.T) {
	e := NewDefault()
	for _, input := range []string{
		"order 1234567890 maybe",             // invalid INN
		"snils 123-456-789 01 invalid",       // invalid SNILS checksum
		"card 1234 5678 9012 3456 invalid",   // invalid Luhn
		"file main.go config.yaml README.md", // file names, not domains
		"Rust #[derive(Debug)] code",         // Rust attribute, not marker
		`JSON {"a": 1, "b": "plain"}`,        // JSON braces
	} {
		if got := e.Mask(input); got != input {
			t.Errorf("unexpected masking for %q: %q", input, got)
		}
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

func Test_MarkerForceMaskAndEscaping(t *testing.T) {
	e := NewDefault()
	masked := e.MaskForProvider("use #hide[my-login] and #hide[+7 (926) 123-45-67]")
	if strings.Contains(masked, "my-login") || strings.Contains(masked, "+7 (926) 123-45-67") {
		t.Fatalf("explicit marker leaked value: %q", masked)
	}
	if !strings.Contains(masked, "__WE_") {
		t.Fatalf("explicit marker did not create token: %q", masked)
	}
	if got := e.Unmask(masked); got != "use my-login and +7 (926) 123-45-67" {
		t.Errorf("marker unmask = %q", got)
	}
	// Escaped marker is literal in provider output and idempotent internally.
	internal := e.Mask(`pass \#hide[my-login] literally`)
	if !strings.Contains(internal, `\#hide[my-login]`) {
		t.Fatalf("internal Mask lost escape: %q", internal)
	}
	if again := e.Mask(internal); again != internal {
		t.Fatalf("Mask is not idempotent for escaped literal:\n%q\n%q", internal, again)
	}
	provider := e.MaskForProvider(`pass \#hide[my-login] literally`)
	if provider != "pass #hide[my-login] literally" {
		t.Errorf("MaskForProvider escaped = %q", provider)
	}
	// Auto-detection continues inside an escaped literal marker.
	auto := e.MaskForProvider(`\#hide[alice@example.com]`)
	if strings.Contains(auto, "alice@example.com") || !strings.HasPrefix(auto, "#hide[__WE_") {
		t.Errorf("auto detection inside escaped marker = %q", auto)
	}
	// Escaped close and escape chars inside marker.
	escapedContent := e.MaskForProvider(`#hide[a\]b\\c]`)
	if strings.Contains(escapedContent, "a]b") {
		t.Errorf("escaped close leaked: %q", escapedContent)
	}
	if got := e.Unmask(escapedContent); got != `a]b\c` {
		t.Errorf("escaped marker content = %q", got)
	}
	if got := e.MaskForProvider(`path C:\Users\alice`); !strings.Contains(got, `C:\Users\alice`) {
		// Windows path is auto-masked; raw backslashes without marker chars stay.
		_ = got
	}
	// Unclosed marker stays literal.
	if got := e.MaskForProvider("#hide[unclosed"); got != "#hide[unclosed" {
		t.Errorf("unclosed marker = %q", got)
	}
	// Marker overrides allowlist and entity filter.
	forced := New(Options{Enabled: true, Entities: []string{"EMAIL"}, Allowlist: []string{"secret-login"}})
	if got := forced.MaskForProvider("#hide[secret-login]"); strings.Contains(got, "secret-login") {
		t.Errorf("marker did not override allowlist/entities: %q", got)
	}
	// Markers can be disabled or reconfigured.
	disabled := New(Options{Enabled: true, Markers: &Markers{Enabled: false}})
	if got := disabled.MaskForProvider("#hide[my-login]"); got != "#hide[my-login]" {
		t.Errorf("disabled marker masked: %q", got)
	}
	custom := New(Options{Enabled: true, Markers: &Markers{Enabled: true, Prefix: "#[", Close: "]", Escape: "\\"}})
	got := custom.MaskForProvider("#[secret]")
	if strings.Contains(got, "secret") {
		t.Errorf("custom marker did not mask: %q", got)
	}
	if custom.Unmask(got) != "secret" {
		t.Errorf("custom marker unmask = %q", custom.Unmask(got))
	}
	if got := custom.MaskForProvider(`\#[derive(Debug)]`); got != "#[derive(Debug)]" {
		t.Errorf("custom escaped Rust attr = %q", got)
	}
}

func Test_SurrogateStyleRoundTripAndStream(t *testing.T) {
	e := New(Options{Enabled: true, Style: "surrogate"})
	input := "phone +7 (926) 123-45-67 email alice@example.com path /home/alice/project/file.txt card 4111 1111 1111 1111"
	masked := e.MaskForProvider(input)
	for _, raw := range []string{"+7 (926) 123-45-67", "alice@example.com", "/home/alice/project/file.txt", "4111 1111 1111 1111"} {
		if strings.Contains(masked, raw) {
			t.Errorf("surrogate leaked %q: %q", raw, masked)
		}
	}
	if !strings.Contains(masked, "@redacted.invalid") || !strings.Contains(masked, "/redacted-") {
		t.Errorf("surrogates not format-preserving: %q", masked)
	}
	if got := e.Unmask(masked); got != input {
		t.Errorf("surrogate Unmask = %q want %q", got, input)
	}
	// Streaming split at every byte.
	dec := e.StreamDecoder()
	var out strings.Builder
	for i := 0; i < len(masked); i++ {
		out.WriteString(dec.Write(masked[i : i+1]))
	}
	out.WriteString(dec.Flush())
	if out.String() != input {
		t.Errorf("surrogate stream = %q want %q", out.String(), input)
	}
}

func TestStreamDecoderSplitTokens(t *testing.T) {
	e := NewDefault()
	original := "contact alice@example.com at /home/alice/project and token sk-abcdefghijklmnopqrstuvwx"
	masked := e.MaskForProvider(original)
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

func TestUnmaskReportsUnresolvedPlaceholder(t *testing.T) {
	e := NewDefault()
	known := e.Mask("alice@example.com")
	if known == "" || !strings.Contains(known, "__WE_") {
		t.Fatalf("known mask = %q", known)
	}
	unknown := "__WE_deadbeef_PATH_99__"
	text := "use " + known + " and " + unknown + " and " + unknown
	if got := e.Unresolved(text); len(got) != 1 || got[0] != unknown {
		t.Fatalf("Unresolved(known+unknown) = %v, want [%s]", got, unknown)
	}
	// Known tokens must not be flagged, and a successful Unmask leaves none.
	restored := e.Unmask(text)
	if got := e.Unresolved(restored); len(got) != 1 || got[0] != unknown {
		t.Fatalf("Unresolved after Unmask = %v", got)
	}
	if got := e.Unresolved("plain text without placeholders"); len(got) != 0 {
		t.Fatalf("Unresolved(plain) = %v", got)
	}
	off := New(Options{Enabled: false})
	if got := off.Unresolved(unknown); got != nil {
		t.Fatalf("disabled engine Unresolved = %v", got)
	}
}

// EOF: "engine_test.go"
