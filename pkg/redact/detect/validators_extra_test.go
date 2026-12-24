// File: "validators_extra_test.go"

package detect

import "testing"

func Test_ExtraValidators(t *testing.T) {
	if !validUSSSN("123-45-6789") || validUSSSN("000-45-6789") || validUSSSN("666-45-6789") || validUSSSN("900-45-6789") || validUSSSN("123-00-6789") || validUSSSN("123-45-0000") || validUSSSN("123456789") {
		t.Error("SSN validator mismatch")
	}
	if !validUSEIN("12-3456789") || validUSEIN("00-3456789") || validUSEIN("07-3456789") || validUSEIN("12-345678") {
		t.Error("EIN validator mismatch")
	}
	if !validUSITIN("900-70-1234") || validUSITIN("800-70-1234") || validUSITIN("900-40-1234") || validUSITIN("900-70-123") {
		t.Error("ITIN validator mismatch")
	}
	if !validPhoneNANP("(415) 555-2671") || !validPhoneNANP("+1 415-555-2671") || validPhoneNANP("(115) 555-2671") || validPhoneNANP("415-155-2671") || validPhoneNANP("415-555") {
		t.Error("NANP validator mismatch")
	}
	if !validCNPhone("+86 13800138000") || !validCNPhone("8613800138000") || !validCNPhone("13800138000") || validCNPhone("12800138000") || validCNPhone("abc") {
		t.Error("CN phone validator mismatch")
	}
	if !validJPPhone("03-1234-5678") || !validJPPhone("090-1234-5678") || validJPPhone("3-1234-5678") || validJPPhone("123") {
		t.Error("JP phone validator mismatch")
	}
	if !validSerialValue("AB123-CD456") || !validSerialValue("123456") || validSerialValue("ABCDEF") || validSerialValue("12-3") || validSerialValue("bad value") {
		t.Error("serial validator mismatch")
	}
	if !validRUDriver("12 34 567890") || !validRUDriver("1234567890") || validRUDriver("12 34 56789") || validRUDriver("ab cd efghij") {
		t.Error("RU driver validator mismatch")
	}
	if !validOMS("1234567890123456") || validOMS("1234") || validOMS("123456789012345a") {
		t.Error("OMS validator mismatch")
	}
	if !validDigitsN(2)("12") || validDigitsN(2)("1") || validDigitsN(2)("1a") {
		t.Error("digitsN validator mismatch")
	}
	if !validPKIContext("Subject: CN=Alice", 10, 15) || validPKIContext("CN=Alice", 3, 8) {
		t.Error("PKI context mismatch")
	}
	if !validSANContext("Subject Alternative Name: DNS:example.com", 30, 41) || validSANContext("DNS:example.com", 4, 15) {
		t.Error("SAN context mismatch")
	}
}

func Test_ExtraValidatorNamesRegistered(t *testing.T) {
	names := map[string]bool{}
	for _, n := range ValidatorNames() {
		names[n] = true
	}
	for _, n := range []string{"vin_format", "vin", "cnid", "uscc", "us_aba", "jp_my_number", "jp_corp_number", "us_ssn", "us_ein", "us_itin", "phone_nanp", "cn_phone", "jp_phone", "serial_value", "ru_driver", "oms", "digits16", "digits9", "pki_context", "san_context"} {
		if !names[n] {
			t.Errorf("validator %q not registered", n)
		}
	}
}

// EOF: "validators_extra_test.go"
