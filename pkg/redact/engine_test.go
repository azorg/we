// File: "engine_test.go"

package redact

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/azorg/we/pkg/redact/detect"
	"github.com/azorg/we/pkg/redact/transform"
)

func Test_DefaultZeroConfigMaskingAndUnmask(t *testing.T) {
	e := NewDefault()
	if e.Err() != nil {
		t.Fatalf("default engine error: %v", e.Err())
	}
	if e.Style() != SurrogateStyle {
		t.Fatalf("default style = %q, want surrogate", e.Style())
	}
	inn := "7707083890"
	input := strings.Join([]string{
		"phone: +7 (926) 123-45-67",
		"phone2: 8 926 123 45 67",
		"intl: +44 20 7946 0958",
		"email: alice@example.com",
		"url: https://user:secret@example.com/path?token=abc",
		"path: /home/alice/project/internal/main.go",
		"home: ~/.ssh/id_ed25519",
		`win: C:\Users\alice\secret.txt`,
		"fio: Иванов Иван Иванович",
		"address: г. Москва, ул. Тверская, д. 1, кв. 2",
		"geo: 55.7558, 37.6173",
		"passport: паспорт 45 06 123456",
		"birth: свидетельство о рождении I-АК № 001247",
		"snils: 112-233-445 95",
		"inn: " + inn,
		"card: 4111 1111 1111 1111",
		"iban: DE89370400440532013000",
		"bik: БИК 044525225",
		"account: расчетный счет 40702810100000000001",
		"ogrn: ОГРН 1027700132195",
		"kpp: КПП 770701001",
		"secret: sk-ant-abcdefghijklmnop1234567890",
		"password: my-secret-pass",
		"login: alice_login",
		"user: @alice_handle",
		"ip: 192.0.2.10",
		"mac: 00:1A:2B:3C:4D:5E",
		"uuid: 550e8400-e29b-41d4-a716-446655440000",
		"postal: почтовый индекс 101000",
	}, "\n")
	masked := e.Mask(input)
	raws := []string{
		"+7 (926) 123-45-67", "8 926 123 45 67", "+44 20 7946 0958",
		"alice@example.com", "user:secret", "token=abc",
		"/home/alice/project/internal/main.go", "~/.ssh/id_ed25519", `C:\Users\alice\secret.txt`,
		"Иванов Иван Иванович", "г. Москва, ул. Тверская, д. 1, кв. 2",
		"55.7558, 37.6173", "45 06 123456", "I-АК № 001247", "112-233-445 95",
		inn, "4111 1111 1111 1111", "DE89370400440532013000", "044525225",
		"40702810100000000001", "1027700132195", "770701001",
		"sk-ant-abcdefghijklmnop1234567890", "my-secret-pass", "alice_login",
		"@alice_handle", "192.0.2.10", "00:1A:2B:3C:4D:5E",
		"550e8400-e29b-41d4-a716-446655440000", "101000",
	}
	for _, raw := range raws {
		if strings.Contains(masked, raw) {
			t.Errorf("masked text still contains raw %q:\n%s", raw, masked)
		}
	}
	if strings.Contains(masked, "__WE_") {
		t.Errorf("default surrogate style must not use opaque tokens:\n%s", masked)
	}
	if got := e.Unmask(masked); got != input {
		t.Errorf("Unmask(Mask(x)) != x:\n got: %q\nwant: %q", got, input)
	}
	// Same value maps to the same substitution across calls.
	tok1 := e.Mask("alice@example.com")
	tok2 := e.Mask("repeat alice@example.com again")
	if !strings.Contains(tok2, tok1) {
		t.Errorf("same value got different substitutions: %q vs %q", tok1, tok2)
	}
	// Idempotence: masking a masked text must not re-mask substitutions.
	if again := e.Mask(masked); again != masked {
		t.Errorf("Mask is not idempotent:\n%q\n%q", masked, again)
	}
	// Entities list exposes kinds and substitutions but no raw values.
	types := map[string]bool{}
	for _, ent := range e.Entities() {
		types[ent.Type] = true
		if strings.Contains(ent.Token, "alice@example.com") || strings.Contains(ent.Token, "abcdefghijklmnop1234567890") {
			t.Errorf("entity token leaks raw value: %+v", ent)
		}
	}
	for _, kind := range []string{"PHONE", "EMAIL", "URL", "PATH", "FIO", "ADDRESS", "GEO",
		"PASSPORT", "BIRTH_CERT", "SNILS", "INN", "CARD", "BANK", "SECRET", "PASSWORD", "LOGIN",
		"USER", "IP", "MAC", "UUID", "POSTAL"} {
		if !types[kind] {
			t.Errorf("missing entity type %s", kind)
		}
	}
}

