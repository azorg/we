// File: "common_test.go"

package cliui

import "testing"

func TestCommonCompletion(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		values   []string
	}{
		{"/mo", "/model", []string{"/model", "/models", "/help"}},
		{"я", "ябло", []string{"яблоко", "яблоня"}},
		{"ab", "ab", []string{"ac", "ad"}},
		{"", "", []string{"ru", "en"}},
		{"a", "alpha", []string{"alpha"}},
		{"a", "a", []string{"aA", "aa"}},
	} {
		got := CommonCompletion(tc.in, tc.values)
		if got != tc.want || CommonCompletion(got, tc.values) != got {
			t.Errorf("%q: got %q, want stable %q", tc.in, got, tc.want)
		}
	}
}

// EOF: "common_test.go"
