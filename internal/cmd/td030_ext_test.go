// File: "td030_ext_test.go"

package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/ext"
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
	writeCLIFixture(t, filepath.Join(dir, "main.lua"), `function register() error("registration failed") end`)
	for _, sub := range []string{"invoke", "test"} {
		args := []string{"ext", sub, dir}
		prefix := "runtime: "
		if sub == "invoke" {
			args = append(args, "greet")
			prefix = "we ext invoke: register: "
		}
		code, out, stderr := runMainWithIO(t, "", args...)
		if code != 1 || out != "" || !strings.HasPrefix(stderr, prefix) || !strings.Contains(stderr, "registration failed") {
			t.Fatalf("%s with failing register = %d, %q, %q", sub, code, out, stderr)
		}
	}
	writeCLIFixture(t, filepath.Join(dir, "main.lua"), `
function register() return {tools={{name="greet",description="Greeting"}}} end
function invoke() error("formatting failed") end`)
	code, out, stderr := runMainWithIO(t, "", "ext", "invoke", dir, "greet")
	if code != 1 || out != "" || !strings.HasPrefix(stderr, "we ext invoke: ") || !strings.Contains(stderr, "formatting failed") {
		t.Fatalf("failed invocation = %d, %q, %q", code, out, stderr)
	}
	prompt, err := ext.New(root, "template", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	run(2, "", "we ext invoke: runtime \"prompt\" does not expose tools (use lint/test or MCP probe)\n", "invoke", prompt, "greet")
	skillDir := t.TempDir()
	skill := filepath.Join(skillDir, "SKILL.md")
	writeCLIFixture(t, skill, "---\nname: notebook\ndescription: Summarize notebook entries\n---\nSummarize each page.\n")
	run(0, fmt.Sprintf("skill ok: notebook (%s)\n", skill), "", "lint", skillDir)
	pathJSON, err := json.Marshal(skill)
	if err != nil {
		t.Fatal(err)
	}
	run(0, fmt.Sprintf("{\n  \"diagnostics\": null,\n  \"kind\": \"skill\",\n  \"name\": \"notebook\",\n  \"ok\": true,\n  \"path\": %s\n}\n", pathJSON), "", "lint", skillDir, "--json")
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

func TestExtensionWebSocketRejectsInvalidOptionsBeforeDial(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_OFFLINE", "1")
	host := newExtHost(t.TempDir(), false, 0, nil)
	const secure = "wss://127.0.0.1:1"
	for _, tc := range []struct {
		url, key string
		value    any
		want     string
	}{
		{"https://localhost", "", nil, "invalid ws/wss URL"},
		{"ws://example.invalid", "", nil, "offline mode blocks example.invalid"},
		{secure, "timeout_ms", 1.5, "timeout_ms: must be a whole number"},
		{secure, "timeout_ms", 0, "timeout_ms must be positive"},
		{secure, "max_bytes", int64(1) << 32, "max_bytes: must be a whole number"},
		{secure, "max_bytes", -1, fmt.Sprintf("max_bytes must be 1..%d", ext.DefaultMaxResultBytes)},
		{"ws://localhost", "tls", map[string]any{}, "tls options require wss://"},
		{secure, "tls", false, "tls must be a table"},
		{secure, "tls", map[string]any{"insecure": "false"}, "tls.insecure must be a boolean"},
		{secure, "tls", map[string]any{"server_name": "invalid name"}, "invalid tls.server_name"},
		{secure, "tls", map[string]any{"ca": " "}, "invalid tls.ca"},
		{secure, "tls", map[string]any{"ca": "not a certificate"}, "invalid tls.ca"},
		{secure, "tls", map[string]any{"cert": "fixture"}, "tls.cert and tls.key are required together"},
		{secure, "tls", map[string]any{"cert": "fixture", "key": "fixture"}, "invalid tls certificate or key"},
		{secure, "headers", []any{}, "headers must be a table"},
		{secure, "headers", map[string]any{"X Test": "value"}, "invalid header"},
		{secure, "subprotocols", "chat", "subprotocols must be an array"},
		{secure, "subprotocols", make([]any, 17), "too many subprotocols"},
		{secure, "subprotocols", []any{"two words"}, "invalid subprotocol"},
		{secure, "compression", true, "invalid compression"},
		{secure, "compression", "unknown", "compression must be off, context or no-context"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			conn, err := host.wsDial(t.Context(), tc.url, map[string]any{tc.key: tc.value})
			if conn != nil || err == nil || err.Error() != "ws.connect: "+tc.want {
				t.Fatalf("wsDial = %v, %v; want no connection and %q", conn, err, tc.want)
			}
		})
	}
}

