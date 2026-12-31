// File: "ext_settings_test.go"

package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
)

const settingsFixture = `name: demo
version: 1.0.0
api_version: "1"
runtime: lua
entry: main.lua
description: Test
permissions: {settings-write: true}
config:
  flag: {type: boolean, default: false}
  color: {type: string, default: red, enum: [red, blue]}
  label: {type: string, default: label}
`

func TestExtensionSettingsCLIAndTUI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Chdir(t.TempDir())
	writeKeylessLocalModels(t, home)
	writeExtFiles(t, filepath.Join(home, "ext"), "demo", settingsFixture, `error("must not run")`)
	run := func(want int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		code := Main(append([]string{"we", "ext", "config", "demo"}, args...), IO{Stdout: &out, Stderr: &diag})
		if code != want {
			t.Fatalf("%v: %d %s %s", args, code, out.String(), diag.String())
		}
		return strings.TrimSpace(out.String())
	}
	if v := run(0); !strings.Contains(v, "flag = false (default)") {
		t.Fatal(v)
	}
	if _, err := os.Stat(filepath.Join(home, "ext-config")); !os.IsNotExist(err) {
		t.Fatal("read created settings")
	}
	run(1, "color", "green")
	run(1, "other", "1")
	if run(0, "label", "") != `""` || run(0, "flag", "true") != "true" {
		t.Fatal("wrong scalar")
	}
	if !slices.Contains(extensionSettingsChoices(nil), "demo") || !slices.Contains(extensionSettingsChoices([]string{"demo"}), "color") || !slices.Contains(extensionSettingsChoices([]string{"demo", "color"}), "blue") {
		t.Fatal("missing completion")
	}
	var out, diag bytes.Buffer
	code := Main([]string{"we", "tui", "--no-session", "--no-extensions", "--no-mcp"}, IO{Stdin: strings.NewReader("/ext config demo color blue\n/ext config demo --unset flag\n/quit\n"), Stdout: &out, Stderr: &diag})
	if code != 0 || run(0, "color") != `"blue"` || run(0, "flag") != "false" {
		t.Fatalf("tui: %d %s %s", code, out.String(), diag.String())
	}
	if _, err := os.Stat(filepath.Join(home, "config.yaml")); !os.IsNotExist(err) {
		t.Fatal("host configuration modified")
	}
}

func TestExtensionSettingsSourceIsolation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	ws := t.TempDir()
	t.Chdir(ws)
	script := `function register() return {tools={{name="flag_read",description="test",schema={type="object"}}}} end
function invoke(name,args) local old=we.settings.get("flag"); we.settings.set("flag",false);return old end`
	writeExtFiles(t, filepath.Join(home, "ext"), "demo", settingsFixture, script)
	if _, err := extensionSettings([]string{"demo", "flag", "true"}); err != nil {
		t.Fatal(err)
	}
	invoke := func(path string, want string) {
		t.Helper()
		reg := tools.NewRegistry()
		var paths []string
		if path != "" {
			paths = []string{path}
		}
		stop, _, err := registerExtensionToolsWithPaths(reg, ws, false, paths, path != "")
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
		tool, ok := reg.Get("flag_read")
		if !ok {
			t.Fatal("tool missing")
		}
		result, err := tool.Handler(context.Background(), ws, nil, tools.StrictPolicy())
		if err != nil || result.Output != want {
			t.Fatalf("%+v %v", result, err)
		}
	}
	other := writeExtFiles(t, ws, "unrelated", settingsFixture, script)
	invoke(other, "false")
	invoke("", "true")
	if got, err := extensionSettings([]string{"demo", "flag"}); err != nil || got != "false" {
		t.Fatal(got, err)
	}
	writeExtFiles(t, filepath.Join(ws, ".we", "ext"), "demo", settingsFixture, script)
	if _, err := extensionSettings([]string{"demo", "flag"}); err == nil {
		t.Fatal("ambiguous name accepted")
	}
}

func TestInstalledSettingsAndGrantThroughSymlinkedAgentDir(t *testing.T) {
	base := t.TempDir()
	realHome := filepath.Join(base, "real-we")
	linkHome := filepath.Join(base, "link-we")
	if err := os.MkdirAll(realHome, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realHome, linkHome); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WE_AGENT_DIR", linkHome)
	t.Chdir(t.TempDir())
	writeKeylessLocalModels(t, realHome)
	manifest := "name: demo\nversion: 1.0.0\napi_version: \"1\"\nruntime: lua\nentry: main.lua\ndescription: Test\npermissions: {settings-write: true, session-tasks: true}\nconfig:\n  flag: {type: boolean, default: false}\n"
	writeExtFiles(t, filepath.Join(realHome, "ext"), "demo", manifest, `error("must not run")`)
	if _, err := extensionSettings([]string{"demo", "flag", "true"}); err != nil {
		t.Fatalf("config through symlinked agent dir: %v", err)
	}
	if got, err := extensionSettings([]string{"demo", "flag"}); err != nil || got != "true" {
		t.Fatalf("read through symlinked agent dir: %q %v", got, err)
	}
	path := filepath.Join(linkHome, "ext", "demo")
	m, err := ext.LoadManifest(ext.ManifestPath(path))
	if err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	host := newExtHost(ws, false, 0, nil)
	if grant := host.capabilityGrant(linkHome, path, m, "session-tasks"); grant == nil || grant(ws) == "" {
		t.Fatal("declared capability not granted through symlinked agent dir")
	}
	// A symlinked extension directory under the user agent directory is still
	// the user's own installation.
	src := filepath.Join(base, "src")
	linked := writeExtFiles(t, src, "linked", "name: linked\nversion: 1.0.0\napi_version: \"1\"\nruntime: lua\nentry: main.lua\ndescription: Test\npermissions: {settings-write: true}\nconfig:\n  flag: {type: boolean, default: false}\n", `error("must not run")`)
	if err := os.Symlink(linked, filepath.Join(realHome, "ext", "linked")); err != nil {
		t.Fatal(err)
	}
	if _, err := extensionSettings([]string{"linked", "flag", "true"}); err != nil {
		t.Fatalf("config through symlinked extension dir: %v", err)
	}
}

// EOF: "ext_settings_test.go"
