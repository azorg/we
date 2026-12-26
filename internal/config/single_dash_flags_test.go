// File: "single_dash_flags_test.go"

package config

import (
	"reflect"
	"strings"
	"testing"
)

// TestSplitOption covers single and double dash option spellings.
func TestSplitOption(t *testing.T) {
	cases := []struct {
		arg      string
		name     string
		value    string
		hasValue bool
		ok       bool
	}{
		{"-html", "html", "", false, true},
		{"--html", "html", "", false, true},
		{"-path=cfg.yaml", "path", "cfg.yaml", true, true},
		{"--scope=project", "scope", "project", true, true},
		{"-type", "type", "", false, true},
		{"-", "", "", false, false},
		{"--", "", "", false, false},
		{"---path", "", "", false, false},
		{"plain", "", "", false, false},
	}
	for _, tc := range cases {
		name, value, hasValue, ok := splitOption(tc.arg)
		if name != tc.name || value != tc.value || hasValue != tc.hasValue || ok != tc.ok {
			t.Errorf("splitOption(%q) = %q, %q, %v, %v; want %q, %q, %v, %v",
				tc.arg, name, value, hasValue, ok, tc.name, tc.value, tc.hasValue, tc.ok)
		}
	}
}

// TestParseOperationFlagsSingleDash compares single-dash long options with
// their double-dash equivalents.
func TestParseOperationFlagsSingleDash(t *testing.T) {
	single := []string{"-provider=local", "-model", "m1", "-clear", "-headers", "a=b", "-headers=c=d"}
	double := []string{"--provider=local", "--model", "m1", "--clear", "--headers", "a=b", "--headers=c=d"}
	got, err := parseOperationFlags(single)
	if err != nil {
		t.Fatal(err)
	}
	want, err := parseOperationFlags(double)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("single-dash = %v, double-dash = %v", got, want)
	}
	if _, err := parseOperationFlags([]string{"-x"}); err == nil {
		t.Fatal("single-dash short option accepted as a long option")
	}
}

// TestAuthTrustParsersSingleDash checks trust/auth argument parsers.
func TestAuthTrustParsersSingleDash(t *testing.T) {
	workspace, asJSON, err := parseTrustArgs([]string{"-json", "-workspace", "/ws"})
	if err != nil || workspace != "/ws" || !asJSON {
		t.Fatalf("parseTrustArgs = %q, %v, %v", workspace, asJSON, err)
	}
	parsed, err := parseAuthArgs([]string{"-provider", "p", "-type=oauth", "-token", "tok", "-json"}, true)
	if err != nil || parsed.provider != "p" || parsed.typ != "oauth" || parsed.secret != "tok" || !parsed.asJSON {
		t.Fatalf("parseAuthArgs = %+v, %v", parsed, err)
	}
}

// TestMenuListSingleDashJSON checks list operations accepting -json.
func TestMenuListSingleDashJSON(t *testing.T) {
	src, _ := newTestMenuSource(t)
	for _, action := range []string{"models:list", "keys:list"} {
		out, err := src.RunActionArgs(action, []string{"-json"})
		if err != nil || strings.TrimSpace(out) == "" {
			t.Errorf("%s -json = %q, %v", action, out, err)
		}
	}
}

// EOF: "single_dash_flags_test.go"
