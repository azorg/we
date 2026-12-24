// File: "coverage_test.go"

package transform

import (
	"net/netip"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func Test_DefaultRuleMappings(t *testing.T) {
	for _, tc := range []struct {
		entities string
		kind     string
		checksum string
	}{
		{"PATH", KindPath, ""}, {"URL", KindURL, ""}, {"EMAIL", KindEmail, ""},
		{"DOMAIN", KindDomain, ""}, {"UUID", KindUUID, ""}, {"IP", KindIP, ""},
		{"IPV4", KindIPv4, ""}, {"IPV6", KindIPv6, ""}, {"MAC", KindMAC, ""},
		{"SECRET TOKEN", KindSecret, ""}, {"PASSWORD", KindPassword, ""},
		{"PRIVATE_KEY", KindPEM, ""}, {"PHONE", KindPhone, ""}, {"GEO COORD", KindGeo, ""},
		{"ADDRESS", KindAddress, ""}, {"FIO PERSON NAME", KindPerson, ""},
		{"LOGIN USER USERNAME", KindLogin, ""}, {"INN", KindDigits, ChecksumINN},
		{"SNILS", KindDigits, ChecksumSNILS}, {"CARD", KindCard, ""},
		{"BIK", KindBik, ""}, {"IBAN", KindIban, ""}, {"ACCOUNT", KindAccount, ""},
		{"OGRN", KindDigits, ChecksumOGRN}, {"OGRNIP", KindDigits, ChecksumOGRNIP},
		{"BANK", KindBank, ""}, {"UNKNOWN", KindChars, ""},
	} {
		for _, entity := range strings.Fields(tc.entities) {
			want := Rule{Kind: tc.kind, Checksum: tc.checksum}
			if got := DefaultRule(" " + strings.ToLower(entity) + " "); !reflect.DeepEqual(got, want) {
				t.Errorf("DefaultRule(%q) = %+v, want %+v", entity, got, want)
			}
		}
	}
}

func Test_CompiledRuleAccessors(t *testing.T) {
	var absent *Compiled
	if rule, kind, checksum := absent.Rule(), absent.Kind(), absent.Checksum(); !reflect.DeepEqual(rule, Rule{}) || kind != "" || checksum != "" {
		t.Errorf("nil compiled rule = (%+v, %q, %q), want zero values", rule, kind, checksum)
	}
	if got := absent.Apply("sample", Context{}); got != "sample" {
		t.Errorf("nil Apply = %q, want sample", got)
	}

	c, err := Compile(Rule{Kind: " CHARS ", Classes: map[string]string{"a-c": "X"}, Preserve: "b"}, "")
	if err != nil || c == nil {
		t.Fatalf("Compile chars = (%v, %v), want compiled rule and nil error", c, err)
	}
	want := Rule{Kind: KindChars, Classes: map[string]string{"a-c": "X"}, Preserve: "b"}
	copy := c.Rule()
	if !reflect.DeepEqual(copy, want) || c.Kind() != KindChars || c.Checksum() != "" {
		t.Fatalf("compiled chars = (%+v, %q, %q), want (%+v, %q, empty)", copy, c.Kind(), c.Checksum(), want, KindChars)
	}
	copy.Classes["a-c"] = "Y"
	if got := c.Rule(); !reflect.DeepEqual(got, want) {
		t.Errorf("Rule after mutating returned classes = %+v, want %+v", got, want)
	}
	if got := c.Apply("abc-7", Context{}); got != "XbX-7" {
		t.Errorf("Apply = %q, want XbX-7", got)
	}
	if got := c.Apply("", Context{}); got != "" {
		t.Errorf("Apply empty value = %q, want empty", got)
	}
	large := strings.Repeat("a", MaxPEMBytes+1)
	if got := c.Apply(large, Context{}); got != large {
		t.Error("Apply changed an oversized non-PEM value")
	}

	for _, tc := range []struct{ kind, checksum string }{
		{KindInn, ChecksumINN}, {KindSnils, ChecksumSNILS}, {KindCard, ChecksumLuhn},
		{KindAccount, ChecksumAccount}, {KindOgrn, ChecksumOGRN}, {KindOgrnip, ChecksumOGRNIP},
	} {
		c, err := Compile(Rule{Kind: tc.kind}, "")
		if err != nil || c == nil {
			t.Fatalf("Compile %q = (%v, %v), want compiled rule and nil error", tc.kind, c, err)
		}
		want := Rule{Kind: tc.kind, Checksum: tc.checksum}
		if got := c.Rule(); !reflect.DeepEqual(got, want) || c.Kind() != tc.kind || c.Checksum() != tc.checksum {
			t.Errorf("compiled %q = (%+v, %q, %q), want (%+v, %q, %q)", tc.kind, got, c.Kind(), c.Checksum(), want, tc.kind, tc.checksum)
		}
	}
}

func Test_ApplyRuleValidationAndKeep(t *testing.T) {
	for _, tc := range []struct {
		name string
		rule Rule
		msg  string
	}{
		{"unknown kind", Rule{Kind: "unknown"}, "transform: unknown rule kind"},
		{"invalid source", Rule{Kind: KindChars, Classes: map[string]string{"z-a": "X"}}, "transform: invalid source character class"},
		{"invalid target", Rule{Kind: KindChars, Classes: map[string]string{"a-z": "Z-A"}}, "transform: invalid target character class"},
		{"missing dictionary", Rule{Kind: KindDictionary}, "transform: dictionary rule requires a valid dictionary name"},
		{"unknown digits checksum", Rule{Kind: KindDigits, Checksum: "unknown"}, "transform: unknown checksum name"},
		{"unknown chars checksum", Rule{Kind: KindChars, Checksum: "unknown"}, "transform: unknown checksum name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Apply(tc.rule, "123", Context{})
			if got != "" || err == nil || err.Error() != tc.msg {
				t.Errorf("Apply = (%q, %v), want (empty, %q)", got, err, tc.msg)
			}
		})
	}
	if got, err := Apply(Rule{Kind: KindKeep}, "a-123", Context{}); got != "a-123" || err != nil {
		t.Errorf("Apply keep = (%q, %v), want (a-123, nil)", got, err)
	}
}

