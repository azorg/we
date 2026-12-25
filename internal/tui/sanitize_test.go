// File: "sanitize_test.go"

package tui

import (
	"strings"
	"testing"
)

func TestSanitizeStripsWholeAnsiSequences(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{
			name: "git diff colors",
			in:   "\x1b[38;5;244m+++ b/pkg/mcpbrowser/lifecycle_test.go\x1b[0m",
			want: "+++ b/pkg/mcpbrowser/lifecycle_test.go",
		},
		{
			name: "csi cursor movement",
			in:   "a\x1b[2K\x1b[1Gb",
			want: "ab",
		},
		{
			name: "osc bel",
			in:   "\x1b]0;title\x07text",
			want: "text",
		},
		{
			name: "osc st and hyperlink",
			in:   "\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\",
			want: "link",
		},
		{
			name: "dcs and apc",
			in:   "\x1bPqdata\x1b\\\x1b_Gf=100;abc\x1b\\visible",
			want: "visible",
		},
		{
			name: "short esc sequences",
			in:   "\x1b(Bhello\x1bc",
			want: "hello",
		},
		{
			name: "unfinished sequences",
			in:   "a\x1b[38;5",
			want: "a",
		},
		{
			name: "unfinished osc",
			in:   "a\x1b]0;title",
			want: "a",
		},
		{
			name: "remaining controls and tab",
			in:   "a\tb\x07c",
			want: "a b�c",
		},
		{
			name: "c1 controls",
			in:   "a\u0085b\u009cc",
			want: "a�b�c",
		},
		{
			name: "hidden unicode",
			in:   "a\u202eb\u200bc",
			want: "abc",
		},
		{
			name: "carriage return is not displayed",
			in:   "a\rb",
			want: "ab",
		},
		{
			name: "line feed becomes space",
			in:   "a\nb",
			want: "a b",
		},
	} {
		if got := sanitize(tc.in); got != tc.want {
			t.Errorf("%s: sanitize(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestTranscriptCarriageReturnNotDisplayed(t *testing.T) {
	s := newTranscriptTestSession(t)
	e := toolEntry{Name: "bash", Input: "{}", Output: "first\r\nsecond\r\n"}
	rows := s.toolViewRows(e, true, false)
	body := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.role == roleToolBody {
			body = append(body, row.text)
		}
	}
	want := []string{"  first", "  second"}
	if len(body) != len(want) {
		t.Fatalf("tool body rows = %q, want %q", body, want)
	}
	for i := range want {
		if body[i] != want[i] {
			t.Errorf("tool body row %d = %q, want %q", i, body[i], want[i])
		}
	}
}

func TestTranscriptToolSummaryMultilinePromptNotReplacementChar(t *testing.T) {
	s := newTranscriptTestSession(t)
	e := toolEntry{Name: "agent", Input: `{"role":"worker","prompt":"line one\n\nline two"}`, Running: true}
	rows := s.toolViewRows(e, false, false)
	if len(rows) != 1 {
		t.Fatalf("tool header rows = %d, want 1: %+v", len(rows), rows)
	}
	got := rows[0].text
	want := "[tool] agent (running) worker: line one  line two"
	if got != want {
		t.Fatalf("tool header = %q, want %q", got, want)
	}
	if strings.Contains(got, "�") {
		t.Errorf("tool header contains replacement character: %q", got)
	}
}

// EOF: "sanitize_test.go"
