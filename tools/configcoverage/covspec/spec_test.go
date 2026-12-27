// File: "spec_test.go"

package covspec

import (
	"errors"
	"reflect"
	"testing"

	"github.com/azorg/we/pkg/menu"
)

func TestWhitelist(t *testing.T) {
	want := map[string]Rule{
		"models:last-model":                   {OpOnly: true},
		"models:default-ref":                  {SetBlocked: true},
		"models:providers.<name>.api":         {UnsetBlocked: true},
		"mcp:servers.<name>.url":              {Transport: true},
		"mcp:servers.<name>.command":          {Transport: true},
		"auth:entries.<provider>.type":        {SetBlocked: true},
		"trust:decisions.<workspace>.updated": {SetBlocked: true},
		"config:telemetry":                    {Telemetry: true},
		"permissions:version":                 {OpOnly: true},
		"trust:version":                       {OpOnly: true},
	}
	for _, field := range []string{"id", "tool", "resource", "effect", "scope", "created", "source", "workspace"} {
		want["permissions:user.rules[]."+field] = Rule{OpOnly: true}
		want["permissions:projects.<workspace>.rules[]."+field] = Rule{OpOnly: true}
	}
	got := Whitelist()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Whitelist() = %v, want %v", got, want)
	}
	delete(got, "models:last-model")
	got["models:invented"] = Rule{OpOnly: true}
	for path, expected := range want {
		if rule, ok := RuleFor(path); !ok || rule != expected {
			t.Errorf("RuleFor(%q) = (%+v, %t), want (%+v, true)", path, rule, ok, expected)
		}
	}
	if rule, ok := RuleFor("models:invented"); ok || rule != (Rule{}) {
		t.Errorf("RuleFor(models:invented) = (%+v, %t), want (zero Rule, false)", rule, ok)
	}
}

func TestRuleAccess(t *testing.T) {
	for _, tc := range []struct {
		name       string
		rule       Rule
		set, unset bool
	}{
		{"normal", Rule{}, true, true},
		{"operation only", Rule{OpOnly: true}, false, false},
		{"set blocked", Rule{SetBlocked: true}, false, true},
		{"unset blocked", Rule{UnsetBlocked: true}, true, false},
		{"telemetry", Rule{Telemetry: true}, true, true},
		{"transport", Rule{Transport: true}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.rule.SetAllowed(); got != tc.set {
				t.Errorf("SetAllowed() = %t, want %t", got, tc.set)
			}
			if got := tc.rule.UnsetAllowed(); got != tc.unset {
				t.Errorf("UnsetAllowed() = %t, want %t", got, tc.unset)
			}
		})
	}
}

