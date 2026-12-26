// File: "tls_insecure_test.go"

package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestConfigTLSInsecureCLIProviderAndModelFlags(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	if code, out, errOut := runMainWithIO(t, "", "models", "provider", "add", "gw", "--api", "openai-completions", "--base-url", "https://gw.example/v1", "--tls-insecure"); code != 0 {
		t.Fatalf("provider add --tls-insecure: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", "models", "model", "add", "gw", "m1", "--tools", "--tls-insecure"); code != 0 {
		t.Fatalf("model add --tls-insecure: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Providers["gw"].TLSInsecure || !cfg.Providers["gw"].Models["m1"].TLSInsecure {
		t.Fatalf("stored tls-insecure = %+v", cfg.Providers["gw"])
	}
	for _, tc := range []struct{ path, want string }{
		{"models:providers.gw.tls-insecure", "true"},
		{"models:providers.gw.models.m1.tls-insecure", "true"},
	} {
		code, out, errOut := runMainWithIO(t, "", fileCmdArgs(tc.path)...)
		if code != 0 || strings.TrimSpace(out) != tc.want {
			t.Errorf("get %s: code=%d out=%q err=%q want=%q", tc.path, code, out, errOut, tc.want)
		}
	}
	// Set/unset through the schema-addressed config command.
	if code, out, errOut := runMainWithIO(t, "", fileCmdArgs("models:providers.gw.tls-insecure", "false")...); code != 0 {
		t.Fatalf("set provider tls-insecure false: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut := runMainWithIO(t, "", fileCmdUnsetArgs("models:providers.gw.models.m1.tls-insecure")...); code != 0 {
		t.Fatalf("unset model tls-insecure: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["gw"].TLSInsecure || cfg.Providers["gw"].Models["m1"].TLSInsecure {
		t.Fatalf("tls-insecure not cleared: %+v", cfg.Providers["gw"])
	}
	// Wizard flags: --provider-tls-insecure and --tls-insecure.
	if code, out, errOut := runMainWithIO(t, "", "models", "add", "--provider", "gw2", "--api", "openai-completions", "--base-url", "https://gw2.example/v1", "--model", "m2", "--provider-tls-insecure", "--tls-insecure", "--no-default"); code != 0 {
		t.Fatalf("models add --provider-tls-insecure: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Providers["gw2"].TLSInsecure || !cfg.Providers["gw2"].Models["m2"].TLSInsecure {
		t.Fatalf("wizard flags tls-insecure = %+v", cfg.Providers["gw2"])
	}
}

func TestModelsListJSONTLSInsecure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	if code, out, errOut := runMainWithIO(t, "", "models", "add", "--provider", "gw", "--api", "openai-completions", "--base-url", "https://gw.example/v1", "--model", "m1", "--provider-tls-insecure", "--no-default"); code != 0 {
		t.Fatalf("models add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut := runMainWithIO(t, "", "models", "list", "--json")
	if code != 0 {
		t.Fatalf("models list --json: code=%d out=%q err=%q", code, out, errOut)
	}
	var entries []struct {
		Ref         string `json:"ref"`
		TLSInsecure bool   `json:"tls-insecure"`
	}
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatalf("decode models list json: %v out=%q", err, out)
	}
	found := false
	for _, e := range entries {
		if e.Ref == "gw/m1" {
			found = true
			if !e.TLSInsecure {
				t.Errorf("gw/m1 tls-insecure = false want true")
			}
		}
	}
	if !found {
		t.Fatalf("gw/m1 missing from models list: %q", out)
	}
}

func TestDoctorWarnsTLSInsecure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	if code, out, errOut := runMainWithIO(t, "", "models", "add", "--provider", "gw", "--api", "openai-completions", "--base-url", "https://gw.example/v1", "--model", "m1", "--provider-tls-insecure", "--no-default"); code != 0 {
		t.Fatalf("models add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut := runMainWithIO(t, "", "doctor")
	if code != 0 {
		t.Fatalf("doctor: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "tls-insecure") || !strings.Contains(errOut, "gw") {
		t.Errorf("doctor missing tls-insecure warning: err=%q", errOut)
	}
	if strings.Contains(out, "tls-insecure") {
		t.Errorf("doctor stdout must not carry warnings: %q", out)
	}
	// Clearing the flag removes the warning.
	if code, out, errOut := runMainWithIO(t, "", fileCmdArgs("models:providers.gw.tls-insecure", "false")...); code != 0 {
		t.Fatalf("clear provider tls-insecure: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "doctor")
	if code != 0 {
		t.Fatalf("doctor after clear: code=%d out=%q err=%q", code, out, errOut)
	}
	if strings.Contains(errOut, "tls-insecure") {
		t.Errorf("doctor still warns after clearing: err=%q", errOut)
	}
}

// EOF: "tls_insecure_test.go"