func Test_ZeroConfigChecksumValidity(t *testing.T) {
	e := NewDefault()
	digitRE := regexp.MustCompile(`\d+`)
	run := func(text string) string {
		t.Helper()
		masked := e.Mask(text)
		if masked == text {
			t.Fatalf("value was not masked: %q", text)
		}
		return masked
	}
	innOut := run("ИНН 7707083890")
	innDigits := strings.Join(digitRE.FindAllString(innOut, -1), "")
	if len(innDigits) != 10 || !transform.ValidINN(innDigits) {
		t.Errorf("masked INN is not valid: %q (%q)", innOut, innDigits)
	}
	snilsOut := run("112-233-445 95")
	if !transform.ValidSNILS(snilsOut) {
		t.Errorf("masked SNILS is not valid: %q", snilsOut)
	}
	cardOut := run("4111 1111 1111 1111")
	if !transform.ValidLuhn(cardOut) {
		t.Errorf("masked card is not Luhn-valid: %q", cardOut)
	}
	ibanOut := run("DE89370400440532013000")
	if !transform.ValidIBAN(strings.Join(strings.Fields(ibanOut), "")) {
		t.Errorf("masked IBAN is not valid: %q", ibanOut)
	}
}

func Test_AccountChecksumPairsWithMaskedBIK(t *testing.T) {
	e := NewDefault()
	out := e.Mask("БИК 044525225, расчетный счет 40702810100000000001")
	bikRE := regexp.MustCompile(`\b04\d{7}\b`)
	accRE := regexp.MustCompile(`\b\d{20}\b`)
	bik := bikRE.FindString(out)
	acc := accRE.FindString(out)
	if bik == "" || acc == "" {
		t.Fatalf("masked output lost BIK/account shape: %q", out)
	}
	if bik == "044525225" || acc == "40702810100000000001" {
		t.Fatalf("BIK/account were not masked: %q", out)
	}
	if !transform.ValidBIK(bik) || !transform.ValidAccount(acc, bik) || !transform.ValidAccount(acc, "044525225") {
		t.Errorf("account %q is not valid for BIK %q (or original BIK): %q", acc, bik, out)
	}
}

