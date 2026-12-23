// File: "embedded_test.go"

package detect

import (
	"strings"
	"testing"

	"github.com/azorg/we/pkg/redact/transform"
)

func compiledEmbedded(t *testing.T) *Compiled {
	t.Helper()
	c, err := Compile(Embedded(), nil)
	if err != nil {
		t.Fatalf("compile embedded: %v", err)
	}
	return c
}

func matchKinds(matches []Match) map[string][]string {
	out := map[string][]string{}
	for _, m := range matches {
		out[m.Kind] = append(out[m.Kind], m.Value)
	}
	return out
}

func Test_EmbeddedLibraryCompiles(t *testing.T) {
	lib := Embedded()
	if len(lib.Templates) < 30 {
		t.Fatalf("embedded library has only %d templates", len(lib.Templates))
	}
	if lib.Version != EmbeddedVersion {
		t.Fatalf("embedded version = %d", lib.Version)
	}
	c := compiledEmbedded(t)
	if len(c.Templates()) != len(lib.Templates) {
		t.Fatalf("compiled templates = %d, want %d", len(c.Templates()), len(lib.Templates))
	}
}

func Test_EmbeddedPassportPartialSpan(t *testing.T) {
	c := compiledEmbedded(t)
	text := "паспорт бла-бла 01 02 499892 выдан"
	matches := c.Scan(text, ScanOptions{})
	var found []Match
	for _, m := range matches {
		if m.Kind == KindPassport {
			found = append(found, m)
		}
	}
	if len(found) != 2 {
		t.Fatalf("passport matches = %d (%+v), want 2 (series and number)", len(found), found)
	}
	values := []string{found[0].Value, found[1].Value}
	joined := strings.Join(values, "|")
	if !strings.Contains(joined, "01 02") || !strings.Contains(joined, "499892") {
		t.Fatalf("passport captures = %q", joined)
	}
	for _, m := range found {
		if strings.Contains(m.Value, "паспорт") {
			t.Fatalf("passport word must not be inside sensitive span: %q", m.Value)
		}
	}
}

