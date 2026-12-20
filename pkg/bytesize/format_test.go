// File: "format_test.go"

package bytesize

import "testing"

func TestFormatUint(t *testing.T) {
	cases := []struct {
		in   uint64
		want string
	}{
		{0, "0 B"},
		{1, "1 B"},
		{512, "512 B"},
		{1023, "1023 B"},
		{1024, "1.00 K"},
		{1536, "1.50 K"},
		{130 * 1024, "130.00 K"},
		{1024 * 1024, "1.00 M"},
		{1024*1024 + 512*1024, "1.50 M"},
		{1024 * 1024 * 1024, "1.00 G"},
		{1 << 40, "1.00 T"},
		{1 << 50, "1.00 P"},
		{1 << 60, "1.00 E"},
		{1024*1024 - 1, "1.00 M"},
	}
	for _, tc := range cases {
		if got := FormatUint(tc.in); got != tc.want {
			t.Errorf("FormatUint(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatSigned(t *testing.T) {
	if got := Format(-1536); got != "-1.50 K" {
		t.Errorf("Format(-1536) = %q", got)
	}
	if got := Format(0); got != "0 B" {
		t.Errorf("Format(0) = %q", got)
	}
}

// EOF: "format_test.go"
