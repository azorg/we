// File: "false_positive_test.go"

package redact

import (
	"fmt"
	"strings"
	"testing"
)

// Test_FloatNotMaskedAsCard documents a false positive (BUG 0062):
// a floating-point number whose decimal expansion happens to satisfy the
// Luhn checksum is misclassified as a credit card. This aborts non-interactive
// runs under redaction policy "ask" (fail closed with no approver).
func Test_FloatNotMaskedAsCard(t *testing.T) {
	e := NewDefault()

	// 14/3 == 4.666... — the 15-digit fractional part passes Luhn.
	value := fmt.Sprintf("%v", 14.0/3.0)
	line := "running_average => [" + value + "]"
	masked := e.Mask(line)

	if strings.Contains(masked, "CARD") {
		t.Fatalf("float %q was masked as CARD (false positive): %q", value, masked)
	}
}

// Test_CommonFloatsNotMasked guards the numeric detectors (CARD/INN/BANK)
// against matching digit runs inside ordinary decimal literals.
func Test_CommonFloatsNotMasked(t *testing.T) {
	e := NewDefault()
	values := []string{
		fmt.Sprintf("%v", 1.0/3.0),
		fmt.Sprintf("%v", 2.0/3.0),
		fmt.Sprintf("%v", 14.0/3.0),
		fmt.Sprintf("%v", 22.0/7.0),
		fmt.Sprintf("%.12f", 0.123456789012),
	}
	for _, v := range values {
		masked := e.Mask("ratio => " + v)
		for _, kind := range []string{"CARD", "INN", "BANK"} {
			if strings.Contains(masked, kind) {
				t.Fatalf("float %q masked as %s (false positive): %q", v, kind, masked)
			}
		}
	}
}

// Test_NumericLiteralContext pins the context check shared by the numeric
// detectors (CARD/INN/BANK): digit runs inside decimals, exponents and hex
// literals are rejected, standalone numbers stay eligible.
func Test_NumericLiteralContext(t *testing.T) {
	cases := []struct {
		text  string
		start int
		end   int
		want  bool
	}{
		{"4.666666666666667", 2, 17, false},
		{"6666666666666.5", 0, 13, false},
		{"1e123456789012345", 2, 17, false},
		{"0x123456789012345", 2, 17, false},
		{"card 4111111111111111 ok", 5, 21, true},
		{"4111111111111111", 0, 16, true},
	}
	for _, tc := range cases {
		if got := validNumericContext(tc.text, tc.start, tc.end); got != tc.want {
			t.Errorf("validNumericContext(%q, %d, %d) = %v, want %v", tc.text, tc.start, tc.end, got, tc.want)
		}
	}
}

// Test_CodeAssignmentNotPassword is the BUG 0063 regression for the
// keyword-assignment detectors (PASSWORD/SECRET/LOGIN): a code expression
// such as "pwd = getcwd()" is not a credential and must not trigger an ask.
func Test_CodeAssignmentNotPassword(t *testing.T) {
	e := NewDefault()
	inputs := []string{
		"pwd = getcwd()",
		"pwd:=os.Getwd()",
		"password = getpass.getpass()",
		`password = os.environ["APP_PASSWORD"]`,
		"pwd=$PWD",
		"password: ${DB_PASSWORD}",
		"password = $(cat /run/secrets/pw)",
		"password=`cat /run/secrets/pw`",
		"pass = getpass.getpass()",
		"login = current_user()",
		`token = os.environ["TOKEN"]`,
		"api_key = config.get('api_key')",
	}
	for _, in := range inputs {
		for _, c := range e.ScanCandidates(in) {
			switch c.Kind {
			case "PASSWORD", "SECRET", "LOGIN":
				t.Errorf("%q classified %s=%q (code expression false positive)", in, c.Kind, c.Value)
			}
		}
	}
}

