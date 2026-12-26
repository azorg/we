// File: "transform_test.go"

package transform

import (
	"strings"
	"testing"
	"unicode"

	"github.com/azorg/we/pkg/redact/dict"
)

func apply(t *testing.T, rule Rule, kind, value string) string {
	t.Helper()
	c, err := Compile(rule, kind)
	if err != nil {
		t.Fatalf("Compile(%+v,%q): %v", rule, kind, err)
	}
	out := c.Apply(value, Context{Kind: kind, Seq: 1, Nonce: []byte("testnonce")})
	if out == "" {
		t.Fatalf("Apply(%+v,%q) returned empty", rule, value)
	}
	return out
}

func Test_CharsMappingAndCasePreservation(t *testing.T) {
	value := "Иванов Иван-Петров 42"
	out := apply(t, Rule{Kind: KindChars}, "FIO", value)
	if out == value {
		t.Fatalf("value was not changed")
	}
	inRunes, outRunes := []rune(value), []rune(out)
	if len(inRunes) != len(outRunes) {
		t.Fatalf("length changed: %q -> %q", value, out)
	}
	for i, r := range inRunes {
		o := outRunes[i]
		switch {
		case unicode.IsDigit(r):
			if !unicode.IsDigit(o) {
				t.Errorf("digit %q became %q in %q", r, o, out)
			}
		case unicode.IsUpper(r):
			if !unicode.IsUpper(o) || !unicode.Is(unicode.Cyrillic, o) {
				t.Errorf("uppercase Cyrillic %q became %q in %q", r, o, out)
			}
		case unicode.IsLower(r):
			if !unicode.IsLower(o) || !unicode.Is(unicode.Cyrillic, o) {
				t.Errorf("lowercase Cyrillic %q became %q in %q", r, o, out)
			}
		default:
			if r != o {
				t.Errorf("separator %q changed to %q in %q", r, o, out)
			}
		}
	}
}

func Test_CharsExplicitClassRule(t *testing.T) {
	// A template may state exactly which character classes map to which.
	rule := Rule{Kind: KindChars, Classes: map[string]string{
		"0-9": "0-9",
		"А-Я": "А-Я",
		"a-z": "a-z",
	}}
	out := apply(t, rule, "DOCUMENT", "I-АК № 001247 abc")
	if len(out) != len("I-АК № 001247 abc") {
		t.Fatalf("length changed: %q", out)
	}
	if !strings.Contains(out, "-") || !strings.Contains(out, " № ") {
		t.Errorf("separators were not preserved: %q", out)
	}
	if strings.Contains(out, "001247") || strings.Contains(out, "АК") || strings.Contains(out, "abc") {
		t.Errorf("classes were not substituted: %q", out)
	}
}

func Test_ChecksumHelpers(t *testing.T) {
	if !ValidINN("7707083890") {
		t.Errorf("7707083890 must be a valid INN10")
	}
	if ValidINN("7707083893") {
		t.Errorf("7707083893 must not be a valid INN10")
	}
	if !ValidSNILS("112-233-445 95") {
		t.Errorf("112-233-445 95 must be a valid SNILS")
	}
	if !ValidLuhn("4111 1111 1111 1111") {
		t.Errorf("4111111111111111 must be a valid Luhn number")
	}
	if !ValidIBAN("DE89370400440532013000") {
		t.Errorf("DE89370400440532013000 must be a valid IBAN")
	}
	if !ValidOGRN("1027700132195") {
		t.Errorf("1027700132195 must be a valid OGRN")
	}
	if !ValidOGRNIP("304500116000157") {
		t.Errorf("304500116000157 must be a valid OGRNIP")
	}
	if !ValidBIK("044525225") {
		t.Errorf("044525225 must be a valid BIK")
	}
	if ValidBIK("123456789") {
		t.Errorf("123456789 must not be a valid BIK")
	}
	if ValidAccount("40702810100000000001", "044525225") != (accountSum("40702810100000000001", "044525225")%10 == 0) {
		t.Errorf("account validation inconsistent")
	}
}

