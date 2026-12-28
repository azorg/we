// File: "manifest_state_boundary_test.go"

package ext

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestManifestProvidesShapes(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  string
		in   any
		want []any
	}{
		{"nil declaration", "hooks", nil, nil},
		{"empty single name", "hooks", "  ", nil},
		{"single hook", "hooks", " session_start ", []any{"session_start"}},
		{"typed array", "commands", []string{" ", " /review "}, []any{map[string]any{"name": "review"}}},
		{"mixed array", "commands", []any{nil, " ", "/review", map[string]any{"name": "notes"}}, []any{map[string]any{"name": "review"}, map[string]any{"name": "notes"}}},
		{"empty object", "commands", map[string]any{}, nil},
		{"named object", "commands", map[string]any{"name": "review", "description": "Read notes"}, []any{map[string]any{"name": "review", "description": "Read notes"}}},
		{"keyed object", "commands", map[string]any{" ": false, " review ": map[string]any{"description": "Read notes"}}, []any{map[string]any{"name": "review", "description": "Read notes"}}},
		{"explicit name", "commands", map[string]any{"alias": map[string]any{"name": "review"}}, []any{map[string]any{"name": "review"}}},
		{"keyed scalar", "commands", map[string]any{"review": true}, []any{map[string]any{"name": "review", "value": true}}},
		{"unsupported shape", "commands", true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ManifestProvides(Manifest{Provides: map[string]any{tc.key: tc.in}}, tc.key)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("entries = %#v, want %#v", got, tc.want)
			}
			if tc.name == "keyed object" {
				want := map[string]any{" ": false, " review ": map[string]any{"name": "review", "description": "Read notes"}}
				if !reflect.DeepEqual(tc.in, want) {
					t.Fatalf("keyed entries after name normalization = %#v, want %#v", tc.in, want)
				}
			}
		})
	}
}

func TestManifestLoggerAndPermissionDiagnostics(t *testing.T) {
	base := Manifest{Name: "demo", Runtime: "prompt", APIVersion: "1", Version: "1.0.0", Description: map[string]string{"en": " ", "ru": " Demo "}}
	if got := DescriptionText(base.Description); got != "Demo" {
		t.Fatalf("description = %q, want Demo", got)
	}
	for _, tc := range []struct {
		logger        map[string]any
		level, format string
		want          []Diagnostic
	}{
		{},
		{logger: map[string]any{"level": " WARN ", "format": " JSON "}, level: "warn", format: "json"},
		{logger: map[string]any{"level": "debug"}, level: "debug", want: []Diagnostic{{Field: "logger.level", Message: "manifest hints allow only info, warn or error; use logger-policy.yaml for debug/trace/flood"}}},
		{logger: map[string]any{"format": 42}, want: []Diagnostic{{Field: "logger.format", Message: "logger.format must be logfmt or json"}}},
		{logger: map[string]any{"style": "json"}, want: []Diagnostic{{Field: "logger.style", Message: "unknown logger hint (allowed: level, format)"}}},
	} {
		m := base
		m.Logger = tc.logger
		level, format := LoggerHint(m)
		if level != tc.level || format != tc.format {
			t.Errorf("LoggerHint(%v) = %q, %q; want %q, %q", tc.logger, level, format, tc.level, tc.format)
		}
		if got := Validate(m); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Validate(logger=%v) = %+v, want %+v", tc.logger, got, tc.want)
		}
	}
	for _, tc := range []struct {
		key            string
		valid, invalid any
		message        string
	}{
		{"log", true, "true", "expected boolean"},
		{"session-state", true, "true", "expected boolean"},
		{"net-ask", true, "true", "expected boolean"},
		{"providers", true, "true", "expected boolean"},
		{"auth", []string{"demo"}, []any{"demo", 7}, "expected boolean or list of provider names"},
		{"auth", "demo", " ", `invalid provider name ""`},
	} {
		m := base
		m.Permissions = map[string]any{tc.key: tc.valid}
		if got := Validate(m); got != nil {
			t.Errorf("valid %s=%v: diagnostics = %+v, want nil", tc.key, tc.valid, got)
		}
		m.Permissions[tc.key] = tc.invalid
		want := []Diagnostic{{Field: "permissions." + tc.key, Message: tc.message}}
		if got := Validate(m); !reflect.DeepEqual(got, want) {
			t.Errorf("invalid %s=%v: diagnostics = %+v, want %+v", tc.key, tc.invalid, got, want)
		}
	}
}

