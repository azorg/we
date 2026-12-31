// File: "helper_branches_test.go"

package cmd

import (
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

// TestApplyConfigOfflineRestoresEnvironment covers config offline export and
// restoration without leaking WE_OFFLINE to later commands or tests.
func TestApplyConfigOfflineRestoresEnvironment(t *testing.T) {
	t.Setenv("WE_OFFLINE", "")
	if err := os.Unsetenv("WE_OFFLINE"); err != nil {
		t.Fatal(err)
	}
	restore := applyConfigOffline(config.Config{Offline: false})
	restore()
	if got := os.Getenv("WE_OFFLINE"); got != "" {
		t.Fatalf("disabled offline export changed environment: %q", got)
	}
	restore = applyConfigOffline(config.Config{Offline: true})
	if got := os.Getenv("WE_OFFLINE"); got != "1" {
		t.Fatalf("offline export = %q, want 1", got)
	}
	restore()
	if got := os.Getenv("WE_OFFLINE"); got != "" {
		t.Fatalf("offline restore = %q, want empty", got)
	}
	if err := os.Setenv("WE_OFFLINE", "keep"); err != nil {
		t.Fatal(err)
	}
	restore = applyConfigOffline(config.Config{Offline: true})
	if got := os.Getenv("WE_OFFLINE"); got != "1" {
		t.Fatalf("offline override = %q, want 1", got)
	}
	restore()
	if got := os.Getenv("WE_OFFLINE"); got != "keep" {
		t.Fatalf("offline restore = %q, want keep", got)
	}
}

// TestWebTransportFromConfigBoundaries verifies proxy validation and context
// attachment without performing any network request.
func TestWebTransportFromConfigBoundaries(t *testing.T) {
	if tr, err := webTransportFromConfig(config.Config{}); err != nil || tr != nil {
		t.Fatalf("empty proxy transport = %v, %v; want nil, nil", tr, err)
	}
	if tr, err := webTransportFromConfig(config.Config{HTTPProxy: "http://127.0.0.1:3128"}); err != nil || tr == nil {
		t.Fatalf("valid proxy transport = %v, %v", tr, err)
	}
	if _, err := webTransportFromConfig(config.Config{HTTPProxy: "not-a-proxy"}); err == nil || !strings.Contains(err.Error(), "web: invalid proxy") {
		t.Fatalf("invalid proxy error = %v", err)
	}
	ctx, err := withWebTransport(t.Context(), config.Config{})
	if err != nil || ctx == nil {
		t.Fatalf("empty web transport context = %v, %v", ctx, err)
	}
	attached, err := withWebTransport(t.Context(), config.Config{HTTPProxy: "http://127.0.0.1:3128"})
	if err != nil || attached == t.Context() {
		t.Fatalf("attached web transport = %v, %v", attached, err)
	}
	if _, err := withWebTransport(t.Context(), config.Config{HTTPProxy: "bad"}); err == nil {
		t.Fatal("invalid configured proxy must fail closed")
	}
}

// TestNormalizeFlagValueTypes checks extension flag value normalization.
func TestNormalizeFlagValueTypes(t *testing.T) {
	if got := normalizeFlagValue("bool", "", nil, false); got != true {
		t.Fatalf("flag without = = %#v, want true", got)
	}
	for _, raw := range []string{"", "true", "1", "yes", "on"} {
		if got := normalizeFlagValue("bool", raw, nil, true); got != true {
			t.Errorf("bool %q = %#v, want true", raw, got)
		}
	}
	for _, raw := range []string{"false", "0", "no", "off"} {
		if got := normalizeFlagValue("bool", raw, nil, true); got != false {
			t.Errorf("bool %q = %#v, want false", raw, got)
		}
	}
	if got := normalizeFlagValue("bool", "maybe", nil, true); got != "maybe" {
		t.Fatalf("invalid bool = %#v, want raw string", got)
	}
	if got := normalizeFlagValue("int", " 42 ", nil, true); got != 42 {
		t.Fatalf("int = %#v, want 42", got)
	}
	if got := normalizeFlagValue("int", "bad", nil, true); got != "bad" {
		t.Fatalf("invalid int = %#v", got)
	}
	if got := normalizeFlagValue("float", "1.5", nil, true); got != 1.5 {
		t.Fatalf("float = %#v, want 1.5", got)
	}
	if got := normalizeFlagValue("float", "bad", nil, true); got != "bad" {
		t.Fatalf("invalid float = %#v", got)
	}
	if got := normalizeFlagValue("string", "value", nil, true); got != "value" {
		t.Fatalf("string = %#v", got)
	}
}

// TestHeaderFlagsSetAndString checks repeated --header parsing and validation.
func TestHeaderFlagsSetAndString(t *testing.T) {
	var headers headerFlags
	if got := headers.String(); got != "" {
		t.Fatalf("empty headers.String() = %q", got)
	}
	if err := headers.Set(" X-Test = value "); err != nil {
		t.Fatal(err)
	}
	if err := headers.Set("X-Test=updated"); err != nil {
		t.Fatal(err)
	}
	if got := headers.String(); !strings.Contains(got, "X-Test=updated") {
		t.Fatalf("headers.String() = %q", got)
	}
	for _, bad := range []string{"missing-equals", "=value", " =value"} {
		if err := headers.Set(bad); err == nil || !strings.Contains(err.Error(), "header must be key=value") {
			t.Errorf("headers.Set(%q) = %v, want validation error", bad, err)
		}
	}
}

// TestTokenSizeFlagSet checks human token counts and the negative fallback.
func TestTokenSizeFlagSet(t *testing.T) {
	var nilFlag *tokenSizeFlag
	if got := nilFlag.String(); got != "0" {
		t.Fatalf("nil tokenSizeFlag.String() = %q", got)
	}
	var f tokenSizeFlag
	if err := f.Set("32K"); err != nil || f.value != 32000 || f.String() != "32000" {
		t.Fatalf("tokenSizeFlag 32K = value %d string %q err %v", f.value, f.String(), err)
	}
	if err := f.Set("-5"); err != nil || f.value != -5 {
		t.Fatalf("tokenSizeFlag negative = value %d err %v", f.value, err)
	}
	if err := f.Set("not-a-number"); err == nil {
		t.Fatal("tokenSizeFlag accepted invalid value")
	}
}

// TestSchemaTypeListVariants checks JSON Schema type normalization branches.
func TestSchemaTypeListVariants(t *testing.T) {
	for _, tc := range []struct {
		raw  any
		want []string
	}{
		{"string", []string{"string"}},
		{[]any{"object", "null"}, []string{"object", "null"}},
		{[]string{"integer", "number"}, []string{"integer", "number"}},
	} {
		got, err := schemaTypeList(tc.raw, "schema.type")
		if err != nil || strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("schemaTypeList(%#v) = %v, %v", tc.raw, got, err)
		}
	}
	for _, bad := range []any{"unknown", []any{"string", 1}, []string{"unknown"}} {
		if _, err := schemaTypeList(bad, "schema.type"); err == nil {
			t.Errorf("schemaTypeList(%#v) = nil error, want rejection", bad)
		}
	}
	if got, err := schemaTypeList([]any{}, "schema.type"); err != nil || len(got) != 0 {
		t.Fatalf("empty type list = %v, %v; want empty, nil", got, err)
	}
	if err := validateSchemaNode(map[string]any{"type": []any{}}, false, "schema"); err == nil {
		t.Fatal("validateSchemaNode accepted an empty type list")
	}
}

// TestKeysEqualVariants checks keybinding slice comparison.
func TestKeysEqualVariants(t *testing.T) {
	if !keysEqual([]string{"ctrl+a", "ctrl+b"}, []string{"ctrl+a", "ctrl+b"}) {
		t.Fatal("equal key bindings must compare equal")
	}
	if keysEqual([]string{"ctrl+a"}, []string{"ctrl+a", "ctrl+b"}) {
		t.Fatal("different lengths must not compare equal")
	}
	if keysEqual([]string{"ctrl+a"}, []string{"ctrl+b"}) {
		t.Fatal("different values must not compare equal")
	}
}

// EOF: "helper_branches_test.go"
