// File: "false_positive_test.go"

package redact

import (
	"fmt"
	"strings"
	"testing"
)

// Test_FloatNotMaskedAsCard documents a false positive (doc/ai/bugs/0062):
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

// EOF: "false_positive_test.go"