func Test_EmbeddedRussianAndInternationalKinds(t *testing.T) {
	c := compiledEmbedded(t)
	cases := []struct {
		name string
		text string
		kind string
	}{
		{"inn", "ИНН 7707083890", KindINN},
		{"snils", "снилс 112-233-445 95", KindSNILS},
		{"passport", "паспорт 45 06 123456", KindPassport},
		{"birth", "свидетельство о рождении I-АК № 001247", KindBirthCert},
		{"marriage", "свидетельство о браке II-МЮ № 123456", KindMarriageCert},
		{"bik", "БИК 044525225", KindBANK},
		{"account", "расчетный счет 40702810100000000001", KindBANK},
		{"kpp", "КПП 770701001", KindBANK},
		{"ogrn", "ОГРН 1027700132195", KindBANK},
		{"ogrnip", "ОГРНИП 304500116000157", KindBANK},
		{"iban", "DE89370400440532013000", KindBANK},
		{"card", "card 4111 1111 1111 1111", KindCard},
		{"email", "mail alice@example.com", KindEmail},
		{"url-password", "https://user:secret@example.com/path", KindURL},
		{"url-token", "https://example.com/path?token=abc123", KindURL},
		{"path-unix", "file /home/alice/project/internal/main.go", KindPath},
		{"path-home", "config ~/.ssh/id_ed25519", KindPath},
		{"path-windows", `file C:\Users\alice\secret.txt`, KindPath},
		{"address-ru", "г. Москва, ул. Тверская, д. 1, кв. 2", KindAddress},
		{"address-intl", "123 Main St, Springfield, IL 62704", KindAddress},
		{"address-ru-region", "Московская обл., г. Химки, ул. Ленина, д. 5", KindAddress},
		{"address-uk", "10 Downing Street, London, SW1A 2AA", KindAddress},
		{"address-eu", "Unter den Linden 1, 10117 Berlin", KindAddress},
		{"postal-ru", "почтовый индекс 101000", KindPostal},
		{"postal-us", "zip 94105", KindPostal},
		{"postal-uk", "SW1A 2AA", KindPostal},
		{"geo", "coords 55.7558, 37.6173", KindGeo},
		{"geo-dms", `55°45'21.0"N 37°37'04.0"E`, KindGeo},
		{"uuid", "id 550e8400-e29b-41d4-a716-446655440000", KindUUID},
		{"ipv4", "host 192.0.2.10", KindIP},
		{"ipv6", "host 2001:db8::1", KindIP},
		{"mac", "mac 00:1A:2B:3C:4D:5E", KindMAC},
		{"phone-ru", "phone +7 (926) 123-45-67", KindPhone},
		{"phone-intl", "phone +44 20 7946 0958", KindPhone},
		{"fio", "Иванов Иван Иванович", KindFIO},
		{"secret", "key sk-ant-abcdefghijklmnop1234567890", KindSecret},
		{"password", "password: hunter2", KindPassword},
		{"password-pass", "pass=hunter2", KindPassword},
		{"password-upper-pass", "PASS=secret-value", KindPassword},
		{"login", "login: alice_login", KindLogin},
		{"user", "contact @alice_handle please", KindUser},
		{"private-key", "-----BEGIN RSA PRIVATE KEY-----\nAAAA\n-----END RSA PRIVATE KEY-----", KindPrivateKey},
	}
	for _, tc := range cases {
		matches := c.Scan(tc.text, ScanOptions{})
		found := false
		for _, m := range matches {
			if m.Kind == tc.kind {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s: no %s match in %q; got %+v", tc.name, tc.kind, tc.text, matchKinds(matches))
		}
	}
}

func Test_EmbeddedFalsePositives(t *testing.T) {
	c := compiledEmbedded(t)
	cases := []struct {
		text string
		kind string
	}{
		{"running_average => [4.666666666666667]", KindCard},
		{"pwd = getcwd()", KindPassword},
		{"trace: 281 rows (PASS=274, PROC=7)", KindPassword},
		{"make trace-check | PASS (trace: 245 rows, PASS=253, PROC=7)", KindPassword},
		{"@dataclass(frozen=True)\nclass Record:\n    id: int", KindUser},
		{"AssertionError: ([0.8571428571428571, -1.7142857142857142])", KindGeo},
		{`count("  a\tb\nc\r\nd  ")`, KindPath},
	}
	for _, tc := range cases {
		for _, m := range c.Scan(tc.text, ScanOptions{}) {
			if m.Kind == tc.kind {
				t.Errorf("false positive %s on %q: %+v", tc.kind, tc.text, m)
			}
		}
	}
}

func Test_MergeOverridesAndDisablesTemplate(t *testing.T) {
	base := Embedded()
	extra := Library{Version: 1, Templates: []Template{
		{ID: "email", Kind: KindEmail, Disabled: true},
		{ID: "custom-email", Kind: KindEmail, Pattern: `([A-Z]+)@example\.org`, Capture: &Capture{set: true, group: 1}, Replace: transform.Rule{Kind: "email"}},
	}}
	merged := Merge(base, extra)
	c, err := Compile(merged, nil)
	if err != nil {
		t.Fatalf("compile merged: %v", err)
	}
	matches := c.Scan("mail alice@example.com and BOB@example.org", ScanOptions{})
	var emails []string
	for _, m := range matches {
		if m.Kind == KindEmail {
			emails = append(emails, m.Value)
		}
	}
	if len(emails) != 1 || emails[0] != "BOB" {
		t.Fatalf("emails = %v, want [BOB]", emails)
	}
}

// Test_EmbeddedYAMLSourceIsUserEditable pins that users can dump the embedded
// library as commented YAML, edit it (disable or delete templates) and load it
// back as an external library.
func Test_EmbeddedYAMLSourceIsUserEditable(t *testing.T) {
	src := EmbeddedYAML()
	if src == "" {
		t.Fatal("EmbeddedYAML returned no source")
	}
	if !strings.Contains(src, "# Redaction template library") || !strings.Contains(src, "version:") {
		t.Fatalf("embedded YAML has no header/comments")
	}
	lib, err := Load([]byte(src), "yaml")
	if err != nil {
		t.Fatalf("embedded YAML does not load: %v", err)
	}
	if len(lib.Templates) != len(Embedded().Templates) {
		t.Fatalf("embedded YAML templates = %d, want %d", len(lib.Templates), len(Embedded().Templates))
	}
	// User edits: disable a template that causes trouble and add a custom one.
	edited := strings.Replace(src, "  - id: \"email\"\n    kind: \"EMAIL\"", "  - id: \"email\"\n    kind: \"EMAIL\"\n    disabled: true", 1)
	edited += `  # user template with a short description
  - id: "my-tag"
    kind: "CUSTOM"
    description: "custom tag"
    pattern: "TAG-([0-9]{4})"
    capture: 1
    replace:
      kind: "digits"
`
	userLib, err := Load([]byte(edited), "yaml")
	if err != nil {
		t.Fatalf("edited YAML does not load: %v", err)
	}
	c, err := Compile(userLib, nil)
	if err != nil {
		t.Fatalf("edited YAML does not compile: %v", err)
	}
	if got := c.Scan("mail alice@example.com", ScanOptions{}); len(got) != 0 {
		t.Errorf("disabled email template still matches: %+v", got)
	}
	if got := c.Scan("TAG-1234", ScanOptions{}); len(got) != 1 || got[0].Value != "1234" {
		t.Errorf("user template does not match: %+v", got)
	}
}

// Test_EmbeddedCanadianPostcode pins the Canadian postal code shape checker
// (A1A 1A1: digits at positions 1, 3, 5) and its masking.
func Test_EmbeddedCanadianPostcode(t *testing.T) {
	if !validCAPostcode("K1A 0B1") || !validCAPostcode("K1A0B1") {
		t.Errorf("validCAPostcode rejected a valid code")
	}
	if validCAPostcode("K1A 1B") || validCAPostcode("D1A 1B1") {
		t.Errorf("validCAPostcode accepted an invalid code")
	}
	c := compiledEmbedded(t)
	if got := c.Scan("office K1A 0B1, Ottawa", ScanOptions{}); len(got) == 0 {
		t.Errorf("Canadian postcode was not detected")
	}
}

// EOF: "embedded_test.go"
