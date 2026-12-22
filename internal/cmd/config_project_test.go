// File: "config_project_test.go"

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

// TestConfigPathFlagProjectFile pins `we config --path FILE` (W-REQ-15):
// reading, writing, unsetting and the root form address the given file
// instead of the user config.yaml.
func TestConfigPathFlagProjectFile(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	ws := t.TempDir()
	target := filepath.Join(ws, ".we", "config.yaml")

	code, out, errOut := runMainWithIO(t, "", "config", "--path", target, "theme", "gost")
	if code != 0 || !strings.Contains(out, "config:theme: gost") {
		t.Fatalf("config --path set: code=%d out=%q err=%q", code, out, errOut)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("project config.yaml not written: %v", err)
	}
	if !strings.Contains(string(data), "theme: gost") {
		t.Fatalf("project config.yaml = %q", string(data))
	}
	if _, err := os.Stat(filepath.Join(agentDir, "config.yaml")); err == nil {
		t.Fatalf("--path wrote the user config.yaml")
	}
	code, out, errOut = runMainWithIO(t, "", "config", "--path", target, "theme")
	if code != 0 || strings.TrimSpace(out) != "gost" {
		t.Fatalf("config --path get: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "--path", target, "unset", "theme")
	if code != 0 || !strings.Contains(out, "reset: config:theme") {
		t.Fatalf("config --path unset: code=%d out=%q err=%q", code, out, errOut)
	}
	data, err = os.ReadFile(target)
	if err != nil {
		t.Fatalf("read project config.yaml: %v", err)
	}
	if strings.Contains(string(data), "theme: gost") {
		t.Fatalf("unset left theme in project config.yaml: %q", string(data))
	}
	// Root form without a TTY is a usage error, never a hang or a panic.
	code, _, errOut = runMainWithIO(t, "", "config", "--path", target)
	if code != 2 || !strings.Contains(errOut, "interactive menu requires a TTY") {
		t.Fatalf("config --path root: code=%d err=%q", code, errOut)
	}
	// Options before the subcommand keep working.
	code, out, errOut = runMainWithIO(t, "", "config", "--path", target, "show", "--format", "json")
	if code != 0 || !strings.Contains(out, "\"theme\"") {
		t.Fatalf("config --path show: code=%d out=%q err=%q", code, out, errOut)
	}
}

// TestModelsPathFlagProjectFile pins `we models --path FILE` (W-REQ-15).
func TestModelsPathFlagProjectFile(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	ws := t.TempDir()
	target := filepath.Join(ws, ".we", "models.yaml")

	code, out, errOut := runMainWithIO(t, "", "models", "--path", target, "provider", "add", "local", "--api", "ollama", "--base-url", "http://127.0.0.1:11434")
	if code != 0 {
		t.Fatalf("models --path provider add: code=%d out=%q err=%q", code, out, errOut)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("project models.yaml not written: %v", err)
	}
	if !strings.Contains(string(data), "local:") {
		t.Fatalf("project models.yaml = %q", string(data))
	}
	if _, err := os.Stat(filepath.Join(agentDir, "models.yaml")); err == nil {
		t.Fatalf("--path wrote the user models.yaml")
	}
	code, out, errOut = runMainWithIO(t, "", "models", "--path", target, "providers.local.api")
	if code != 0 || strings.TrimSpace(out) != "ollama" {
		t.Fatalf("models --path get: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "models", "--path", target, "unset", "providers.local.base-url")
	if code != 0 || !strings.Contains(out, "reset: models:providers.local.base-url") {
		t.Fatalf("models --path unset: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "models", "list", "--path", target)
	if code != 0 {
		t.Fatalf("models list --path: code=%d out=%q err=%q", code, out, errOut)
	}
}

// TestMCPScopeProjectAndPathFlags pins the mcp addressing options
// (W-REQ-15): --scope project [--project <ws>] and --path FILE reach the
// operations, the path forms and `edit`.
func TestMCPScopeProjectAndPathFlags(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	ws := t.TempDir()
	target := filepath.Join(ws, ".we", "mcp.yaml")

	code, out, errOut := runMainWithIO(t, "", "mcp", "add", "proj", "--command", "/bin/echo", "--scope", "project", "--project", ws)
	if code != 0 || !strings.Contains(out, target) {
		t.Fatalf("mcp add --scope project: code=%d out=%q err=%q", code, out, errOut)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("project mcp.yaml not written: %v", err)
	}
	if !strings.Contains(string(data), "proj:") {
		t.Fatalf("project mcp.yaml = %q", string(data))
	}
	if _, err := os.Stat(filepath.Join(agentDir, "mcp.yaml")); err == nil {
		t.Fatalf("--scope project wrote the user mcp.yaml")
	}
	// Path form reads and writes the project file.
	code, out, errOut = runMainWithIO(t, "", "mcp", "--scope", "project", "--project", ws, "servers.proj.command")
	if code != 0 || strings.TrimSpace(out) != "/bin/echo" {
		t.Fatalf("mcp --scope project get: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "mcp", "--scope", "project", "--project", ws, "servers.proj.command", "/bin/true")
	if code != 0 {
		t.Fatalf("mcp --scope project set: code=%d out=%q err=%q", code, out, errOut)
	}
	// edit honours --scope project.
	code, out, errOut = runMainWithIO(t, "", "mcp", "edit", "proj", "--command", "/bin/ls", "--scope", "project", "--project", ws)
	if code != 0 {
		t.Fatalf("mcp edit --scope project: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "mcp", "--scope", "project", "--project", ws, "servers.proj.command")
	if code != 0 || strings.TrimSpace(out) != "/bin/ls" {
		t.Fatalf("mcp edit did not write the project file: code=%d out=%q err=%q", code, out, errOut)
	}
	// list --scope project shows only the project overlay.
	code, out, errOut = runMainWithIO(t, "", "mcp", "list", "--scope", "project", "--project", ws)
	if code != 0 || !strings.Contains(out, "proj") {
		t.Fatalf("mcp list --scope project: code=%d out=%q err=%q", code, out, errOut)
	}
	// The user file does not see the project-only server.
	code, _, errOut = runMainWithIO(t, "", "mcp", "servers.proj.command")
	if code == 0 {
		t.Fatalf("global mcp path read a project-only server")
	}
	// --path FILE addresses an explicit file for operations and paths.
	explicit := filepath.Join(t.TempDir(), "mcp.yaml")
	code, out, errOut = runMainWithIO(t, "", "mcp", "--path", explicit, "add", "other", "--command", "/bin/echo")
	if code != 0 || !strings.Contains(out, explicit) {
		t.Fatalf("mcp --path add: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "mcp", "--path", explicit, "servers.other.command")
	if code != 0 || strings.TrimSpace(out) != "/bin/echo" {
		t.Fatalf("mcp --path get: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "mcp", "--path", explicit, "unset", "servers.other.enabled")
	if code != 0 {
		t.Fatalf("mcp --path unset: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "mcp", "list", "--path", explicit)
	if code != 0 || !strings.Contains(out, "other") {
		t.Fatalf("mcp list --path: code=%d out=%q err=%q", code, out, errOut)
	}
	// Invalid scope values fail closed.
	code, _, errOut = runMainWithIO(t, "", "mcp", "--scope", "bogus", "list")
	if code != 2 || !strings.Contains(errOut, "invalid --scope") {
		t.Fatalf("mcp --scope bogus: code=%d err=%q", code, errOut)
	}
}

// TestConfigTreeAddressesProjectFile pins the interactive tree on a project
// file addressed by --path FILE (W-REQ-15): edits land in that file only.
func TestConfigTreeAddressesProjectFile(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	ws := t.TempDir()
	target := filepath.Join(ws, ".we", "config.yaml")
	svc := newConfigService(target, false)

	var out, errOut bytes.Buffer
	kr := &scriptConfigKeys{keys: []string{"t", "h", "e", "m", "e", "enter", "tab", "enter", "ctrl+c"}}
	code := runConfigTreeWithKeys(IO{Stdout: &out, Stderr: &errOut}, svc, config.BranchConfig, kr)
	if code != 0 {
		t.Fatalf("project tree: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("project config.yaml not written: %v (out=%q)", err, out.String())
	}
	if !strings.Contains(string(data), "theme:") {
		t.Fatalf("project config.yaml = %q", string(data))
	}
	if strings.Contains(string(data), "theme: dark") {
		t.Fatalf("tree edit did not change the theme: %q", string(data))
	}
	if _, err := os.Stat(filepath.Join(agentDir, "config.yaml")); err == nil {
		t.Fatalf("project tree wrote the user config.yaml")
	}
}

// TestProjectPermissionsFileIsReadOnly pins W-REQ-14: `.we/permissions.yaml`
// is a narrowing policy that commands never write; grants go to the user
// permissions.yaml keyed by workspace and the project file stays untouched.
func TestProjectPermissionsFileIsReadOnly(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	ws := t.TempDir()
	projectFile := filepath.Join(ws, ".we", "permissions.yaml")
	if err := os.MkdirAll(filepath.Dir(projectFile), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	content := "rules:\n  - tool: bash\n    resource: \"rm -rf *\"\n    effect: deny\n"
	if err := os.WriteFile(projectFile, []byte(content), 0o600); err != nil {
		t.Fatalf("write project permissions: %v", err)
	}
	code, out, errOut := runMainWithIO(t, "", "permissions", "list", "--project", ws)
	if code != 0 || !strings.Contains(out, "project-file") || !strings.Contains(out, "deny") {
		t.Fatalf("permissions list --project: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "permissions", "allow", "read", "README.md", "--project", ws)
	if code != 0 {
		t.Fatalf("permissions allow: code=%d out=%q err=%q", code, out, errOut)
	}
	after, err := os.ReadFile(projectFile)
	if err != nil {
		t.Fatalf("read project permissions: %v", err)
	}
	if string(after) != content {
		t.Fatalf("commands modified the project permissions file: %q", string(after))
	}
	if _, err := os.Stat(filepath.Join(agentDir, "permissions.yaml")); err != nil {
		t.Fatalf("grant was not written to the user permissions.yaml: %v", err)
	}
}

// EOF: "config_project_test.go"
