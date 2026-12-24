// File: "templates_extra_test.go"

package redact

import (
	"strings"
	"testing"

	"github.com/azorg/we/pkg/redact/transform"
)

func Test_ExtraTemplatesMaskAndRoundTrip(t *testing.T) {
	e := NewDefault()
	cases := []struct {
		name    string
		input   string
		raw     string
		check   func(masked string) bool
		keepAll bool
	}{
		{"vin-context", "VIN: 1M8GDM9AXKP042788", "1M8GDM9AXKP042788", func(m string) bool {
			v := strings.TrimSpace(strings.TrimPrefix(m, "VIN:"))
			return transform.ValidVINChecksum(v)
		}, false},
		{"vin-bare", "vehicle 1M8GDM9AXKP042788 ok", "1M8GDM9AXKP042788", func(m string) bool {
			v := strings.Fields(m)[1]
			return transform.ValidVINChecksum(v)
		}, false},
		{"cn-id", "id 11010519491231002X ok", "11010519491231002X", func(m string) bool {
			return transform.ValidCNID(strings.Fields(m)[1])
		}, false},
		{"uscc", "USCC 91110108551378519H ok", "91110108551378519H", func(m string) bool {
			return transform.ValidUSCC(strings.Fields(m)[1])
		}, false},
		{"jp-my", "My Number 123456789018 ok", "123456789018", func(m string) bool {
			return transform.ValidJPMyNumber(strings.Fields(m)[2])
		}, false},
		{"jp-corp", "法人番号 7123456789012 ok", "7123456789012", func(m string) bool {
			return transform.ValidJPCorporateNumber(strings.Fields(m)[1])
		}, false},
		{"ssn", "SSN 123-45-6789 ok", "123-45-6789", nil, false},
		{"ein", "EIN 12-3456789 ok", "12-3456789", nil, false},
		{"itin", "ITIN 900-70-1234 ok", "900-70-1234", nil, false},
		{"us-phone", "call (415) 555-2671 now", "(415) 555-2671", nil, false},
		{"us-aba", "routing 021000021 ok", "021000021", func(m string) bool {
			return transform.ValidUSABA(strings.Fields(m)[1])
		}, false},
		{"cn-phone", "phone +86 13800138000 ok", "13800138000", nil, false},
		{"jp-phone", "tel 03-1234-5678 ok", "03-1234-5678", nil, false},
		{"oms-ru", "полис ОМС 1234567890123456", "1234567890123456", nil, false},
		{"driver-ru", "водительское удостоверение 12 34 567890", "12 34 567890", nil, false},
		{"vehicle-doc-ru", "СТС 12 АБ 123456", "12 АБ 123456", nil, false},
		{"serial", "Serial: AB123-CD456", "AB123-CD456", nil, false},
		{"imei", "IMEI: 490154203237518", "490154203237518", nil, false},
		{"pki-dn", "Subject: CN=Alice, O=Example, L=Moscow, ST=Region, emailAddress=alice@example.com", "Alice", nil, false},
		{"pki-dn-email", "Subject: CN=Alice, O=Example, L=Moscow, ST=Region, emailAddress=alice@example.com", "alice@example.com", nil, false},
		{"pki-san", "Subject Alternative Name: DNS:example.com, IP Address:192.0.2.10, email:alice@example.com, URI:https://example.com/x", "example.com", nil, false},
		{"pki-san-ip", "Subject Alternative Name: DNS:example.com, IP Address:192.0.2.10", "192.0.2.10", nil, false},
		{"pki-serial", "Serial Number: 01:AB:CD:EF", "01:AB:CD:EF", nil, false},
		{"pki-fingerprint", "SHA256 Fingerprint: AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89", "AB:CD:EF:01:23:45:67:89", nil, false},
		{"ssh-key-fields", "Principals: alice@example.com, bob", "alice@example.com", nil, false},
		{"ssh-public-key", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFakeKeyMaterialForTestingOnly1234567890 user@laptop", "AAAAC3NzaC1lZDI1NTE5AAAAIFakeKeyMaterialForTestingOnly1234567890", nil, false},
		{"ssh-key-comment", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFakeKeyMaterialForTestingOnly1234567890 user@laptop", "user@laptop", nil, false},
		{"ssh-target", "ssh admin@bastion", "admin@bastion", nil, false},
		{"scp-target", "scp file user@host:/tmp/path", "user@host", nil, false},
		{"rsync-target", "rsync -av deploy@10.0.0.5:/src /dst", "deploy@10.0.0.5", nil, false},
		{"ssh-ipv6", "ssh user@[2001:db8::1]", "user@[2001:db8::1]", nil, false},
		{"git-target", "git clone git@github.com:org/repo.git", "git@github.com", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			masked := e.Mask(tc.input)
			if strings.Contains(masked, tc.raw) {
				t.Fatalf("raw value not masked: %q", masked)
			}
			if tc.check != nil && !tc.check(masked) {
				t.Fatalf("masked value failed shape/checksum check: %q", masked)
			}
			if got := e.Unmask(masked); got != tc.input {
				t.Fatalf("Unmask(Mask) = %q, want %q", got, tc.input)
			}
		})
	}
}

func Test_ExtraTemplatesNegativeControls(t *testing.T) {
	e := NewDefault()
	inputs := []string{
		"func main() { O=1; CN=2; ST=3 }",
		"serial: ABCDEF",         // no digit
		"serial: 12-34",          // too short
		"000-45-6789",            // invalid SSN
		"12-3456789",             // no EIN keyword
		"1M8GDM9AXKP04278",       // too short VIN
		"VIN: 1M8GDM9AXKP04278I", // invalid alphabet
		"11010519491231002A",     // invalid CN checksum/format
		"2026-12-24 12:34:56",
		"deadbeefdeadbeefdeadbeefdeadbeef",
		"ORDER 1234567890123456", // bare 16 digits without OMS context
		"plain user@host text",   // no ssh command context
		"authorized_keys",
	}
	for _, input := range inputs {
		if got := e.Mask(input); got != input {
			t.Errorf("false positive for %q: %q", input, got)
		}
	}
}

// EOF: "templates_extra_test.go"
