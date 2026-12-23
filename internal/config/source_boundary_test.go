// File: "source_boundary_test.go"

package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAuthActionsReportCredentialStateWithoutValues(t *testing.T) {
	src, dir := newTestMenuSource(t)
	const fixture = "synthetic-test-value"
	const envName = "WE_CONFIG_BOUNDARY_FIXTURE"
	t.Setenv(envName, "")
	writeBoundaryFixture(t, filepath.Join(dir, ModelsFileName), `providers:
  remote:
    api: anthropic-messages
    api-key-env: WE_CONFIG_BOUNDARY_FIXTURE
    auth-ref: example-account
    models:
      example: {}
`)
	runJSON := func(op string, dst any, args ...string) {
		t.Helper()
		out, err := src.RunActionArgs("auth:"+op, append(args, "--json"))
		if err != nil {
			t.Fatalf("auth %s: %v", op, err)
		}
		if strings.Contains(out, fixture) {
			t.Fatalf("auth %s exposed a credential value", op)
		}
		if err := json.Unmarshal([]byte(out), dst); err != nil {
			t.Fatalf("auth %s produced invalid JSON: %v", op, err)
		}
	}
	type checkRow struct {
		Provider, API                     string
		Env, Stored, Credential, Required bool
		EnvName                           string `json:"env-name"`
		AuthRef                           string `json:"auth-ref"`
	}
	check := func(env, stored bool) {
		t.Helper()
		var got struct {
			OK        bool
			Providers []checkRow
		}
		runJSON("check", &got, "--provider=remote")
		want := checkRow{Provider: "remote", API: "anthropic-messages", Env: env, Stored: stored,
			Credential: env || stored, Required: true, EnvName: envName, AuthRef: "example-account"}
		if got.OK != want.Credential || !reflect.DeepEqual(got.Providers, []checkRow{want}) {
			t.Fatalf("credential check: got %+v, want ok=%t and row %+v", got, want.Credential, want)
		}
	}
	check(false, false)
	t.Setenv(envName, fixture)
	check(true, false)
	t.Setenv(envName, "")
	var ack map[string]any
	runJSON("login", &ack, "--provider", "example-account", "--type", "oauth", "--token="+fixture)
	if want := map[string]any{"provider": "example-account", "saved": true}; !reflect.DeepEqual(ack, want) {
		t.Fatal("unexpected login acknowledgment fields")
	}
	check(false, true)
	var status []AuthStatusEntry
	runJSON("status", &status, "example-account")
	if len(status) != 1 || status[0].Provider != "example-account" || status[0].Type != "oauth" || !status[0].Present {
		t.Fatal("status did not report the stored OAuth entry")
	}
	if out, err := src.RunActionArgs("auth:print-api-key", []string{"example-account"}); err != nil || out != fixture {
		t.Fatal("explicit credential retrieval did not fall back to the OAuth token")
	}
	ack = nil
	runJSON("logout", &ack, "--provider=example-account")
	if want := map[string]any{"provider": "example-account", "removed": true}; !reflect.DeepEqual(ack, want) {
		t.Fatal("unexpected logout acknowledgment fields")
	}
	check(false, false)
	runJSON("status", &status, "example-account")
	if want := []AuthStatusEntry{{Provider: "example-account"}}; !reflect.DeepEqual(status, want) {
		t.Fatal("logged-out provider must be reported as absent")
	}
	assertBoundaryActionError(t, src, "auth:print-api-key", "no credential configured", "example-account")
	if out, err := src.RunAction("auth:status"); err != nil || out != "no stored credentials" {
		t.Fatal("unfiltered status did not report an empty store")
	}
}

func TestAuthActionsRejectInvalidArgumentsWithoutCreatingStore(t *testing.T) {
	src, dir := newTestMenuSource(t)
	for _, tc := range []struct {
		op, want string
		args     []string
	}{
		{"set", "provider is required", []string{"--api-key=synthetic"}},
		{"set", "secret is empty", []string{"example"}},
		{"set", "--provider requires a value", []string{"--provider"}},
		{"set", "--type requires a value", []string{"--type"}},
		{"set", "--token requires a value", []string{"--token"}},
		{"set", "unknown option", []string{"--unknown"}},
		{"set", "unexpected argument", []string{"example", "synthetic", "extra"}},
		{"logout", "provider is required", nil},
		{"print-bearer-token", "provider is required", nil},
	} {
		assertBoundaryActionError(t, src, "auth:"+tc.op, tc.want, tc.args...)
	}
	if out, err := src.RunAction("auth:status"); err != nil || out != "no stored credentials" {
		t.Fatal("invalid auth actions changed credential status")
	}
	if _, err := os.Stat(filepath.Join(dir, "auth.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("auth store should not exist after rejected actions; stat error = %v", err)
	}
}

func TestMCPActionsEditTransportAndKeepOtherServers(t *testing.T) {
	src, dir := newTestMenuSource(t)
	src.Workspace = t.TempDir()
	run := func(op, want string, args ...string) {
		t.Helper()
		if got, err := src.RunActionArgs("mcp:"+op, args); err != nil || got != want {
			t.Fatalf("mcp %s = %q, %v; want %q", op, got, err, want)
		}
	}
	get := func(path, want string) {
		t.Helper()
		if got, err := src.Get("mcp:" + path); err != nil || got != want {
			t.Fatalf("mcp %s = %q, %v; want %q", path, got, err, want)
		}
	}
	run("list", "no MCP servers configured")
	run("add", "mcp server added: example", "example", "--command", "placeholder", "--arg=first", "--arg=second", "--disabled")
	run("add", "mcp server added: keep", "--server=keep", "--command=placeholder")
	get("servers", "example, keep")
	get("servers.example", "example transport=stdio target=placeholder state=disabled exposure=direct")
	get("servers.example.args", "first,second")
	get("servers.example.oauth.callback-port", "0")
	path := filepath.Join(dir, "mcp.yaml")
	before := readTestFile(t, path)
	assertBoundaryActionError(t, src, "mcp:edit", "unknown server", "absent", "--command=placeholder")
	assertBoundaryActionError(t, src, "mcp:edit", "key=value", "example", "--header=invalid")
	assertBoundaryActionError(t, src, "mcp:edit", "key=value", "example", "--env=invalid")
	assertBoundaryActionError(t, src, "mcp:add", "server name is required", "--command=placeholder")
	assertBoundaryActionError(t, src, "mcp:list", "unexpected argument", "extra")
	if got := readTestFile(t, path); got != before {
		t.Fatal("rejected MCP actions rewrote configuration")
	}
	run("edit", "mcp server updated: example", "--server=example", "--command=", "--url=https://example.invalid/mcp",
		"--disabled=false", "--exposure= DEFERRED ", "--oauth-client-id=sample", "--oauth-callback-port=8765",
		"--oauth-auth-server-metadata-url=https://example.invalid/metadata", "--oauth-scope=read")
	get("servers.example", "example transport=http target=https://example.invalid/mcp state=enabled exposure=deferred")
	get("servers.example.oauth.client-id", "sample")
	get("servers.example.oauth.callback-port", "8765")
	get("servers.example.oauth.auth-server-metadata-url", "https://example.invalid/metadata")
	get("servers.example.oauth.scope", "read")
	get("servers.keep", "keep transport=stdio target=placeholder state=enabled exposure=direct")
}

// EOF: "source_boundary_test.go"
