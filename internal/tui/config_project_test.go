// File: "config_project_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

// projectConfigPath returns the workspace path of a project state file.
func projectConfigPath(ws, name string) string {
	return filepath.Join(ws, ".we", name)
}

func TestConfigPathFlagWritesProjectConfigFile(t *testing.T) {
	s := setupTestSession(t)
	ws := s.opts.WorkDir
	target := projectConfigPath(ws, "config.yaml")

	out := s.handleCommand("/config --path " + target + " theme gost")
	if strings.Contains(out, "error:") || !strings.Contains(out, "applied: config:theme=gost") {
		t.Fatalf("/config --path set = %q", out)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("project config.yaml not written: %v", err)
	}
	if !strings.Contains(string(data), "theme: gost") {
		t.Fatalf("project config.yaml = %q", string(data))
	}
	if _, err := os.Stat(filepath.Join(config.DefaultDir(), "config.yaml")); err == nil {
		t.Fatalf("--path wrote the user config file")
	}
	if out := s.handleCommand("/config --path " + target + " theme"); !strings.Contains(out, "config:theme=gost") {
		t.Fatalf("/config --path get = %q", out)
	}
	if out := s.handleCommand("/config --path " + target + " show"); strings.Contains(out, "error:") || !strings.Contains(out, "theme: gost") {
		t.Fatalf("/config --path show = %q", out)
	}
	if out := s.handleCommand("/config --path " + target + " validate"); strings.Contains(out, "error:") || !strings.Contains(out, "configuration valid") {
		t.Fatalf("/config --path validate = %q", out)
	}
	if out := s.handleCommand("/config --path " + target + " unset theme"); strings.Contains(out, "error:") {
		t.Fatalf("/config --path unset = %q", out)
	}
	data, err = os.ReadFile(target)
	if err != nil {
		t.Fatalf("read project config.yaml: %v", err)
	}
	if strings.Contains(string(data), "theme: gost") {
		t.Fatalf("unset left theme in project config.yaml: %q", string(data))
	}
}

func TestConfigPathFlagOpensTreeOnProjectFile(t *testing.T) {
	s := setupTestSession(t)
	ws := s.opts.WorkDir
	target := projectConfigPath(ws, "config.yaml")
	out := s.handleCommand("/config --path " + target)
	if strings.Contains(out, "error:") || s.cfgMenu == nil {
		t.Fatalf("/config --path tree = %q menu=%v", out, s.cfgMenu != nil)
	}
	// Set a leaf through the tree: the project file is written.
	if out := s.handleCommand("/config --path " + target + " theme gost"); strings.Contains(out, "error:") {
		t.Fatalf("set theme before tree edit = %q", out)
	}
	if out := s.handleCommand("/config --path " + target); strings.Contains(out, "error:") {
		t.Fatalf("reopen tree = %q", out)
	}
	ctx := context.Background()
	for i := 0; i < 4; i++ {
		s.handleKeyName(ctx, "tab", 0, nil)
	}
	if view := s.configMenuView(); len(view.Items) == 0 || view.Items[view.Selected].Value != "theme" {
		t.Fatalf("TAB to theme = %+v", view)
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	for i := 0; i < len(s.themeNames()); i++ {
		if s.configMenuView().Input == "dark" {
			break
		}
		s.handleKeyName(ctx, "tab", 0, nil)
	}
	s.handleKeyName(ctx, "enter", 0, nil)
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read project config.yaml: %v", err)
	}
	if !strings.Contains(string(data), "theme: dark") {
		t.Fatalf("tree edit did not write the project file: %q", string(data))
	}
}

func TestModelsPathFlagWritesProjectModelsFile(t *testing.T) {
	s := setupTestSession(t)
	ws := s.opts.WorkDir
	target := projectConfigPath(ws, "models.yaml")
	out := s.handleCommand("/models --path " + target + " add --provider local --model llama3.1 --api ollama --base-url http://localhost:11434")
	if strings.Contains(out, "error:") {
		t.Fatalf("/models --path provider add = %q", out)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("project models.yaml not written: %v", err)
	}
	if !strings.Contains(string(data), "local:") {
		t.Fatalf("project models.yaml = %q", string(data))
	}
	if out := s.handleCommand("/models --path " + target + " providers.local.api"); !strings.Contains(out, "models:providers.local.api=ollama") {
		t.Fatalf("/models --path get = %q", out)
	}
}