func Test_SurrogateChecksumsValid(t *testing.T) {
	inn := apply(t, Rule{Kind: KindChars, Checksum: ChecksumINN}, "INN", "7707083890")
	if len(inn) != 10 || !ValidINN(inn) {
		t.Errorf("INN10 surrogate invalid: %q", inn)
	}
	inn12 := apply(t, Rule{Kind: KindChars, Checksum: ChecksumINN}, "INN", "500100732259")
	if len(inn12) != 12 || !ValidINN(inn12) {
		t.Errorf("INN12 surrogate invalid: %q", inn12)
	}
	snils := apply(t, Rule{Kind: KindChars, Checksum: ChecksumSNILS}, "SNILS", "112-233-445 95")
	if !ValidSNILS(snils) || len(snils) != len("112-233-445 95") {
		t.Errorf("SNILS surrogate invalid: %q", snils)
	}
	card := apply(t, Rule{Kind: KindChars, Checksum: ChecksumLuhn}, "CARD", "4111 1111 1111 1111")
	if !ValidLuhn(card) || len(card) != len("4111 1111 1111 1111") {
		t.Errorf("card surrogate invalid: %q", card)
	}
	iban := apply(t, Rule{Kind: KindIban}, "BANK", "DE89370400440532013000")
	if !ValidIBAN(iban) || len(iban) != len("DE89370400440532013000") || iban[:2] != "DE" {
		t.Errorf("IBAN surrogate invalid: %q", iban)
	}
	ogrn := apply(t, Rule{Kind: KindOgrn}, "BANK", "1027700132195")
	if !ValidOGRN(ogrn) || len(ogrn) != 13 {
		t.Errorf("OGRN surrogate invalid: %q", ogrn)
	}
	ogrnip := apply(t, Rule{Kind: KindOgrnip}, "BANK", "304500116000157")
	if !ValidOGRNIP(ogrnip) || len(ogrnip) != 15 {
		t.Errorf("OGRNIP surrogate invalid: %q", ogrnip)
	}
}

func Test_AccountSurrogateUsesContextBIK(t *testing.T) {
	value := "40702810100000000001"
	text := "БИК 044525225 счет " + value
	c, err := Compile(Rule{Kind: KindAccount}, "ACCOUNT")
	if err != nil {
		t.Fatal(err)
	}
	out := c.Apply(value, Context{Kind: "ACCOUNT", Seq: 1, Nonce: []byte("n"), Text: text, Start: len(text) - len(value)})
	if len(out) != 20 || !allDigits(out) {
		t.Fatalf("account surrogate shape invalid: %q", out)
	}
	if !ValidAccount(out, "044525225") {
		t.Errorf("account surrogate %q must be valid for BIK 044525225", out)
	}
	if out == value {
		t.Errorf("account surrogate equals source")
	}
}

