// File: "td030_ext_test.go"

package cmd

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestExtensionProviderManifestValidation(t *testing.T) {
	for _, tc := range []struct {
		name        string
		raw         any
		diagnostics []string
	}{
		{"non-object", false, []string{`extension "demo": provider entry must be a map`}},
		{"missing name", map[string]any{}, []string{`extension "demo": provider missing name skipped`}},
		{"invalid name", map[string]any{"name": "local/m"}, []string{`extension "demo": invalid provider name "local/m" skipped`}},
		{"bare name", " local ", []string{`extension "demo": provider "local": api is required skipped`}},
		{"unknown API", map[string]any{"name": "local", "api": "unknown"}, []string{`extension "demo": provider "local": unsupported api "unknown" skipped`}},
		{"invalid base URL", map[string]any{"name": "local", "api": "ollama", "base-url": "file:///tmp/model"}, []string{`extension "demo": provider "local": invalid base-url skipped`}},
		{"invalid proxy", map[string]any{"name": "local", "api": "ollama", "proxy": "not a proxy"}, []string{`extension "demo": provider "local": invalid proxy skipped`}},
		{"missing models", map[string]any{"name": "local", "api": "ollama"}, []string{`extension "demo": provider "local": models missing; provider has no models`, `extension "demo": provider "local": no models declared skipped`}},
		{"invalid models", map[string]any{"name": "local", "api": "ollama", "models": true}, []string{`extension "demo": provider "local": models must be a list or map skipped`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name, p, warnings, ok := parseExtensionProvider("demo", tc.raw)
			if name != "" || !reflect.DeepEqual(p, config.Provider{}) || !reflect.DeepEqual(warnings, tc.diagnostics) || ok {
				t.Fatalf("provider = %q, %#v, %q, %v", name, p, warnings, ok)
			}
		})
	}
	for _, models := range []any{[]any{nil, " ", " m "}, []string{" ", " m "}, map[string]any{" ": nil, " m ": nil}} {
		name, p, warnings, ok := parseExtensionProvider("demo", map[string]any{
			"name": " local ", "api": "ollama", "baseURL": " http://localhost:1234 ", "authRef": " example ",
			"apiKeyEnv": " WE_EXAMPLE ", "headers": map[string]any{" X-Count ": 3, "": 5, "Absent": nil}, "models": models, "extra": false,
		})
		want := config.Provider{API: "ollama", BaseURL: "http://localhost:1234", AuthRef: "example", APIKeyEnv: "WE_EXAMPLE", Headers: map[string]string{"X-Count": "3"}, Models: map[string]config.Model{"m": {}}}
		if name != "local" || !reflect.DeepEqual(p, want) || !reflect.DeepEqual(warnings, []string{`extension "demo": provider "local": unknown key "extra" ignored`}) || !ok {
			t.Fatalf("models %v: provider = %q, %#v, %q, %v", models, name, p, warnings, ok)
		}
	}
	name, p, warnings, ok := parseExtensionProvider("demo", map[string]any{"name": "local", "api": "ollama", "models": map[string]any{"m": false}, "headers": map[string]string{" ": "ignored"}})
	if name != "local" || !ok || !reflect.DeepEqual(p, config.Provider{API: "ollama", Models: map[string]config.Model{"m": {}}}) || !reflect.DeepEqual(warnings, []string{`extension "demo": provider "local": model "m" metadata must be a map`}) {
		t.Fatalf("bad metadata = %q, %#v, %q, %v", name, p, warnings, ok)
	}
}

func TestExtensionCLILintAndInvoke(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	root := t.TempDir()
	dir := writeExtFiles(t, root, "demo", `name: demo
version: 1.0.0
api_version: "1"
runtime: lua
description: CLI fixture
entry: main.lua
permissions: {}
provides: {}
`, `function register()
 return {tools={{name="greet", description="Format a greeting"}}}
end
function invoke(name, args)
 return "Hello " .. args.name
end
`)
	run := func(wantCode int, wantOut, wantErr string, args ...string) {
		t.Helper()
		code, out, stderr := runMainWithIO(t, "", append([]string{"ext"}, args...)...)
		assertCLIResult(t, code, out, stderr, wantCode, wantOut, wantErr)
	}
	run(2, "", "we ext invoke: flag provided but not defined: -bad\n", "invoke", "--bad")
	run(2, "", "we ext invoke: usage: we ext invoke <path> <tool> [json-args]\n", "invoke", dir)
	run(2, "", "we ext invoke: invalid json arguments: unexpected end of JSON input\n", "invoke", dir, "greet", "{")
	run(0, "\"Hello Ada\"\n", "", "invoke", dir, "greet", `{"name":`, `"Ada"}`)
	run(1, "", "we ext invoke: unknown tool \"missing\" (not advertised by register)\n", "invoke", dir, "missing")
	run(0, "ext ok: demo 1.0.0 (lua)\n", "", "test", dir)
	writeCLIFixture(t, filepath.Join(dir, "main.lua"), "")
	run(1, "", "entry: entry file is empty\n", "test", dir)
	skillDir := t.TempDir()
	skill := filepath.Join(skillDir, "SKILL.md")
	writeCLIFixture(t, skill, "---\nname: notebook\ndescription: Summarize notebook entries\n---\nSummarize each page.\n")
	run(0, fmt.Sprintf("skill ok: notebook (%s)\n", skill), "", "lint", skillDir)
	run(0, fmt.Sprintf("{\n  \"diagnostics\": null,\n  \"kind\": \"skill\",\n  \"name\": \"notebook\",\n  \"ok\": true,\n  \"path\": %q\n}\n", filepath.ToSlash(skill)), "", "lint", skillDir, "--json")
	writeCLIFixture(t, skill, "---\nname: notebook\n---\nSummarize each page.\n")
	run(1, "", "description: description is required\n", "lint", skillDir)
}

func TestExtensionSQLStatementValidation(t *testing.T) {
	for _, tc := range []struct{ sql, want string }{
		{"\t\n", "SQL is required"}, {" -- comments only\n /* still empty */ ", "SQL is required"},
		{strings.Repeat(" ", extDBMaxSQLLength) + "SELECT 1", "SQL statement is too long"},
		{"SELECT /* open", "unterminated SQL comment"}, {"SELECT 'open", "unterminated SQL literal"}, {"SELECT [open", "unterminated SQL identifier"},
		{"SELECT 1;;", "multiple statements are not allowed"}, {"SELECT 1; 'value'", "multiple statements are not allowed"},
		{"SELECT 1; [value]", "multiple statements are not allowed"}, {"SELECT 1; +2", "multiple statements are not allowed"},
		{"SELECT 'it''s fine' AS [note], 2 AS `count`; -- trailing comment", ""},
	} {
		err := validateExtDBSQL(tc.sql)
		if tc.want == "" && err == nil || err != nil && err.Error() == tc.want {
			continue
		}
		t.Errorf("validateExtDBSQL (input length %d) = %v, want %q", len(tc.sql), err, tc.want)
	}
}

// EOF: "td030_ext_test.go"