func TestExtensionHTTPRejectsInvalidOptionsBeforeSend(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_OFFLINE", "1")
	host := newExtHost(t.TempDir(), false, 0, nil)
	const local = "http://127.0.0.1:1"
	for _, tc := range []struct {
		url  string
		opts map[string]any
		want string
	}{
		{"file:///tmp/note", nil, "invalid http/https URL"},
		{"https://example.invalid", nil, "offline mode blocks example.invalid"},
		{local, map[string]any{"encoding": 1}, "encoding must be text or base64"},
		{local, map[string]any{"encoding": "hex"}, "encoding must be text or base64"},
		{local, map[string]any{"follow_redirects": "yes"}, "follow_redirects must be a boolean"},
		{local, map[string]any{"max_bytes": json.Number("2.5")}, "max_bytes: must be a whole number"},
		{local, map[string]any{"max_bytes": 0}, fmt.Sprintf("max_bytes must be 1..%d", DefaultExtensionMaxResponseBytes)},
		{local, map[string]any{"timeout_ms": "1"}, "timeout_ms: must be a whole number"},
		{local, map[string]any{"timeout_ms": -1}, "timeout_ms must be positive"},
		{local, map[string]any{"body": "note", "body_base64": "bm90ZQ=="}, "body and body_base64 are mutually exclusive"},
		{local, map[string]any{"body_base64": []byte("note")}, "body_base64 must be a string"},
		{local, map[string]any{"body_base64": "?"}, "invalid body_base64"},
		{local, map[string]any{"body": make(chan int)}, "encode body: json: unsupported type: chan int"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			value, err := host.netRequest(t.Context(), "", tc.url, tc.opts)
			if value != nil || err == nil || err.Error() != "net.request: "+tc.want {
				t.Fatalf("netRequest = %v, %v; want no result and %q", value, err, tc.want)
			}
		})
	}
}

func TestExtensionInstallRequiresMatchingReviewAndConfirmation(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	source := writeExtFiles(t, t.TempDir(), "review", `name: review
version: 1.0.0
api_version: "1"
runtime: lua
description: Install review fixture
entry: main.lua
permissions:
  net: [localhost]
  storage: true
`, `function register() return {tools={}} end`)
	file := filepath.Join(t.TempDir(), "review.we-pack")
	if _, _, err := ext.PackSigned(source, file, ""); err != nil {
		t.Fatal(err)
	}
	_, metadata, err := ext.InspectPack(file, "")
	if err != nil || metadata.ReviewHash == "" || metadata.Signed {
		t.Fatalf("fixture metadata = %#v, %v", metadata, err)
	}
	root := t.TempDir()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"pack", "--bad"}, "we ext pack: flag provided but not defined: -bad\n"},
		{[]string{"pack"}, "we ext pack: path is required\n"},
		{[]string{"install", "--bad"}, "we ext install: flag provided but not defined: -bad\n"},
		{[]string{"install"}, "we ext install: .we-pack path is required\n"},
	} {
		code, out, stderr := runMainWithIO(t, "", append([]string{"ext"}, tc.args...)...)
		assertCLIResult(t, code, out, stderr, 2, "", tc.want)
	}
	review := "package: review 1.0.0 (lua)\nreview-hash: sha256:" + metadata.ReviewHash + "\nsignature: none\npermissions declared: 2 (net, storage)\n"
	code, out, stderr := runMainWithIO(t, "", "ext", "install", file, "--dir", root, "--yes", "--review-token", "different")
	assertCLIResult(t, code, out, stderr, 2, review, "we ext install: review token does not match package review hash\n")
	code, out, stderr = runMainWithIO(t, "", "ext", "install", file, "--dir", root)
	assertCLIResult(t, code, out, stderr, 2, review, "we ext install: review the package and pass --yes to install (no code is executed on install)\n")
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("review extracted files: %v, %v", entries, err)
	}
	code, out, stderr = runMainWithIO(t, "", "ext", "install", file, "--dir", root, "--yes", "--review-token", " SHA256:"+strings.ToUpper(metadata.ReviewHash)+" ")
	installed := filepath.Join(root, "review")
	want := review + "extension installed: review 1.0.0 (lua) -> " + installed + "\nreview-hash: sha256:" + metadata.ReviewHash + " signature:none\npermissions declared: 2 (review manifest)\n"
	assertCLIResult(t, code, out, stderr, 0, want, "")
	for _, name := range []string{"manifest.yaml", "main.lua"} {
		before, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(installed, name))
		if err != nil || string(got) != string(before) {
			t.Fatalf("installed %s = %q, %v", name, got, err)
		}
	}
}

// EOF: "td030_ext_test.go"