func Test_PathSurrogateKeepsStructure(t *testing.T) {
	cases := []struct{ in, prefix, sep, ext string }{
		{"/home/alice/project/internal/main.go", "/", "/", ".go"},
		{"~/work/file.txt", "~/", "/", ".txt"},
		{`C:\Users\alice\secret.txt`, `C:\`, `\`, ".txt"},
	}
	for _, tc := range cases {
		out := apply(t, Rule{Kind: KindPath}, "PATH", tc.in)
		if out == tc.in {
			t.Errorf("path unchanged: %q", tc.in)
		}
		if !strings.HasPrefix(out, tc.prefix) || !strings.HasSuffix(out, tc.ext) {
			t.Errorf("path type/ext mismatch: %q -> %q", tc.in, out)
		}
		inSegs, outSegs := strings.Split(tc.in, tc.sep), strings.Split(out, tc.sep)
		if len(inSegs) != len(outSegs) {
			t.Errorf("path segment count mismatch: %q -> %q", tc.in, out)
		}
	}
}

func Test_URLSurrogateKeepsQueryNamesAndShape(t *testing.T) {
	in := "https://alice:s3cret@api.example.com:8443/v1/users/42?token=abc123&page=2#frag"
	out := apply(t, Rule{Kind: KindURL}, "URL", in)
	if out == in {
		t.Fatalf("URL unchanged")
	}
	for _, keep := range []string{"https://", ":8443", "/", "?token=", "&page=", "#"} {
		if !strings.Contains(out, keep) {
			t.Errorf("URL surrogate %q lost structure %q", out, keep)
		}
	}
	if strings.Contains(out, "alice") || strings.Contains(out, "s3cret") || strings.Contains(out, "example.com") || strings.Contains(out, "abc123") {
		t.Errorf("URL surrogate leaks original values: %q", out)
	}
	if !strings.Contains(out, ".invalid") {
		t.Errorf("URL host must use a reserved zone: %q", out)
	}
}

func Test_EmailDomainAndUUIDAndNetworkSurrogates(t *testing.T) {
	email := apply(t, Rule{Kind: KindEmail}, "EMAIL", "alice.smith+tag@example.com")
	if email == "alice.smith+tag@example.com" || !strings.HasSuffix(email, ".invalid") || !strings.Contains(email, "@") {
		t.Errorf("email surrogate invalid: %q", email)
	}
	if strings.Contains(email, "alice") {
		t.Errorf("email surrogate leaks local part: %q", email)
	}

	uuid := apply(t, Rule{Kind: KindUUID}, "UUID", "550e8400-e29b-41d4-a716-446655440000")
	if len(uuid) != 36 || uuid == "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("uuid surrogate invalid: %q", uuid)
	}
	if strings.ToLower(uuid[14:15]) != "4" {
		t.Errorf("uuid version not preserved: %q", uuid)
	}
	if !strings.ContainsAny(strings.ToLower(uuid[19:20]), "89ab") {
		t.Errorf("uuid variant not preserved: %q", uuid)
	}

	ip4 := apply(t, Rule{Kind: KindIPv4}, "IP", "10.0.0.5")
	if ip4 == "10.0.0.5" || (!strings.HasPrefix(ip4, "192.0.2.") && !strings.HasPrefix(ip4, "198.51.100.") && !strings.HasPrefix(ip4, "203.0.113.")) {
		t.Errorf("IPv4 surrogate outside documentation ranges: %q", ip4)
	}
	ip6 := apply(t, Rule{Kind: KindIPv6}, "IP", "2001:db8:1:2:3:4:5:6")
	if ip6 == "2001:db8:1:2:3:4:5:6" || !strings.HasPrefix(ip6, "2001:db8:") || !strings.Contains(ip6, ":") {
		t.Errorf("IPv6 surrogate invalid: %q", ip6)
	}
	mac := apply(t, Rule{Kind: KindMAC}, "MAC", "00:1A:2B:3C:4D:5E")
	if len(mac) != len("00:1A:2B:3C:4D:5E") || mac == "00:1A:2B:3C:4D:5E" {
		t.Errorf("MAC surrogate invalid: %q", mac)
	}
	first := strings.ToLower(mac[:2])
	if mac[0] != '0' && first != "02" && first != "06" && first != "0a" && first != "0e" {
		// compute locally administered unicast bit from the first octet
		var b int
		for i := 0; i < 2; i++ {
			c := strings.ToLower(mac[i : i+1])
			b <<= 4
			switch {
			case c >= "0" && c <= "9":
				b += int(c[0] - '0')
			case c >= "a" && c <= "f":
				b += int(c[0]-'a') + 10
			}
		}
		if b&0x03 != 0x02 {
			t.Errorf("MAC first octet is not locally administered unicast: %q", mac)
		}
	}
}

func Test_SecretPasswordPEMSurrogates(t *testing.T) {
	secret := "sk-ant-abcdefghijklmnop1234567890"
	out := apply(t, Rule{Kind: KindSecret}, "SECRET", secret)
	if !strings.HasPrefix(out, "sk-ant-") || len(out) != len(secret) || out == secret {
		t.Errorf("secret surrogate must keep prefix and length: %q", out)
	}
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijklmnop"
	jwtOut := apply(t, Rule{Kind: KindSecret}, "SECRET", jwt)
	if len(jwtOut) != len(jwt) || strings.Count(jwtOut, ".") != 2 || jwtOut == jwt {
		t.Errorf("JWT surrogate shape invalid: %q", jwtOut)
	}
	if !strings.HasPrefix(jwtOut, "eyJhbGciOiJIUzI1NiJ9.") {
		t.Errorf("JWT header should be preserved: %q", jwtOut)
	}
	pw := apply(t, Rule{Kind: KindPassword}, "PASSWORD", "P@ssw0rd!-x")
	if len(pw) != len("P@ssw0rd!-x") || pw == "P@ssw0rd!-x" || !strings.Contains(pw, "@") || !strings.Contains(pw, "!") {
		t.Errorf("password surrogate shape invalid: %q", pw)
	}
	pem := "-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA1234567890abcdefABCDEF+/=\n-----END RSA PRIVATE KEY-----"
	pemOut := apply(t, Rule{Kind: KindPEM}, "PRIVATE_KEY", pem)
	if !strings.HasPrefix(pemOut, "-----BEGIN RSA PRIVATE KEY-----\n") || !strings.HasSuffix(pemOut, "\n-----END RSA PRIVATE KEY-----") {
		t.Errorf("PEM headers lost: %q", pemOut)
	}
	if strings.Contains(pemOut, "MIIEowIBAAKCAQEA1234567890abcdefABCDEF+/=") {
		t.Errorf("PEM body was not substituted: %q", pemOut)
	}
}

func Test_GeoAddressPhoneAndDictionary(t *testing.T) {
	geo := apply(t, Rule{Kind: KindGeo}, "GEO", "55.7558, 37.6173")
	if geo == "55.7558, 37.6173" || !strings.Contains(geo, ",") {
		t.Errorf("geo surrogate invalid: %q", geo)
	}
	parts := strings.Split(geo, ",")
	if len(parts) != 2 {
		t.Fatalf("geo split: %q", geo)
	}
	if strings.TrimSpace(parts[0]) == "55.7558" || strings.TrimSpace(parts[1]) == "37.6173" {
		t.Errorf("geo surrogate leaks coordinates: %q", geo)
	}

	addr := apply(t, Rule{Kind: KindAddress}, "ADDRESS", "г. Москва, ул. Тверская, д. 1, кв. 2")
	if addr == "г. Москва, ул. Тверская, д. 1, кв. 2" {
		t.Errorf("address unchanged")
	}
	for _, keep := range []string{"г.", "ул.", "д.", "кв.", "-"} {
		if !strings.Contains(addr, keep) && keep != "-" {
			t.Errorf("address structure %q lost in %q", keep, addr)
		}
	}
	if strings.Contains(addr, "Москва") || strings.Contains(addr, "Тверская") {
		t.Errorf("address surrogate leaks names: %q", addr)
	}

	phone := apply(t, Rule{Kind: KindPhone}, "PHONE", "+7 (926) 123-45-67")
	if phone == "+7 (926) 123-45-67" || !strings.HasPrefix(phone, "+7 (") || !strings.Contains(phone, ")") {
		t.Errorf("phone surrogate shape invalid: %q", phone)
	}
	if phoneDigits(phone) != phoneDigits("+7 (926) 123-45-67") {
		t.Errorf("phone digit count changed: %q", phone)
	}

	ds := dict.New()
	if err := ds.Add("names", []string{"Иван", "Пётр", "Сергей"}); err != nil {
		t.Fatal(err)
	}
	c, err := Compile(Rule{Kind: KindDictionary, Dictionary: "names"}, "FIO")
	if err != nil {
		t.Fatal(err)
	}
	out := c.Apply("Иван", Context{Kind: "FIO", Seq: 1, Nonce: []byte("n"), Dict: ds})
	if out == "Иван" || out == "" {
		t.Errorf("dictionary surrogate must pick another word: %q", out)
	}
	if out != "Пётр" && out != "Сергей" {
		t.Errorf("dictionary surrogate %q not from dictionary", out)
	}
}

func phoneDigits(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

func Test_DeterminismAndUniqueness(t *testing.T) {
	c, err := Compile(Rule{Kind: KindEmail}, "EMAIL")
	if err != nil {
		t.Fatal(err)
	}
	ctx := Context{Kind: "EMAIL", Seq: 7, Nonce: []byte("nonce")}
	a := c.Apply("alice@example.com", ctx)
	b := c.Apply("alice@example.com", ctx)
	if a != b {
		t.Errorf("surrogate is not deterministic: %q vs %q", a, b)
	}
	c2 := c.Apply("bob@example.com", Context{Kind: "EMAIL", Seq: 8, Nonce: []byte("nonce")})
	if c2 == a {
		t.Errorf("different values produced the same surrogate: %q", a)
	}
	if a == "alice@example.com" {
		t.Errorf("surrogate equals original")
	}
}

// EOF: "transform_test.go"