func TestConcretePath(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"config:telemetry", "config:telemetry"},
		{"providers.<name>.models.<id>.input", "providers.p1.models.m1.input"},
		{"models:providers.<name>.models.<id>.headers", "models:providers.p1.models.m1.headers"},
		{"mcp:servers.<name>.command", "mcp:servers.srv1.command"},
		{"mcp:servers.<name>.url", "mcp:servers.srv2.url"},
		{"servers.<name>.oauth.scope", "servers.srv2.oauth.scope"},
		{"auth:entries.<provider>.type", "auth:entries.p1.type"},
		{"permissions:projects.<workspace>.rules[].scope", "permissions:projects./work/example.rules[0].scope"},
	} {
		if got := ConcretePath(tc.path, "/work/example"); got != tc.want {
			t.Errorf("ConcretePath(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestAppletRoutedOpsReturnsCopy(t *testing.T) {
	want := map[string]bool{
		"mcp:enable": true, "mcp:disable": true, "mcp:expose": true,
		"mcp:probe": true, "mcp:call": true, "mcp:login": true, "mcp:logout": true,
		"permissions:mode": true,
		"redaction:status": true, "redaction:policy": true, "redaction:reset": true,
		"redaction:preview": true, "redaction:templates": true,
	}
	got := AppletRoutedOps()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("AppletRoutedOps() = %v, want %v", got, want)
	}
	delete(got, "mcp:enable")
	got["mcp:invented"] = true
	if again := AppletRoutedOps(); !reflect.DeepEqual(again, want) {
		t.Errorf("AppletRoutedOps() after caller mutation = %v, want %v", again, want)
	}
}

func TestProbeValue(t *testing.T) {
	for _, tc := range []struct {
		path, want string
		present    bool
	}{
		{"config:http-proxy", "", true},
		{"models:providers.<name>.headers", "X-Test=1", true},
		{"models:providers.p1.headers", "", false},
	} {
		if got, ok := ProbeValue(tc.path); got != tc.want || ok != tc.present {
			t.Errorf("ProbeValue(%q) = (%q, %t), want (%q, %t)", tc.path, got, ok, tc.want, tc.present)
		}
	}
}

type stubSource struct {
	current    string
	choices    []menu.Choice
	getErr     error
	choicesErr error
	calls      []string
}

func (s *stubSource) Get(path string) (string, error) {
	s.calls = append(s.calls, "get "+path)
	return s.current, s.getErr
}

func (s *stubSource) Choices(path string) ([]menu.Choice, error) {
	s.calls = append(s.calls, "choices "+path)
	return s.choices, s.choicesErr
}

func TestProbe(t *testing.T) {
	unavailable := errors.New("source unavailable")
	for _, tc := range []struct {
		name, schema string
		kind         menu.ValueKind
		src          *stubSource
		want         string
	}{
		{"first different choice beats pin", "config:default-provider", menu.ValueString, &stubSource{current: "original", choices: []menu.Choice{{Value: "original"}, {Value: "next"}, {Value: "later"}}}, "next"},
		{"only current choice", "", menu.ValueString, &stubSource{current: "original", choices: []menu.Choice{{Value: "original"}}}, "original"},
		{"failed read ignores returned value", "", menu.ValueString, &stubSource{current: "original", getErr: unavailable, choices: []menu.Choice{{Value: "original"}, {Value: "next"}}}, "original"},
		{"failed choices uses schema pin", "models:providers.<name>.headers", menu.ValueMap, &stubSource{current: "Other=2", choicesErr: unavailable, choices: []menu.Choice{{Value: "ignore"}}}, "X-Test=1"},
		{"empty pin beats default", "config:http-proxy", menu.ValueString, nil, ""},
		{"toggle true", "", menu.ValueBool, &stubSource{current: "true"}, "false"},
		{"toggle false", "", menu.ValueBool, &stubSource{current: "false"}, "true"},
		{"number current", "", menu.ValueFloat, &stubSource{current: "2.5"}, "2.5"},
		{"number default", "", menu.ValueInt, nil, "1"},
		{"list current", "", menu.ValueList, &stubSource{current: "a,b"}, "a,b"},
		{"list default", "", menu.ValueList, nil, "x"},
		{"map current", "", menu.ValueMap, &stubSource{current: "a=b"}, "a=b"},
		{"map default", "", menu.ValueMap, nil, "k=v"},
		{"synthetic secret", "", menu.ValueSecret, &stubSource{current: "previous-fixture"}, "coverage-secret-value"},
		{"string current", "", menu.ValueString, &stubSource{current: "existing"}, "existing"},
		{"string default", "", menu.ValueString, &stubSource{current: "ignore", getErr: unavailable}, "value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const concrete = "models:providers.p1.headers"
			var src ProbeSource
			if tc.src != nil {
				src = tc.src
			}
			if got := Probe(src, concrete, tc.schema, tc.kind); got != tc.want {
				t.Errorf("Probe() = %q, want %q", got, tc.want)
			}
			if tc.src != nil {
				want := []string{"get " + concrete, "choices " + concrete}
				if !reflect.DeepEqual(tc.src.calls, want) {
					t.Errorf("source calls = %v, want %v", tc.src.calls, want)
				}
			}
		})
	}
}

// EOF: "spec_test.go"