func Test_UNCPathAndProviderEscapes(t *testing.T) {
	e := NewDefault()
	in := `\\server\share\secret.txt`
	masked := e.Mask(in)
	if masked == in || strings.Contains(masked, "secret") {
		t.Fatalf("UNC path not masked: %q -> %q", in, masked)
	}
	if !strings.HasPrefix(masked, `\\`) {
		t.Errorf("UNC prefix (two backslashes) lost: %q", masked)
	}
	if strings.Count(masked, `\`) != strings.Count(in, `\`) {
		t.Errorf("UNC segment separators changed: %q -> %q", in, masked)
	}
	provider := e.MaskForProvider(in)
	if provider != masked {
		t.Errorf("MaskForProvider changed surrogate backslashes: %q vs %q", provider, masked)
	}
	if got := e.Unmask(provider); got != in {
		t.Errorf("UNC Unmask(provider) = %q, want %q", got, in)
	}
}

func Test_SurrogateKeepsShape(t *testing.T) {
	e := NewDefault()
	cases := []struct {
		in     string
		prefix string
		sep    string
		ext    string
	}{
		{"/home/alice/project/internal/main.go", "/", "/", ".go"},
		{"~/work/file.txt", "~/", "/", ".txt"},
		{`C:\Users\alice\secret.txt`, `C:\`, `\`, ".txt"},
	}
	for _, tc := range cases {
		out := e.Mask(tc.in)
		if out == tc.in {
			t.Errorf("path not masked: %q", tc.in)
			continue
		}
		if !strings.HasPrefix(out, tc.prefix) || !strings.HasSuffix(out, tc.ext) {
			t.Errorf("path type/ext lost: %q -> %q", tc.in, out)
		}
		if strings.Count(tc.in, tc.sep) != strings.Count(out, tc.sep) {
			t.Errorf("path nesting changed: %q -> %q", tc.in, out)
		}
	}
	email := e.Mask("alice@example.com")
	if !strings.HasSuffix(email, ".invalid") || strings.Contains(email, "alice") {
		t.Errorf("email shape not preserved: %q", email)
	}
	urlIn := "https://alice:s3cret@api.example.com:8443/v1/users/42?token=abc123&page=2#frag"
	urlOut := e.Mask(urlIn)
	for _, keep := range []string{"https://", ":8443", "?token=", "&page=", "#"} {
		if !strings.Contains(urlOut, keep) {
			t.Errorf("URL structure %q lost: %q", keep, urlOut)
		}
	}
	if strings.Count(strings.SplitN(urlOut, "?", 2)[0], "/") != strings.Count(strings.SplitN(urlIn, "?", 2)[0], "/") {
		t.Errorf("URL path segment count changed: %q", urlOut)
	}
	if strings.Contains(urlOut, "alice") || strings.Contains(urlOut, "s3cret") || strings.Contains(urlOut, "abc123") {
		t.Errorf("URL leaks values: %q", urlOut)
	}
	uuidIn := "550e8400-e29b-41d4-a716-446655440000"
	uuidOut := e.Mask(uuidIn)
	if len(uuidOut) != len(uuidIn) || strings.ToLower(uuidOut[14:15]) != "4" || !strings.ContainsAny(strings.ToLower(uuidOut[19:20]), "89ab") {
		t.Errorf("UUID format not preserved: %q -> %q", uuidIn, uuidOut)
	}
	ipOut := e.Mask("10.0.0.5")
	if !strings.HasPrefix(ipOut, "192.0.2.") && !strings.HasPrefix(ipOut, "198.51.100.") && !strings.HasPrefix(ipOut, "203.0.113.") {
		t.Errorf("IPv4 not in documentation range: %q", ipOut)
	}
	macOut := e.Mask("00:1A:2B:3C:4D:5E")
	if len(macOut) != 17 || macOut == "00:1A:2B:3C:4D:5E" {
		t.Errorf("MAC shape invalid: %q", macOut)
	}
	passOut := e.Mask("паспорт 45 06 123456")
	if !strings.Contains(passOut, "паспорт") || strings.Contains(passOut, "45 06 123456") {
		t.Errorf("passport partial span not masked: %q", passOut)
	}
	addrOut := e.Mask("г. Москва, ул. Тверская, д. 1, кв. 2")
	if strings.Contains(addrOut, "Москва") || strings.Contains(addrOut, "Тверская") {
		t.Errorf("address leaks names: %q", addrOut)
	}
	for _, kw := range []string{"г.", "ул.", "д.", "кв."} {
		if !strings.Contains(addrOut, kw) {
			t.Errorf("address structure %q lost: %q", kw, addrOut)
		}
	}
	phoneOut := e.Mask("+7 (926) 123-45-67")
	if !strings.HasPrefix(phoneOut, "+7 (") || strings.Contains(phoneOut, "926") {
		t.Errorf("phone shape not preserved: %q", phoneOut)
	}
	zipOut := e.Mask("почтовый индекс 101000")
	if strings.Contains(zipOut, "101000") || !strings.Contains(zipOut, "индекс") {
		t.Errorf("postal shape not preserved: %q", zipOut)
	}
}

func Test_PlaceholderEmergencyFallback(t *testing.T) {
	e := New(Options{Enabled: true, Style: PlaceholderStyle})
	masked := e.Mask("mail alice@example.com")
	if !strings.Contains(masked, "__WE_") || strings.Contains(masked, "alice@example.com") {
		t.Fatalf("placeholder style output = %q", masked)
	}
	if got := e.Unmask(masked); got != "mail alice@example.com" {
		t.Errorf("placeholder Unmask = %q", got)
	}
	dec := e.StreamDecoder()
	var out strings.Builder
	for i := 0; i < len(masked); i++ {
		out.WriteString(dec.Write(masked[i : i+1]))
	}
	out.WriteString(dec.Flush())
	if out.String() != "mail alice@example.com" {
		t.Errorf("stream decode = %q", out.String())
	}
	unknown := "__WE_" + "deadbeef_PATH_99__"
	if got := e.Unresolved("x " + masked + " " + unknown); len(got) != 1 || got[0] != unknown {
		t.Errorf("Unresolved = %v", got)
	}
}

func Test_MarkersTagsAndFragments(t *testing.T) {
	m := DefaultMarkers()
	marker := m.Prefix + "my-login" + m.Close
	e := New(Options{Enabled: true, Tags: map[string]string{"project-codename": "CUSTOM"}})
	masked := e.Mask("use " + marker + " and project-codename")
	if strings.Contains(masked, "my-login") || strings.Contains(masked, "project-codename") {
		t.Fatalf("explicit values leaked: %q", masked)
	}
	if got := e.Unmask(masked); got != "use my-login and project-codename" {
		t.Errorf("explicit unmask = %q", got)
	}
	// Escaped marker stays literal for the provider.
	escaped := e.MaskForProvider("pass " + m.Escape + marker + " literally")
	if escaped != "pass "+marker+" literally" {
		t.Errorf("escaped marker must be decoded literally for provider: %q", escaped)
	}
	// MaskValue and MaskFragments handle arbitrary user-specified fragments.
	sub := e.MaskValue("secret-fragment", "CUSTOM")
	if sub == "secret-fragment" || sub == "" {
		t.Fatalf("MaskValue returned %q", sub)
	}
	if got, ok := e.UnmaskValue(sub); !ok || got != "secret-fragment" {
		t.Errorf("UnmaskValue = %q, %v", got, ok)
	}
	frag := e.MaskFragments("the quick brown fox", map[string]string{"quick": "CUSTOM"})
	if strings.Contains(frag, "quick") {
		t.Errorf("MaskFragments did not mask: %q", frag)
	}
	// Disabled markers stay literal.
	disabled := New(Options{Enabled: true, Markers: &Markers{Enabled: false}})
	if got := disabled.MaskForProvider(marker); got != marker {
		t.Errorf("disabled markers changed text: %q", got)
	}
	// Custom markers.
	custom := New(Options{Enabled: true, Markers: &Markers{Enabled: true, Prefix: "[", Close: "]", Escape: "\\"}})
	got := custom.MaskForProvider("[secret]")
	if strings.Contains(got, "secret") {
		t.Errorf("custom marker not masked: %q", got)
	}
	if custom.Unmask(got) != "secret" {
		t.Errorf("custom marker unmask = %q", custom.Unmask(got))
	}
}

func Test_PolicyCandidatesAndExemptions(t *testing.T) {
	ws := t.TempDir()
	e := New(Options{
		Enabled:   true,
		Policy:    PolicyAsk,
		Workspace: ws,
		Tags:      map[string]string{"tag-value": "CUSTOM"},
	})
	input := strings.Join([]string{
		"workspace: " + ws + "/internal/main.go",
		"public: https://yandex.ru/pogoda/moscow",
		"domain: sub.example.com",
		"email: alice@example.com",
		"secret: sk-ant-abcdefghijklmnop1234567890",
		"secret-url: https://example.com/path?token=abc",
		"home: /home/alice/.ssh/id_rsa",
		"tag: tag-value",
	}, "\n")
	cands := e.ScanCandidates(input)
	kinds := map[string]bool{}
	for _, c := range cands {
		kinds[c.Kind] = true
		if strings.Contains(c.Value, ws+"/internal/main.go") {
			t.Errorf("workspace path reported as candidate: %+v", c)
		}
		if c.Value == "https://yandex.ru/pogoda/moscow" || c.Value == "sub.example.com" {
			t.Errorf("public URL/domain reported as candidate: %+v", c)
		}
	}
	for _, want := range []string{"EMAIL", "SECRET", "URL", "PATH"} {
		if !kinds[want] {
			t.Errorf("missing candidate kind %s in %+v", want, cands)
		}
	}
	masked := e.MaskCandidates(e.MaskExplicitForProvider(input))
	for _, raw := range []string{"alice@example.com", "sk-ant-abcdefghijklmnop1234567890", "https://example.com/path?token=abc", "/home/alice/.ssh/id_rsa"} {
		if strings.Contains(masked, raw) {
			t.Errorf("masked text still contains %q: %q", raw, masked)
		}
	}
	for _, keep := range []string{ws + "/internal/main.go", "https://yandex.ru/pogoda/moscow", "sub.example.com"} {
		if !strings.Contains(masked, keep) {
			t.Errorf("operational context %q was masked: %q", keep, masked)
		}
	}
	if e.EffectivePolicy() != PolicyAsk {
		t.Fatalf("default policy = %q", e.EffectivePolicy())
	}
	e.SetSessionPolicy(PolicyMask)
	if e.EffectivePolicy() != PolicyMask {
		t.Fatalf("session policy = %q", e.EffectivePolicy())
	}
	e.SetSessionPolicy("")
	e.SetPolicy(PolicySend)
	if e.EffectivePolicy() != PolicySend {
		t.Fatalf("base policy = %q", e.EffectivePolicy())
	}
	e.RememberDecision("alice@example.com", "mask")
	if got := e.Decision("alice@example.com"); got != "mask" {
		t.Fatalf("decision = %q", got)
	}
}

func Test_FalsePositives(t *testing.T) {
	e := NewDefault()
	for _, text := range []string{
		"running_average => [4.666666666666667]",
		"pwd = getcwd()",
		`password = os.environ["APP_PASSWORD"]`,
		"@dataclass(frozen=True)\nclass Record:\n    id: int",
		"AssertionError: ([0.8571428571428571, -1.7142857142857142, 1.0])",
		`count("  a\tb\nc\r\nd  ")`,
		"pyc header: f30d0d0a000000000445296b20080000",
		"current.append(ch)",
		"visit example.com today",
		"@missing.txt",
		"see @note.txt please",
	} {
		masked := e.Mask(text)
		if masked != text {
			t.Errorf("false positive masking: %q -> %q", text, masked)
		}
	}
	// A dotted @handle with a following path extension is an attachment
	// reference, while a plain @username mention is still masked.
	if got := e.Mask("@pic.png describe"); got != "@pic.png describe" {
		t.Errorf("@path attachment was masked: %q", got)
	}
	if got := e.Mask("contact @alice_handle please"); !strings.Contains(got, "_") {
		t.Errorf("@username mention was not masked: %q", got)
	}
}

func Test_ExternalLibrariesYAMLJSONTXT(t *testing.T) {
	dir := t.TempDir()
	// YAML library: complex expression with a partial capture and explicit
	// character-class replacement rule, plus a dictionary-based word template.
	yamlLib := `version: 1
name: custom
dictionaries:
  names: ["Иван", "Пётр", "Сергей"]
templates:
  - id: custom-passport
    kind: PASSPORT
    description: passport number with prefix
    pattern: '(?i)паспорт[^\n]{0,20}?(\d{2}\s\d{2}\s\d{6})'
    capture: 1
    replace:
      kind: chars
      classes:
        "0-9": "0-9"
      preserve: " "
  - id: custom-names
    kind: FIO
    dictionary: names
    replace:
      kind: dictionary
      dictionary: names
`
	yamlPath := filepath.Join(dir, "lib.yaml")
	if err := os.WriteFile(yamlPath, []byte(yamlLib), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := NewChecked(Options{Enabled: true, Libraries: []string{yamlPath}})
	if err != nil {
		t.Fatalf("NewChecked yaml: %v", err)
	}
	out := e.Mask("паспорт 45 06 123456")
	if strings.Contains(out, "45 06 123456") || !strings.Contains(out, "паспорт") {
		t.Errorf("custom passport template failed: %q", out)
	}
	if !regexp.MustCompile(`^\d{2} \d{2} \d{6}$`).MatchString(strings.TrimPrefix(out, "паспорт ")) {
		t.Errorf("custom char-class rule did not preserve shape: %q", out)
	}
	named := e.Mask("Иван")
	if named == "Иван" || (named != "Пётр" && named != "Сергей") {
		t.Errorf("dictionary substitution = %q", named)
	}
	if got := e.Unmask(out); got != "паспорт 45 06 123456" {
		t.Errorf("custom unmask = %q", got)
	}

	// JSON library overriding a template id and disabling a built-in one.
	jsonLib := `{"version":1,"templates":[{"id":"email","kind":"EMAIL","disabled":true},{"id":"custom-tag","kind":"CUSTOM","pattern":"TAG-(\\d{4})","capture":1,"replace":{"kind":"digits"}}]}`
	jsonPath := filepath.Join(dir, "lib.json")
	if err := os.WriteFile(jsonPath, []byte(jsonLib), 0o600); err != nil {
		t.Fatal(err)
	}
	ej, err := NewChecked(Options{Enabled: true, Libraries: []string{jsonPath}})
	if err != nil {
		t.Fatalf("NewChecked json: %v", err)
	}
	if got := ej.Mask("alice@example.com"); got != "alice@example.com" {
		t.Errorf("disabled email template still masks: %q", got)
	}
	if got := ej.Mask("TAG-1234"); strings.Contains(got, "1234") || !strings.HasPrefix(got, "TAG-") {
		t.Errorf("custom JSON template: %q", got)
	}

	// TXT library: literal form and regex form.
	txtLib := "SECRET\tmy-literal-token\n" +
		"CUSTOM\tID-(\\d{6})\t1\tdigits\n"
	txtPath := filepath.Join(dir, "lib.txt")
	if err := os.WriteFile(txtPath, []byte(txtLib), 0o600); err != nil {
		t.Fatal(err)
	}
	et, err := NewChecked(Options{Enabled: true, Libraries: []string{txtPath}})
	if err != nil {
		t.Fatalf("NewChecked txt: %v", err)
	}
	if got := et.Mask("value my-literal-token here"); strings.Contains(got, "my-literal-token") {
		t.Errorf("TXT literal template failed: %q", got)
	}
	if got := et.Mask("ID-123456"); strings.Contains(got, "123456") || !strings.HasPrefix(got, "ID-") {
		t.Errorf("TXT regex template failed: %q", got)
	}
}

func Test_InvalidExternalLibraryFailsClosed(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\ntemplates:\n  - id: x\n    kind: SECRET\n    pattern: '('\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewChecked(Options{Enabled: true, Libraries: []string{bad}}); err == nil {
		t.Fatalf("invalid library must fail")
	}
	// New keeps zero-config masking but exposes the error.
	e := New(Options{Enabled: true, Libraries: []string{bad}})
	if e.Err() == nil {
		t.Fatalf("New must record the load error")
	}
	if got := e.Mask("alice@example.com"); strings.Contains(got, "alice@example.com") {
		t.Errorf("embedded masking disabled after library error: %q", got)
	}
	// Symlink libraries are rejected.
	link := filepath.Join(dir, "link.yaml")
	if err := os.Symlink(bad, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := NewChecked(Options{Enabled: true, Libraries: []string{link}}); err == nil {
		t.Errorf("symlink library must be rejected")
	}
}

func Test_StreamDecoderEveryByte(t *testing.T) {
	e := NewDefault()
	input := "contact alice@example.com at /home/alice/project and card 4111 1111 1111 1111"
	masked := e.Mask(input)
	dec := e.StreamDecoder()
	var out strings.Builder
	for i := 0; i < len(masked); i++ {
		out.WriteString(dec.Write(masked[i : i+1]))
	}
	out.WriteString(dec.Flush())
	if out.String() != input {
		t.Errorf("stream decode = %q, want %q", out.String(), input)
	}
}

func Test_ConcurrentMaskAndUnmask(t *testing.T) {
	e := NewDefault()
	const workers = 8
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				in := "mail alice@example.com path /home/alice/file.txt"
				m := e.Mask(in)
				if strings.Contains(m, "alice@example.com") {
					t.Errorf("concurrent mask leaked email: %q", m)
				}
				if got := e.Unmask(m); got != in {
					t.Errorf("concurrent roundtrip = %q", got)
				}
			}
		}()
	}
	wg.Wait()
}

func Test_PreviewValue(t *testing.T) {
	cases := []struct{ in, want string }{
		{"hunter2", "h***2"},
		{"4.666666666666667", "4***7"},
		{"abcd", "a***"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := PreviewValue(tc.in); got != tc.want {
			t.Errorf("PreviewValue(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func Test_EngineReplacementReadsVault(t *testing.T) {
	e := NewDefault()
	if _, ok := e.Replacement("hjb@isdffza.invalid"); ok {
		t.Fatalf("unknown value has a replacement")
	}
	masked := e.Mask("mail hjb@isdffza.invalid")
	repl, ok := e.Replacement("hjb@isdffza.invalid")
	if !ok || repl == "" || repl == "hjb@isdffza.invalid" || !strings.Contains(masked, repl) {
		t.Fatalf("Replacement = %q, %v (masked %q)", repl, ok, masked)
	}
	if got, ok := e.UnmaskValue(repl); !ok || got != "hjb@isdffza.invalid" {
		t.Fatalf("UnmaskValue = %q, %v", got, ok)
	}
}

func Test_DetectKindForMarkers(t *testing.T) {
	e := NewDefault()
	m := DefaultMarkers()
	marked := e.Mask(m.Prefix + "alice@example.com" + m.Close)
	var found bool
	for _, ent := range e.Entities() {
		if ent.Type == detect.KindEmail {
			found = true
		}
	}
	if !found {
		t.Errorf("explicit marker kind detection failed for %q", marked)
	}
}

// Test_KeepRuleFallsBackToPlaceholder pins the bounded surrogate retry: a
// custom template with the "keep" rule can never produce a value different
// from the source, so the engine must fall back to an opaque placeholder
// instead of looping forever.
func Test_KeepRuleFallsBackToPlaceholder(t *testing.T) {
	lib := detect.Library{Version: 1, Templates: []detect.Template{{
		ID:      "keep-rule",
		Kind:    "CUSTOM",
		Pattern: "KEEP-([A-Za-z0-9]+)",
		Capture: &detect.Capture{},
		Replace: transform.Rule{Kind: "keep"},
	}}}
	capture := detect.Capture{}
	if err := capture.UnmarshalJSON([]byte("1")); err != nil {
		t.Fatal(err)
	}
	lib.Templates[0].Capture = &capture
	e, err := NewChecked(Options{Enabled: true, Library: &lib})
	if err != nil {
		t.Fatalf("NewChecked: %v", err)
	}
	out := e.Mask("value KEEP-abc123 end")
	if strings.Contains(out, "abc123") || !strings.Contains(out, "__WE_") {
		t.Errorf("keep rule did not fall back to placeholder: %q", out)
	}
	if got := e.Unmask(out); got != "value KEEP-abc123 end" {
		t.Errorf("keep rule unmask = %q", got)
	}
}

// Test_SurrogateDoesNotContainSourceValue guards against a surrogate that
// embeds the raw source value (for example an IPv6 address already inside the
// documentation range sharing the reserved prefix).
func Test_SurrogateDoesNotContainSourceValue(t *testing.T) {
	e := NewDefault()
	for _, in := range []string{
		"2001:db8::1",
		"192.0.2.10",
		"K1A 0B1",
	} {
		out := e.Mask(in)
		if out == in {
			t.Errorf("value was not masked: %q", in)
			continue
		}
		if strings.Contains(out, in) {
			t.Errorf("surrogate %q contains the source value %q", out, in)
		}
		if got := e.Unmask(out); got != in {
			t.Errorf("unmask(%q) = %q", out, got)
		}
	}
}

// Test_InternationalAddressSurrogates pins the UK, European and Russian
// region address templates: the whole address is masked, structural words
// stay and Unmask restores the source.
func Test_InternationalAddressSurrogates(t *testing.T) {
	e := NewDefault()
	cases := []struct{ in, keep string }{
		{"10 Downing Street, London, SW1A 2AA", "Street"},
		{"Unter den Linden 1, 10117 Berlin", ","},
		{"Московская обл., г. Химки, ул. Ленина, д. 5", "обл."},
	}
	for _, tc := range cases {
		out := e.Mask(tc.in)
		if out == tc.in {
			t.Errorf("address was not masked: %q", tc.in)
			continue
		}
		if strings.Contains(out, tc.in) || strings.Contains(out, "London") || strings.Contains(out, "Berlin") || strings.Contains(out, "Ленина") || strings.Contains(out, "Химки") {
			t.Errorf("address surrogate leaks source data: %q -> %q", tc.in, out)
		}
		if !strings.Contains(out, tc.keep) {
			t.Errorf("address structure %q lost: %q -> %q", tc.keep, tc.in, out)
		}
		if got := e.Unmask(out); got != tc.in {
			t.Errorf("address unmask = %q, want %q", got, tc.in)
		}
	}
}

// EOF: "engine_test.go"
