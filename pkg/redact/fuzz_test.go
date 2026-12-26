// File: "fuzz_test.go"

package redact

import "testing"

// FuzzMaskRoundTrip checks that masking is reversible and idempotent for
// arbitrary text in both substitution styles (seeds run in normal test runs).
func FuzzMaskRoundTrip(f *testing.F) {
	seeds := []string{
		"mail alice@example.com",
		"ИНН 7707083890, паспорт 45 06 123456",
		"https://user:secret@example.com/path?token=abc",
		"/home/alice/project/file.txt",
		"",
		"plain text",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		if len(in) > 1024 {
			t.Skip()
		}
		for _, style := range []string{SurrogateStyle, PlaceholderStyle} {
			e := New(Options{Enabled: true, Style: style})
			masked := e.Mask(in)
			if got := e.Unmask(masked); got != in {
				t.Fatalf("style=%s Unmask(Mask(%q)) = %q", style, in, got)
			}
			if again := e.Mask(masked); again != masked {
				t.Fatalf("style=%s Mask is not idempotent: %q -> %q", style, masked, again)
			}
		}
	})
}

// EOF: "fuzz_test.go"
