// File: "cmdline_test.go"

package tui

import (
	"strings"
	"testing"
)

func TestSplitCommandFieldsQuotedArgs(t *testing.T) {
	cases := []struct {
		line string
		want []string
	}{
		{
			line: `/permissions allow write '**' --scope project`,
			want: []string{"/permissions", "allow", "write", "**", "--scope", "project"},
		},
		{
			line: `/permissions allow edit "**" --scope project`,
			want: []string{"/permissions", "allow", "edit", "**", "--scope", "project"},
		},
		{
			line: `/model opencode-go/deepseek-v4.1-flash`,
			want: []string{"/model", "opencode-go/deepseek-v4.1-flash"},
		},
	}
	for _, tc := range cases {
		got := splitCommandFields(tc.line)
		if strings.Join(got, "\x00") != strings.Join(tc.want, "\x00") {
			t.Errorf("splitCommandFields(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

// EOF: "cmdline_test.go"
