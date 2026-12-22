// File: "preview_test.go"

package redact

import (
	"strings"
	"testing"
)

// TestPreviewValue pins the masked hint shown in interactive redaction prompts
// (BUG 0063): first/last rune kept, middle replaced, raw value never exposed.
func TestPreviewValue(t *testing.T) {
	cases := []struct {
		value string
		want  string
	}{
		{"hunter2", "h***2"},
		{"4.666666666666667", "4***7"},
		{"abcd", "a***"},
		{"abc", "a***"},
		{"a", "a***"},
		{"", ""},
		{"line\nbreak", "l***k"},
	}
	for _, tc := range cases {
		got := PreviewValue(tc.value)
		if got != tc.want {
			t.Errorf("PreviewValue(%q) = %q, want %q", tc.value, got, tc.want)
		}
		if len(tc.value) > 1 && strings.Contains(got, tc.value) {
			t.Errorf("PreviewValue(%q) leaked the raw value: %q", tc.value, got)
		}
		if got != "" && tc.value != "" && got == tc.value {
			t.Errorf("PreviewValue(%q) returned the raw value", tc.value)
		}
	}
}

// EOF: "preview_test.go"