func TestExtensionSettingParseBoundaries(t *testing.T) {
	schema := SettingSchema{
		"label": {"type": "string"},
		"quiet": {"type": "boolean"},
		"limit": {"type": "integer", "minimum": 1, "maximum": 3},
		"scale": {"type": "number", "enum": []any{0.5, 1.0}},
	}
	for _, tc := range []struct {
		key, text string
		want      any
		fail      string
	}{
		{"label", " true ", " true ", ""},
		{"quiet", "true", true, ""},
		{"quiet", "false", false, ""},
		{"quiet", "True", nil, `invalid value for setting "quiet"`},
		{"limit", "1", float64(1), ""},
		{"limit", "3", float64(3), ""},
		{"limit", "0", nil, `invalid value for setting "limit"`},
		{"limit", "4", nil, `invalid value for setting "limit"`},
		{"limit", " 2", nil, `invalid value for setting "limit"`},
		{"limit", "1.5", nil, `invalid value for setting "limit"`},
		{"limit", "1e400", nil, `invalid value for setting "limit"`},
		{"scale", "5e-1", float64(0.5), ""},
		{"scale", "0.75", nil, `invalid value for setting "scale"`},
		{"missing", "2", nil, `unknown setting "missing"`},
	} {
		got, err := schema.Parse(tc.key, tc.text)
		if !reflect.DeepEqual(got, tc.want) || (tc.fail == "" && err != nil) ||
			(tc.fail != "" && (err == nil || err.Error() != tc.fail)) {
			t.Errorf("Parse(%q, %q) = %#v, %v; want %#v, %q", tc.key, tc.text, got, err, tc.want, tc.fail)
		}
	}
}

func TestExtensionStateFileBoundaries(t *testing.T) {
	write := func(t *testing.T, path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	empty := ExtensionState{Extensions: map[string]bool{}}
	for _, tc := range []struct {
		name, format, body string
		bad                bool
	}{
		{"blank", "extensions.yaml", " \n", false},
		{"empty yaml", "extensions.yml", "{}\n", false},
		{"empty json", "extensions.json", `{"extensions":null}`, false},
		{"bad yaml", "extensions.yml", "extensions: [", true},
		{"bad json", "extensions.json", `{"extensions":[]}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.format)
			write(t, path, tc.body)
			if got := StatePath(dir); got != path {
				t.Fatalf("StatePath = %s, want %s", got, path)
			}
			got, err := LoadState(dir)
			if !reflect.DeepEqual(got, empty) || (!tc.bad && err != nil) ||
				(tc.bad && (err == nil || !strings.HasPrefix(err.Error(), "ext: decode state:"))) {
				t.Fatalf("LoadState = %+v, %v; want %+v (decode error=%v)", got, err, empty, tc.bad)
			}
			if enabled := IsEnabled(dir, "demo"); enabled != !tc.bad {
				t.Fatalf("IsEnabled = %v, want %v", enabled, !tc.bad)
			}
			if tc.bad {
				if updateErr := SetEnabled(dir, "demo", true); updateErr == nil || updateErr.Error() != err.Error() {
					t.Fatalf("SetEnabled = %v, want %v", updateErr, err)
				}
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil || string(raw) != tc.body {
				t.Fatalf("state file = %q, %v; want original %q", raw, readErr, tc.body)
			}
		})
	}
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", " "+dir+" ")
	path := filepath.Join(dir, "extensions.yaml")
	if got := StatePath(""); got != path {
		t.Fatalf("default StatePath = %s, want %s", got, path)
	}
	if err := SaveState("", ExtensionState{}); err != nil {
		t.Fatalf("SaveState: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "{}\n" {
		t.Fatalf("new state file = %q, %v; want an empty YAML object", raw, err)
	}
	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary state file stat = %v, want not exist", err)
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Fatalf("new state stat = %v, %v; want a regular private file", info, err)
	}
	blocked := filepath.Join(dir, "not-a-directory")
	write(t, blocked, "keep me")
	var pathErr *os.PathError
	if err := SaveState(blocked, empty); !errors.As(err, &pathErr) || pathErr.Path != blocked {
		t.Fatalf("SaveState with file as directory = %v; want path error for %q", err, blocked)
	}
	if raw, err := os.ReadFile(blocked); err != nil || string(raw) != "keep me" {
		t.Fatalf("blocking file = %q, %v; want unchanged", raw, err)
	}
}

// EOF: "manifest_state_boundary_test.go"
