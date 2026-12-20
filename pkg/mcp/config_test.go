// File: "config_test.go"

package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigYAMLJSONRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Servers: map[string]Server{
		"local":  {Command: "mcp-server", Args: []string{"--stdio"}, Env: map[string]string{"A": "1"}},
		"remote": {URL: "https://mcp.example/v1", Exposure: "deferred", Headers: map[string]string{"X": "y"}},
	}}
	disabled := false
	s := cfg.Servers["remote"]
	s.Enabled = &disabled
	cfg.Servers["remote"] = s
	for _, name := range []string{"mcp.yaml", "mcp.json"} {
		path := filepath.Join(dir, name)
		if err := Save(path, cfg); err != nil {
			t.Fatalf("Save %s: %v", name, err)
		}
		got, err := Load(path)
		if err != nil {
			t.Fatalf("Load %s: %v", name, err)
		}
		if len(got.Servers) != 2 || !got.Servers["local"].IsEnabled() || got.Servers["remote"].IsEnabled() {
			t.Errorf("%s servers = %+v", name, got.Servers)
		}
	}
	data, _ := os.ReadFile(filepath.Join(dir, "mcp.yaml"))
	if !strings.Contains(string(data), "servers:") {
		t.Errorf("mcp.yaml content = %q", data)
	}
}

func TestValidateMergeAndPaths(t *testing.T) {
	if err := Validate("x", Server{}); err == nil {
		t.Errorf("empty server accepted")
	}
	if err := Validate("x", Server{Command: "c", URL: "u"}); err == nil {
		t.Errorf("both command/url accepted")
	}
	if err := Validate("x", Server{Command: "c", Exposure: "bogus"}); err == nil {
		t.Errorf("bad exposure accepted")
	}
	if err := Validate("x", Server{Command: "c", Exposure: "deferred"}); err != nil {
		t.Errorf("valid server rejected: %v", err)
	}
	dir := t.TempDir()
	ws := t.TempDir()
	user := Config{Servers: map[string]Server{"a": {Command: "ua", Exposure: "direct"}, "b": {Command: "ub"}}}
	proj := Config{Servers: map[string]Server{"a": {Command: "pa"}, "c": {URL: "http://x"}}}
	_ = Save(GlobalPath(dir), user)
	_ = Save(ProjectPath(ws), proj)
	eff, err := Effective(dir, ws)
	if err != nil {
		t.Fatal(err)
	}
	if eff.Servers["a"].Command != "pa" || eff.Servers["b"].Command != "ub" || eff.Servers["c"].URL != "http://x" {
		t.Errorf("effective = %+v", eff.Servers)
	}
	if filepath.Base(GlobalPath(dir)) != "mcp.yaml" || filepath.Base(ProjectPath(ws)) != "mcp.yaml" {
		t.Errorf("default paths not YAML")
	}
}

// EOF: "config_test.go"