func TestMCPScopeProjectWritesProjectFile(t *testing.T) {
	s := setupTestSession(t)
	ws := s.opts.WorkDir
	target := projectConfigPath(ws, "mcp.yaml")
	out := s.handleCommand("/mcp --scope project add proj --command /bin/echo")
	if strings.Contains(out, "error:") {
		t.Fatalf("/mcp --scope project add = %q", out)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("project mcp.yaml not written: %v", err)
	}
	if !strings.Contains(string(data), "proj:") {
		t.Fatalf("project mcp.yaml = %q", string(data))
	}
	if out := s.handleCommand("/mcp --scope project servers.proj.command"); !strings.Contains(out, "mcp:servers.proj.command=/bin/echo") {
		t.Fatalf("/mcp --scope project get = %q", out)
	}
	if out := s.handleCommand("/mcp --scope project servers.proj.command /bin/true"); strings.Contains(out, "error:") {
		t.Fatalf("/mcp --scope project set = %q", out)
	}
	if out := s.handleCommand("/mcp --scope project edit proj --command /bin/ls"); strings.Contains(out, "error:") {
		t.Fatalf("/mcp --scope project edit = %q", out)
	}
	if out := s.handleCommand("/mcp --scope project --project " + ws + " servers.proj.command"); !strings.Contains(out, "mcp:servers.proj.command=/bin/ls") {
		t.Fatalf("/mcp --scope project --project get = %q", out)
	}
	if out := s.handleCommand("/mcp servers.proj.command"); !strings.Contains(out, "error:") {
		t.Fatalf("global /mcp read of a project server = %q", out)
	}
}

func TestMCPPathFlagWritesAddressedFile(t *testing.T) {
	s := setupTestSession(t)
	target := filepath.Join(t.TempDir(), "mcp.yaml")
	out := s.handleCommand("/mcp --path " + target + " add other --command /bin/echo")
	if strings.Contains(out, "error:") {
		t.Fatalf("/mcp --path add = %q", out)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("addressed mcp.yaml not written: %v", err)
	}
	if !strings.Contains(string(data), "other:") {
		t.Fatalf("addressed mcp.yaml = %q", string(data))
	}
	if out := s.handleCommand("/mcp --path " + target + " servers.other.command"); !strings.Contains(out, "mcp:servers.other.command=/bin/echo") {
		t.Fatalf("/mcp --path get = %q", out)
	}
}

func TestConfigPathFlagTreeBoundToProjectFile(t *testing.T) {
	s := setupTestSession(t)
	ws := s.opts.WorkDir
	cfgTarget := projectConfigPath(ws, "config.yaml")
	if out := s.handleCommand("/config --path " + cfgTarget); s.cfgMenu == nil || strings.Contains(out, "error:") {
		t.Fatalf("/config --path tree = %q", out)
	}
	if got := s.cfgMenu.source.base.Service().Path; got != cfgTarget {
		t.Fatalf("tree config path = %q, want %q", got, cfgTarget)
	}
	mcpTarget := projectConfigPath(ws, "mcp.yaml")
	if out := s.handleCommand("/mcp --scope project"); s.cfgMenu == nil || strings.Contains(out, "error:") {
		t.Fatalf("/mcp --scope project tree = %q", out)
	}
	if got := s.cfgMenu.source.base.Service().Path; got != mcpTarget {
		t.Fatalf("tree mcp path = %q, want %q", got, mcpTarget)
	}
	if out := s.handleCommand("/config"); s.cfgMenu == nil {
		t.Fatalf("plain /config tree = %q", out)
	}
	if got := s.cfgMenu.source.base.Service().Path; got != "" {
		t.Fatalf("plain /config tree path = %q, want the user file", got)
	}
}

func TestFileCommandTargetCompletion(t *testing.T) {
	s := setupTestSession(t)
	ws := s.opts.WorkDir
	target := projectConfigPath(ws, "config.yaml")
	if out := s.handleCommand("/config --path " + target + " theme gost"); strings.Contains(out, "error:") {
		t.Fatalf("seed project config = %q", out)
	}
	if out := s.handleCommand("/mcp --scope project add proj --command /bin/echo"); strings.Contains(out, "error:") {
		t.Fatalf("seed project mcp = %q", out)
	}
	if vals := completionValues(s, "/config "); !vals["--path"] {
		t.Fatalf("/config completion missing --path: %v", vals)
	}
	if vals := completionValues(s, "/config --path "); !vals[".we/config.yaml"] {
		t.Fatalf("/config --path completion missing .we/config.yaml: %v", vals)
	}
	if vals := completionValues(s, "/config --path "+target+" "); !vals["theme"] {
		t.Fatalf("/config --path FILE completion missing leaves: %v", vals)
	}
	if vals := completionValues(s, "/models --path "); !vals[".we/config.yaml"] && !vals[".we/models.yaml"] {
		t.Fatalf("/models --path completion missing project files: %v", vals)
	}
	if vals := completionValues(s, "/mcp "); !vals["--scope"] || !vals["--project"] || !vals["--path"] {
		t.Fatalf("/mcp completion missing addressing options: %v", vals)
	}
	scope := completionValues(s, "/mcp --scope ")
	if !scope["global"] || !scope["project"] {
		t.Fatalf("/mcp --scope completion = %v", scope)
	}
	if vals := completionValues(s, "/mcp --scope project "); !vals["servers.proj"] && !vals["list"] {
		t.Fatalf("/mcp --scope project completion = %v", vals)
	}
	if vals := completionValues(s, "/permissions "); vals["--path"] {
		t.Fatalf("/permissions must not offer --path: %v", vals)
	}
}

// EOF: "config_project_test.go"
