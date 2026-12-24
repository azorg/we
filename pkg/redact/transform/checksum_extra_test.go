// File: "checksum_extra_test.go"

package transform

import "testing"

func Test_ExtraChecksums(t *testing.T) {
	vin := "1M8GDM9AXKP042788"
	if !ValidVINFormat(vin) || !ValidVINChecksum(vin) {
		t.Errorf("valid VIN rejected: %q", vin)
	}
	if ValidVINChecksum("1M8GDM9AXKP042789") {
		t.Errorf("bad VIN checksum accepted")
	}
	if ValidVINFormat("1M8GDM9AXKP04278I") {
		t.Errorf("VIN with I accepted")
	}
	if !ValidCNID("11010519491231002X") {
		t.Errorf("valid CN ID rejected")
	}
	if ValidCNID("11010519491231002A") {
		t.Errorf("invalid CN ID accepted")
	}
	if !ValidUSCC("91110108551378519H") {
		t.Errorf("valid USCC rejected")
	}
	if ValidUSCC("91110108551378519A") {
		t.Errorf("invalid USCC accepted")
	}
	if !ValidUSABA("021000021") {
		t.Errorf("valid ABA rejected")
	}
	if ValidUSABA("021000022") {
		t.Errorf("invalid ABA accepted")
	}
	if !ValidJPMyNumber("123456789018") {
		t.Errorf("valid My Number rejected")
	}
	if ValidJPMyNumber("123456789019") {
		t.Errorf("invalid My Number accepted")
	}
	if !ValidJPCorporateNumber("7123456789012") {
		t.Errorf("valid Corporate Number rejected")
	}
	if ValidJPCorporateNumber("8123456789012") {
		t.Errorf("invalid Corporate Number accepted")
	}
}

func Test_ExtraChecksumRepair(t *testing.T) {
	cases := []struct {
		rule Rule
		in   string
		ok   func(string) bool
	}{
		{Rule{Kind: KindChars, Checksum: ChecksumVIN, Classes: map[string]string{"0-9": "0-9", "A-HJ-NPR-Z": "A-HJ-NPR-Z"}}, "1M8GDM9AXKP042788", ValidVINChecksum},
		{Rule{Kind: KindChars, Checksum: ChecksumCNID}, "110105194912310021", ValidCNID},
		{Rule{Kind: KindChars, Checksum: ChecksumUSCC, Classes: map[string]string{"0-9": "0-9", "A-HJ-NPQRTUWXY": "A-HJ-NPQRTUWXY"}}, "91110108551378519A", ValidUSCC},
		{Rule{Kind: KindChars, Checksum: ChecksumUSABA, Classes: map[string]string{"0-9": "0-9"}}, "021000022", ValidUSABA},
		{Rule{Kind: KindChars, Checksum: ChecksumJPMyNumber, Classes: map[string]string{"0-9": "0-9"}}, "123456789019", ValidJPMyNumber},
		{Rule{Kind: KindChars, Checksum: ChecksumJPCorporate, Classes: map[string]string{"0-9": "0-9"}}, "8123456789012", ValidJPCorporateNumber},
	}
	for _, tc := range cases {
		c, err := Compile(tc.rule, "TEST")
		if err != nil {
			t.Fatalf("Compile %q: %v", tc.rule.Checksum, err)
		}
		for i := 0; i < 20; i++ {
			out := c.Apply(tc.in, Context{Kind: "TEST", Seq: i + 1, Nonce: []byte("test-nonce")})
			if !tc.ok(out) {
				t.Fatalf("%s repair produced invalid value %q", tc.rule.Checksum, out)
			}
		}
	}
}

func Test_ExtraChecksumEdgeCases(t *testing.T) {
	if !ValidVINFormat("1m8gdm9axkp042788") {
		t.Error("lowercase VIN should normalize")
	}
	if ValidVINChecksum("bad") || ValidCNID("bad") || ValidUSCC("bad") || ValidUSABA("bad") || ValidJPMyNumber("bad") || ValidJPCorporateNumber("bad") {
		t.Error("short values must be rejected")
	}
	if ValidUSCC("91110108551378519!") || ValidUSCC("91110108551378519") {
		t.Error("bad USCC accepted")
	}
	if ValidCNID("11010519491231002") || ValidCNID("1101051949123100AX") {
		t.Error("bad CN ID accepted")
	}
	if ValidUSABA("02100002A") || ValidJPMyNumber("12345678901A") || ValidJPCorporateNumber("712345678901A") {
		t.Error("non-digits accepted")
	}
	for _, tc := range []struct {
		name string
		rule Rule
		in   string
	}{
		{"vin-short", Rule{Kind: KindChars, Checksum: ChecksumVIN}, "short"},
		{"cn-short", Rule{Kind: KindChars, Checksum: ChecksumCNID}, "short"},
		{"uscc-bad-char", Rule{Kind: KindChars, Checksum: ChecksumUSCC}, "91110108551378519!"},
		{"aba-short", Rule{Kind: KindChars, Checksum: ChecksumUSABA}, "123"},
		{"my-short", Rule{Kind: KindChars, Checksum: ChecksumJPMyNumber}, "123"},
		{"corp-short", Rule{Kind: KindChars, Checksum: ChecksumJPCorporate}, "123"},
	} {
		c, err := Compile(tc.rule, "TEST")
		if err != nil {
			t.Fatalf("%s compile: %v", tc.name, err)
		}
		_ = c.Apply(tc.in, Context{Kind: "TEST", Seq: 1, Nonce: []byte("n")})
	}
}

// EOF: "checksum_extra_test.go"
