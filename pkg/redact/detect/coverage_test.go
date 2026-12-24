// File: "coverage_test.go"

package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/redact/transform"
)

func Test_CaptureJSON(t *testing.T) {
	c := Capture{set: true, group: 1}
	if err := json.Unmarshal([]byte(`null`), &c); err != nil || c != (Capture{}) {
		t.Errorf("Unmarshal null = (%+v, %v), want (zero capture, nil)", c, err)
	}
	for _, tc := range []struct {
		input, output string
		group         int
		name          string
	}{
		{`0`, `0`, 0, ""},
		{`64`, `64`, 64, ""},
		{`" part "`, `"part"`, 0, "part"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			c := Capture{set: true, group: 1}
			if err := json.Unmarshal([]byte(tc.input), &c); err != nil {
				t.Fatalf("Unmarshal = %v, want nil", err)
			}
			if group, name, set := c.Group(), c.Name(), c.IsSet(); group != tc.group || name != tc.name || !set {
				t.Errorf("capture = (%d, %q, %t), want (%d, %q, true)", group, name, set, tc.group, tc.name)
			}
			if out, err := json.Marshal(c); string(out) != tc.output || err != nil {
				t.Errorf("Marshal = (%q, %v), want (%q, nil)", out, err, tc.output)
			}
		})
	}
	for _, tc := range []struct{ input, msg string }{
		{`" "`, "detect: invalid capture name"},
		{`true`, "detect: capture must be a group number or name"},
		{`-1`, "detect: capture group index is out of range"},
		{`65`, "detect: capture group index is out of range"},
	} {
		var c Capture
		err := json.Unmarshal([]byte(tc.input), &c)
		if err == nil || err.Error() != tc.msg || c != (Capture{}) {
			t.Errorf("Unmarshal %q = (%+v, %v), want (zero capture, %q)", tc.input, c, err, tc.msg)
		}
	}
}

func Test_LoadLibraryValidationErrors(t *testing.T) {
	for _, tc := range []struct{ data, format, msg string }{
		{`{"version":-1}`, "json", "detect: unsupported library version"},
		{`{"templates":[{"id":"bad id","kind":"X","pattern":"a"}]}`, "json", "detect: invalid template id"},
		{`{"templates":[{"id":"x","kind":"X","dictionary":"bad name"}]}`, "json", "detect: invalid template dictionary name"},
		{`{"templates":[{"id":"x","kind":"X","words":[""]}]}`, "json", "detect: invalid template word"},
		{`{"templates":[{"id":"x","kind":"X","pattern":"a","context":{"window":-1}}]}`, "json", "detect: invalid context window"},
		{`{"dictionaries":{"bad name":["word"]}}`, "json", "detect: invalid dictionary name"},
		{`{"dictionaries":{"sample":[""]}}`, "json", "detect: invalid dictionary word"},
		{`{} {}`, "json", "detect: trailing content after library"},
		{strings.Repeat(" ", MaxLibraryBytes+1), "yaml", "detect: library is too large"},
		{"X\t\t1", "txt", "detect: invalid pattern in txt template line 1"},
		{"X\t(a)\t65", "txt", "detect: invalid capture in txt template line 1"},
		{"X\t(a)\tbad!", "txt", "detect: invalid capture in txt template line 1"},
	} {
		t.Run(tc.msg, func(t *testing.T) {
			got, err := Load([]byte(tc.data), tc.format)
			if !reflect.DeepEqual(got, Library{}) || err == nil || err.Error() != tc.msg {
				t.Errorf("Load = (%+v, %v), want (zero library, %q)", got, err, tc.msg)
			}
		})
	}
}

func Test_LoadTXTNamedCaptureAndValidators(t *testing.T) {
	got, err := Load([]byte("CUSTOM\tID:(?P<part>[0-9]+)\tpart\tdigits\t us_zip, ,numeric_context\n"), "txt")
	want := Library{Version: EmbeddedVersion, Name: "txt", Templates: []Template{{
		ID: "txt-1", Kind: "CUSTOM", Pattern: `ID:(?P<part>[0-9]+)`,
		Capture: &Capture{set: true, name: "part"}, Replace: transform.Rule{Kind: transform.KindDigits},
		Validators: []string{"us_zip", "numeric_context"},
	}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Load TXT = (%+v, %v), want (%+v, nil)", got, err, want)
	}
}

func Test_WriteEmbeddedYAMLAndLoadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "templates.custom")
	if err := WriteEmbeddedYAML(path); err != nil {
		t.Fatalf("WriteEmbeddedYAML = %v, want nil", err)
	}
	data, err := os.ReadFile(path)
	if want := EmbeddedYAML(); err != nil || want == "" || string(data) != want {
		t.Fatalf("embedded YAML dump: got %d bytes and error %v, want %d matching bytes", len(data), err, len(want))
	}
	got, err := LoadFile(path)
	if want := Embedded(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("LoadFile of dumped YAML with custom suffix: got %d templates and error %v, want matching library with %d templates", len(got.Templates), err, len(want.Templates))
	}
	if err := WriteEmbeddedYAML(dir); err == nil || err.Error() != "detect: templates path must be a regular file" {
		t.Errorf("WriteEmbeddedYAML into a directory = %v, want non-regular-file error", err)
	}
	if lib, err := LoadFile(filepath.Join(dir, "missing")); !reflect.DeepEqual(lib, Library{}) || err == nil || err.Error() != "detect: cannot stat library file" {
		t.Errorf("LoadFile of missing file = (%+v, %v), want zero library and stat error", lib, err)
	}
	large := filepath.Join(dir, "large.yaml")
	if err := os.WriteFile(large, make([]byte, MaxLibraryBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if lib, err := LoadFile(large); !reflect.DeepEqual(lib, Library{}) || err == nil || err.Error() != "detect: library file is too large" {
		t.Errorf("LoadFile of oversized file = (%+v, %v), want zero library and size error", lib, err)
	}
}

func Test_DomainValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"Sub-2.Example.org.", true}, {"", false}, {"example", false},
		{"name@example.org", false}, {"example.org/path", false}, {"example.c", false},
		{"example.c0m", false}, {"sample." + strings.Repeat("z", 8), false}, {"report.pdf", false},
		{"bad..org", false}, {"-bad.org", false}, {"bad-.org", false}, {"bad_name.org", false},
		{strings.Repeat("a", MaxDomainLabelLen+1) + ".org", false},
	} {
		if got := validDomain(tc.name); got != tc.want {
			t.Errorf("validDomain(%q) = %t, want %t", tc.name, got, tc.want)
		}
	}
}

