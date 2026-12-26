// File: "setup_test.go"

package config

import (
	"strings"
	"testing"
)

func TestMissingSetupZeroConfigAndLocalProvider(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("ANTHROPIC_API_KEY", "")
	cfg := Default()
	issue := MissingSetup(cfg, dir)
	if issue == nil || issue.Kind != "models" {
		t.Fatalf("zero-config missing setup = %+v", issue)
	}
	cloud := Default()
	cloud.Providers = map[string]Provider{"cloud": {API: "anthropic-messages", BaseURL: "https://api.anthropic.com", Models: map[string]Model{"m": {}}}}
	cloud.DefaultModel = "cloud/m"
	cloud.Normalize()
	issue = MissingSetup(cloud, dir)
	if issue == nil || issue.Kind != "credential" || !strings.Contains(issue.Reason, "missing API key") || issue.Provider != "cloud" {
		t.Fatalf("cloud missing credential = %+v", issue)
	}
	// Local Ollama endpoints do not require a key: setup is complete.
	local := Default()
	local.DefaultModel = "local/m"
	local.Providers = map[string]Provider{"local": {API: "ollama", BaseURL: "http://127.0.0.1:11434", Models: map[string]Model{"m": {}}}}
	local.Normalize()
	if issue := MissingSetup(local, dir); issue != nil {
		t.Fatalf("local keyless provider reported missing setup: %+v", issue)
	}
	// Explicit provider list without models is reported as models issue.
	empty := Default()
	empty.DefaultModel, empty.DefaultRef = "", ""
	empty.Normalize()
	empty.Providers = map[string]Provider{}
	if issue := MissingSetup(empty, dir); issue == nil || issue.Kind != "models" {
		t.Fatalf("empty models issue = %+v", issue)
	}
}

// EOF: "setup_test.go"