func Test_ApplyStructuredIP(t *testing.T) {
	for _, tc := range []struct {
		input string
		is4   bool
	}{
		{"192.0.2.1", true}, {"2001:db8::1", false},
	} {
		got, err := Apply(Rule{}, tc.input, Context{Kind: "IP"})
		if err != nil {
			t.Fatalf("Apply IP %q = (%q, %v), want nil error", tc.input, got, err)
		}
		ip, err := netip.ParseAddr(got)
		if err != nil || ip.Is4() != tc.is4 || got == tc.input {
			t.Errorf("Apply IP %q = %q (parsed %v, error %v), want a different IP in the same family", tc.input, got, ip, err)
		}
	}
}

func Test_RepairIBANCheckDigits(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"gb00west12345698765432", "GB82WEST12345698765432"},
		{"GB82", "GB82"},
		{"1B00WEST12345698765432", "1B00WEST12345698765432"},
		{"GB00W-ST12345698765432", "GB00W-ST12345698765432"},
	} {
		if got := repairIBAN(tc.input); got != tc.want {
			t.Errorf("repairIBAN(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func Test_ApplyStructuredBank(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		valid       func(string) bool
	}{
		{"IBAN", "GB82WEST12345698765432", func(s string) bool { return ValidIBAN(s) && strings.HasPrefix(s, "GB") }},
		{"BIK", "040000123", func(s string) bool { return ValidBIK(s) && strings.HasSuffix(s, "123") }},
		{"OGRN", strings.Repeat("1", 13), ValidOGRN},
		{"OGRNIP", strings.Repeat("1", 15), ValidOGRNIP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Apply(Rule{Kind: KindBank}, tc.input, Context{})
			if err != nil || got == tc.input || len(got) != len(tc.input) || !tc.valid(got) {
				t.Errorf("Apply bank = (%q, %v), want a different valid %s of length %d and nil error", got, err, tc.name, len(tc.input))
			}
		})
	}
}

func Test_ApplyDMSCoordinates(t *testing.T) {
	const input = `12° 34′ 56,78″ N; 123° 45' 06.7" W`
	got, err := Apply(Rule{Kind: KindGeo}, input, Context{})
	if err != nil || got == input {
		t.Fatalf("Apply geo = (%q, %v), want different coordinates and nil error", got, err)
	}
	layout := regexp.MustCompile(`^([0-9]{2})° ([0-9]{2})′ ([0-9]{2},[0-9]{2})″ N; ([0-9]{3})° ([0-9]{2})' ([0-9]{2}\.[0-9])" W$`)
	parts := layout.FindStringSubmatch(got)
	if parts == nil {
		t.Fatalf("Apply geo = %q, want original hemisphere, delimiters and precision", got)
	}
	var coords [6]float64
	for i, limit := range []float64{90, 60, 60, 180, 60, 60} {
		value, err := strconv.ParseFloat(strings.ReplaceAll(parts[i+1], ",", "."), 64)
		if err != nil || value < 0 || value > limit || (limit == 60 && value == limit) {
			t.Fatalf("coordinate field %d = (%g, %v), want a value within its %g limit and nil error", i+1, value, err, limit)
		}
		coords[i] = value
	}
	for i, limit := range []float64{90, 180} {
		j := i * 3
		if deg := coords[j] + coords[j+1]/60 + coords[j+2]/3600; deg > limit {
			t.Errorf("coordinate %d = %g degrees, want at most %g", i+1, deg, limit)
		}
	}
}

// EOF: "coverage_test.go"