func Test_DomainContextDistinguishesCodeAndProse(t *testing.T) {
	for _, tc := range []struct {
		prefix, domain, suffix string
		want                   bool
	}{
		{"", "example.org", "", true},
		{"See ", "example.org", ".\nnext line", true},
		{"", "example.org", "_name", false},
		{"", "example.org", "-name", false},
		{"", "example.org", "()", false},
		{"", "example.org", ".more", false},
		{"x=", "example.org", "", false},
		{`site := "`, "example.org", `"`, true},
		{"", "self.example.org", "", false},
		{"", "a.org", "/docs", true},
		{"", "a.org", "", false},
		{"if (x) use ", "example.org", "", false},
		{"site := ", "example.org", "", false},
		{"return\t", "example.org", "", false},
		{strings.Repeat("x", DomainContextPrefix) + " return ", "example.org", "", false},
	} {
		input := tc.prefix + tc.domain + tc.suffix
		if got := validDomainContext(input, len(tc.prefix), len(tc.prefix)+len(tc.domain)); got != tc.want {
			t.Errorf("validDomainContext(%q, domain %q) = %t, want %t", input, tc.domain, got, tc.want)
		}
	}
}

func Test_UserContextDistinguishesDecoratorsAndMentions(t *testing.T) {
	for _, tc := range []struct {
		prefix, suffix string
		want           bool
	}{
		{"Talk to ", "(today)", true}, {"", "", true}, {"", " replied", true},
		{"", "()\ndef f():", false}, {"file:7: ", "()", false}, {"file 7 ", "()", false},
		{"source | ", "\n@other", false}, {"\n", "\nclass C:", false},
		{"\n", "\nasync def f():", false}, {"\n", "\ndef f():\n  pass", false},
		{"\n", "\nordinary prose\nmore prose", true},
	} {
		const mention = "@sample"
		input := tc.prefix + mention + tc.suffix
		if got := validUserContext(input, len(tc.prefix), len(tc.prefix)+len(mention)); got != tc.want {
			t.Errorf("validUserContext(%q) = %t, want %t", input, got, tc.want)
		}
	}
}

func Test_SyntaxValidators(t *testing.T) {
	for _, suite := range []struct {
		name           string
		validate       func(string) bool
		accept, reject []string
	}{
		{"email domain", validEmailDomain, []string{"sample.org"}, []string{"", "a@b.org", "a/b.org", "a..org", "localhost", "a.c", "a.c0m", "-a.org", "a-.org"}},
		{"SWIFT", validSWIFT, []string{"TESTGB2L", "TESTGB2LXXX"}, []string{"TESTGB2", "TESTGB2LXX", "testGB2L", "TESTGB-L"}},
		{"US ZIP", validUSZip, []string{"00000", "00000-0000"}, []string{"0000", "0000A", "00000+0000", "0000A-0000", "00000-000A"}},
		{"UUID", validUUID, []string{"00112233-4455-6677-8899-aabbccddeeff"}, []string{"short", "00112233_4455-6677-8899-aabbccddeeff", "00112233-4455-6677-8899-aabbccddeefg", "00112233-4455-0677-8899-aabbccddeeff", "00112233-4455-6677-0899-aabbccddeeff"}},
		{"IPv4", validIPv4, []string{"192.0.2.1"}, []string{"192.0.2.1 ", "192.0.2.256", "2001:db8:0:0:0:0:0:1", "::ffff:192.0.2.1"}},
		{"IPv6", validIPv6, []string{"2001:db8::1"}, []string{"192.0.2.1", "2001:db8::1 ", "2001:db8::xyz"}},
		{"MAC", validMAC, []string{"02:00:00:00:00:01"}, []string{"02:00:00:00:00:zz", "02:00:00:00:00:00:00:01"}},
	} {
		t.Run(suite.name, func(t *testing.T) {
			for _, value := range suite.accept {
				if !suite.validate(value) {
					t.Errorf("%q rejected, want accepted", value)
				}
			}
			for _, value := range suite.reject {
				if suite.validate(value) {
					t.Errorf("%q accepted, want rejected", value)
				}
			}
		})
	}
}

// EOF: "coverage_test.go"
