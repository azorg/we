// File: "setup_boundary_test.go"

package config

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
)

func TestSetupAreaMetadataCopiesAndLookup(t *testing.T) {
	defs := AreaDefs()
	var names []string
	var found bool
	for i, area := range defs {
		names = append(names, area.Name)
		if area.Name != "redaction" {
			continue
		}
		found = true
		if len(area.Aliases) == 0 || len(area.Params) == 0 || len(area.Params[0].Choices) == 0 {
			t.Fatal("redaction area is missing its alias or policy choices")
		}
		defs[i].Aliases[0] = "changed"
		defs[i].Params[0].Choices[0] = "changed"
		defs[i].Params[0].Name = "changed"
	}
	if !found || !slices.Equal(AreaNames(), names) {
		t.Fatal("area names do not reflect the setup areas in display order")
	}
	if got, want := AreaPromptChoices(), append(names, "show", "reload", "cancel"); !slices.Equal(got, want) {
		t.Fatalf("area prompt choices = %v; want %v", got, want)
	}
	area, ok := LookupArea("  REDACT  ")
	if !ok || area.Name != "redaction" {
		t.Fatal("mutating the area snapshot affected alias lookup")
	}
	for _, term := range []string{" Policy ", " REDACTION.POLICY "} {
		param, ok := LookupParam(area, term)
		if !ok || param.Key != "redaction.policy" || !slices.Equal(param.Choices, []string{"ask", "mask", "send"}) {
			t.Fatalf("lookup %q = %+v, %t", term, param, ok)
		}
	}
	if got, ok := LookupParam(area, "absent"); ok || !reflect.DeepEqual(got, SetupParamDef{}) {
		t.Fatalf("unknown parameter lookup = %+v, %t", got, ok)
	}
	if got := ParamNames(area); got != "policy, entities, allowlist, tags, surrogate-guard" {
		t.Fatalf("redaction parameter names = %q", got)
	}
}

func TestApplySetupKeyRejectsInvalidValuesAndAcceptsBoundary(t *testing.T) {
	for _, tc := range []struct{ key, invalid, valid, want string }{
		{"output.level", "loud", " DEBUG ", "debug"},
		{"output.thinking", "loud", "head", "head"},
		{"output.tools", "loud", "hidden", "hidden"},
		{"output.timings", "loud", "steps+tools", "steps+tools"},
		{"output.preview-lines", strconv.Itoa(MinOutputLines - 1), strconv.Itoa(MinOutputLines), strconv.Itoa(MinOutputLines)},
		{"output.thinking-lines", strconv.Itoa(MaxOutputLines + 1), strconv.Itoa(MaxOutputLines), strconv.Itoa(MaxOutputLines)},
		{"output.expand-all", "maybe", "true", "true"},
		{"retry.enabled", "maybe", "false", "false"},
		{"retry.max-retries", "-1", "0", "0"},
		{"retry.base-delay-ms", "-1", "0", "0"},
		{"retry.max-delay-ms", "-1", "0", "0"},
		{"retry.max-agent-delay-ms", "-1", "0", "0"},
		{"retry.provider.timeout-ms", "-1", "0", "0"},
		{"retry.provider.max-retries", "-1", "0", "0"},
		{"retry.provider.max-retry-delay-ms", "-1", "0", "0"},
		{"timeout.request-ms", "-1", "0", "0"},
		{"timeout.connect-ms", "-1", "0", "0"},
		{"timeout.idle-ms", "-1", "0", "0"},
		{"timeout.header-max-ms", "-1", "0", "0"},
		{"telemetry", "true", "false", "false"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			cfg := Default()
			before := SetupConfigValue(cfg, tc.key)
			if err := ApplySetupKey(&cfg, tc.key, tc.invalid, nil); err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("invalid value %q returned %v", tc.invalid, err)
			}
			if got := SetupConfigValue(cfg, tc.key); got != before {
				t.Fatalf("rejected value changed setting from %q to %q", before, got)
			}
			if err := ApplySetupKey(&cfg, tc.key, tc.valid, nil); err != nil {
				t.Fatalf("valid value %q returned %v", tc.valid, err)
			}
			if got := SetupConfigValue(cfg, tc.key); got != tc.want {
				t.Fatalf("setting = %q; want %q", got, tc.want)
			}
			if err := cfg.Validate(); err != nil {
				t.Fatalf("accepted setup value failed config validation: %v", err)
			}
		})
	}
}

func TestRetryClientPolicyDisabledExplicitAndFallback(t *testing.T) {
	for _, tc := range []struct {
		name    string
		retry   RetryConfig
		wantOn  bool
		wantMax int
		wantLag time.Duration
	}{
		{"disabled ignores overrides", RetryConfig{MaxRetries: 4, BaseDelayMs: 500}, false, -1, 0},
		{"explicit", RetryConfig{Enabled: true, MaxRetries: 2, BaseDelayMs: 75}, true, 2, 75 * time.Millisecond},
		{"zero retries and default delay", RetryConfig{Enabled: true}, true, 0, llm.DefaultRetryBaseDelay},
		{"negative inputs clamped", RetryConfig{Enabled: true, MaxRetries: -1, BaseDelayMs: -1}, true, 0, llm.DefaultRetryBaseDelay},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{Retry: tc.retry}
			if on, maxRetries, delay := cfg.RetryClientPolicy(); on != tc.wantOn || maxRetries != tc.wantMax || delay != tc.wantLag {
				t.Fatalf("retry policy = (%t, %d, %s); want (%t, %d, %s)", on, maxRetries, delay, tc.wantOn, tc.wantMax, tc.wantLag)
			}
		})
	}
}

// EOF: "setup_boundary_test.go"
