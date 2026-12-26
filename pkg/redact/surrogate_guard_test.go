// File: "surrogate_guard_test.go"

package redact

import (
	"strings"
	"testing"
)

func Test_SurrogateGuardDefaultAndNormalize(t *testing.T) {
	e := NewDefault()
	if got := e.SurrogateGuard(); got != SurrogateGuardAuto {
		t.Fatalf("default surrogate guard = %q, want auto", got)
	}
	for _, tc := range []struct{ in, want string }{
		{"auto", SurrogateGuardAuto},
		{"AUTO", SurrogateGuardAuto},
		{"off", SurrogateGuardOff},
		{"WARN", SurrogateGuardWarn},
		{"reject", SurrogateGuardReject},
		{"", SurrogateGuardAuto},
		{"bogus", SurrogateGuardAuto},
	} {
		e := New(Options{Enabled: true, SurrogateGuard: tc.in})
		if got := e.SurrogateGuard(); got != tc.want {
			t.Errorf("SurrogateGuard(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func Test_UnresolvedSurrogatesDetectsInventedValues(t *testing.T) {
	e := NewDefault()
	// Known substitutions produced by the engine must not be reported.
	known := e.Mask("mail alice@example.com at /home/alice/project/file.txt")
	if got := e.UnresolvedSurrogates(known); len(got) != 0 {
		t.Fatalf("known surrogates reported: %v (%q)", got, known)
	}
	// Invented high-confidence surrogates are reported in document order.
	text := "write /redacted-1-abcd/secret.txt and mail bob@evil.invalid now"
	got := e.UnresolvedSurrogates(text)
	if len(got) != 2 || got[0] != "/redacted-1-abcd/secret.txt" || got[1] != "bob@evil.invalid" {
		t.Fatalf("UnresolvedSurrogates = %v", got)
	}
	// Allowlisted values are skipped.
	ea := New(Options{Enabled: true, Allowlist: []string{"bob@evil.invalid"}})
	got = ea.UnresolvedSurrogates(text)
	if len(got) != 1 || got[0] != "/redacted-1-abcd/secret.txt" {
		t.Fatalf("allowlist UnresolvedSurrogates = %v", got)
	}
	// Documentation IP ranges are intentionally not part of the guard.
	if got := e.UnresolvedSurrogates("host 192.0.2.10 and 2001:db8::1"); len(got) != 0 {
		t.Fatalf("documentation IP reported: %v", got)
	}
	// Placeholder tokens are handled by Unresolved, not this guard.
	ep := New(Options{Enabled: true, Style: PlaceholderStyle})
	if got := ep.UnresolvedSurrogates(ep.Mask("alice@example.com")); len(got) != 0 {
		t.Fatalf("placeholder reported as surrogate: %v", got)
	}
}

func Test_FormatSurrogateFindings(t *testing.T) {
	if got := FormatSurrogateFindings(nil); got != "" {
		t.Errorf("empty = %q", got)
	}
	many := []string{"a", "b", "c", "d", "e"}
	if got := FormatSurrogateFindings(many); !strings.HasSuffix(got, ", ...") || strings.Contains(got, "e") {
		t.Errorf("bounded output = %q", got)
	}
	long := strings.Repeat("x", 200)
	if got := FormatSurrogateFindings([]string{long}); len(got) > 130 || !strings.HasSuffix(got, "...") {
		t.Errorf("long value not bounded: %d %q", len(got), got)
	}
}

// EOF: "surrogate_guard_test.go"
