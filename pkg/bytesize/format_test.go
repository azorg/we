// File: "format_test.go"

package bytesize

import "testing"

func TestFormatUint(t *testing.T) {
	cases := []struct {
		in   uint64
		want string
	}{
		{0, "0B"},
		{1, "1B"},
		{512, "512B"},
		{1023, "1023B"},
		{1024, "1.00K"},
		{1536, "1.50K"},
		{130 * 1024, "130.00K"},
		{1024 * 1024, "1.00M"},
		{1024*1024 + 512*1024, "1.50M"},
		{1024 * 1024 * 1024, "1.00G"},
		{1 << 40, "1.00T"},
		{1 << 50, "1.00P"},
		{1 << 60, "1.00E"},
		{1024*1024 - 1, "1.00M"},
	}
	for _, tc := range cases {
		if got := FormatUint(tc.in); got != tc.want {
			t.Errorf("FormatUint(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatSigned(t *testing.T) {
	if got := Format(-1536); got != "-1.50K" {
		t.Errorf("Format(-1536) = %q", got)
	}
	if got := Format(0); got != "0B" {
		t.Errorf("Format(0) = %q", got)
	}
}

// EOF: "format_test.go"