// Test_PasswordLiteralStillDetected guards against over-rejecting: literal
// credentials (including quoted values with punctuation) stay candidates.
func Test_PasswordLiteralStillDetected(t *testing.T) {
	e := NewDefault()
	cases := []struct {
		text string
		kind string
		want string
	}{
		{"password: hunter2", "PASSWORD", "hunter2"},
		{"passwd = s3cret-pass", "PASSWORD", "s3cret-pass"},
		{"pwd: abc123", "PASSWORD", "abc123"},
		{"пароль: секрет", "PASSWORD", "секрет"},
		{`password: "p@ss(word)"`, "PASSWORD", "p@ss(word)"},
		{"login: alice_login", "LOGIN", "alice_login"},
	}
	for _, tc := range cases {
		found := false
		for _, c := range e.ScanCandidates(tc.text) {
			if c.Kind == tc.kind && c.Value == tc.want {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: missing candidate %s=%q in %+v", tc.text, tc.kind, tc.want, e.ScanCandidates(tc.text))
		}
	}
}

// Test_DecoratorNotMaskedAsUser guards BUG 0075: a Python decorator at the
// start of a line must not be classified as a @username mention.
func Test_DecoratorNotMaskedAsUser(t *testing.T) {
	e := NewDefault()
	for _, text := range []string{
		"@dataclass(frozen=True)\nclass Record:\n    id: int",
		"@property\ndef value(self):\n    return 1",
		"    @staticmethod\n    def helper():\n        pass",
		"@functools.cache\ndef f():\n    pass",
		"@pytest.mark.parametrize(\"x\", [1])\ndef test_x(x):\n    pass",
		"    15\t@dataclass(frozen=True)\n    16\tclass Record:\n    17\t    id: int",
		"reportlib/data.py:15:@dataclass(frozen=True)",
	} {
		if got := e.Mask(text); strings.Contains(got, "USER") {
			t.Fatalf("decorator masked as USER: %q -> %q", text, got)
		}
	}
	if got := e.Mask("contact @alice_handle please"); !strings.Contains(got, "USER") {
		t.Fatalf("@username mention was not masked: %q", got)
	}
	if got := e.Mask("@alice_handle wrote this"); !strings.Contains(got, "USER") {
		t.Fatalf("@username at line start was not masked: %q", got)
	}
}

// Test_DecimalPairsNotMaskedAsGeo guards BUG 0075: pairs of long decimals in
// numeric list output are not geographic coordinates.
func Test_DecimalPairsNotMaskedAsGeo(t *testing.T) {
	e := NewDefault()
	texts := []string{
		"AssertionError: ([0.8571428571428571, -1.7142857142857142, 1.0])",
		"[-2.2857142857142856, -0.5714285714285714]",
		"values [5.333333333333333, 7.833333333333333]",
		"pair 12.3449999, 0.8999999999999999",
	}
	for _, text := range texts {
		if got := e.Mask(text); strings.Contains(got, "GEO") {
			t.Fatalf("decimal pair masked as GEO: %q -> %q", text, got)
		}
	}
	if got := e.Mask("geo: 55.7558, 37.6173"); !strings.Contains(got, "GEO") {
		t.Fatalf("coordinates were not masked: %q", got)
	}
}

// Test_HexDumpNotMaskedAsCard guards BUG 0075: a digit run inside a hex token
// (for example a .pyc header hex dump) is not a card number.
func Test_HexDumpNotMaskedAsCard(t *testing.T) {
	e := NewDefault()
	text := "pyc header: f30d0d0a000000000445296b20080000"
	if got := e.Mask(text); strings.Contains(got, "CARD") {
		t.Fatalf("hex dump digit run masked as CARD: %q", got)
	}
	if got := e.Mask("card: 4111 1111 1111 1111"); !strings.Contains(got, "CARD") {
		t.Fatalf("card number was not masked: %q", got)
	}
}

// Test_EscapedCodeNotMaskedAsPath guards BUG 0075: doubled backslashes of an
// escaped code string are not a Windows/UNC path, while escaped paths stay.
func Test_EscapedCodeNotMaskedAsPath(t *testing.T) {
	e := NewDefault()
	if got := e.Mask(`count("  a\\tb\\nc\\r\\nd  ")`); strings.Contains(got, "PATH") {
		t.Fatalf("escaped code masked as PATH: %q", got)
	}
	for _, text := range []string{`\\Users\\alice\\secret.txt`, `\\server\\share`} {
		if got := e.Mask(text); !strings.Contains(got, "PATH") {
			t.Fatalf("escaped path was not masked: %q -> %q", text, got)
		}
	}
}

// EOF: "false_positive_test.go"
