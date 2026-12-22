// File: "resources_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEffectiveAgentDirAndExtensionDirPrecedence(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", "")
	cfg := Default()
	cfg.Paths.AgentDir = "/cfg/agent"
	if got := cfg.EffectiveAgentDir(); got != "/cfg/agent" {
		t.Errorf("EffectiveAgentDir paths.agentDir = %q", got)
	}
	t.Setenv("WE_AGENT_DIR", "/env/agent")
	if got := cfg.EffectiveAgentDir(); got != "/env/agent" {
		t.Errorf("EffectiveAgentDir WE_AGENT_DIR = %q, want /env/agent", got)
	}
	t.Setenv("WE_AGENT_DIR", "")
	cfg.Paths.ExtensionDir = "/cfg/extdir"
	cfg.Extensions.Dir = "/cfg/extensions-dir"
	if got := cfg.EffectiveExtensionDir(); got != "/cfg/extensions-dir" {
		t.Errorf("EffectiveExtensionDir extensions.dir = %q", got)
	}
	cfg.Extensions.Dir = ""
	if got := cfg.EffectiveExtensionDir(); got != "/cfg/extdir" {
		t.Errorf("EffectiveExtensionDir paths.extensionDir = %q", got)
	}
	cfg.Paths.ExtensionDir = ""
	if got := cfg.EffectiveExtensionDir(); got != filepath.Join("/cfg/agent", "ext") {
		t.Errorf("EffectiveExtensionDir default = %q", got)
	}
}

func TestNormalizeAndApplyDefaultPermissions(t *testing.T) {
	valid, warnings := NormalizeDefaultPermissions([]string{"fs", " NET ", "bogus", "fs"})
	if len(valid) != 2 || valid[0] != "fs" || valid[1] != "net" {
		t.Fatalf("valid = %v", valid)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "bogus") {
		t.Fatalf("warnings = %v", warnings)
	}
	manifest := map[string]any{"fs": map[string]any{"read": []any{"allowed.txt"}}}
	merged := ApplyDefaultPermissions(manifest, []string{"fs", "net", "bogus"})
	if _, ok := merged["fs"].(map[string]any); !ok {
		t.Fatalf("manifest fs permission was overwritten: %v", merged)
	}
	if merged["net"] != true {
		t.Fatalf("default net permission missing: %v", merged)
	}
	if _, exists := merged["bogus"]; exists {
		t.Fatalf("unknown default permission granted: %v", merged)
	}
}

func TestResolveResourcesPackagesAndWarnings(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", "")
	// Package under the agent directory: conventional subdirs plus package.json pi paths.
	pkgDir := filepath.Join(agentDir, "pkg-one")
	for _, dir := range []string{
		filepath.Join(pkgDir, "extensions", "pkgext"),
		filepath.Join(pkgDir, "skills", "pkgskill"),
		filepath.Join(pkgDir, "prompts"),
		filepath.Join(pkgDir, "themes"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(pkgDir, "package.json"), []byte(`{"pi":{"prompts":["prompts/*.md"],"themes":["themes/custom.yaml"]}}`), 0o644)
	_ = os.WriteFile(filepath.Join(pkgDir, "extensions", "pkgext", "manifest.yaml"), []byte("name: pkgext\nversion: 0.1.0\napi_version: \"1\"\nruntime: prompt\ndescription: pkg ext\nentry: prompt.md\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pkgDir, "skills", "pkgskill", "SKILL.md"), []byte("---\nname: pkgskill\ndescription: pkg skill\n---\nBody.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pkgDir, "prompts", "pkgprompt.md"), []byte("Pkg prompt.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pkgDir, "themes", "custom.yaml"), []byte("header: \"#000000\"\n"), 0o644)

	// Filter package selects only one skill name and ignores the other.
	cfg := Default()
	cfg.Paths.AgentDir = agentDir
	cfg.Extensions.Dir = filepath.Join(agentDir, "ext-dir")
	cfg.Extensions.Sources = []string{filepath.Join(agentDir, "src-root"), "npm:remote"}
	cfg.Extensions.Catalogs = []string{"https://example.com/catalog"}
	cfg.Extensions.DefaultPermissions = []string{"fs", "unknown-cap"}
	cfg.Packages = []PackageConfig{
		{Source: "./pkg-one", Skills: []string{"pkgskill"}, Extensions: []string{"pkgext"}, Prompts: []string{"pkgprompt"}},
		{Source: "npm:not-local"},
		{Source: "./missing-pkg"},
	}
	res := cfg.ResolveResources()
	if res.AgentDir != agentDir {
		t.Fatalf("AgentDir = %q", res.AgentDir)
	}
	if res.ExtensionDir != filepath.Join(agentDir, "ext-dir") {
		t.Fatalf("ExtensionDir = %q", res.ExtensionDir)
	}
	if res.PackageCount != 1 {
		t.Fatalf("PackageCount = %d, want 1", res.PackageCount)
	}
	if len(res.ExtensionPaths) != 1 || filepath.Base(res.ExtensionPaths[0]) != "pkgext" {
		t.Fatalf("package extensions = %v", res.ExtensionPaths)
	}
	if len(res.PackageSkills) != 1 || filepath.Base(res.PackageSkills[0]) != "pkgskill" {
		t.Fatalf("package skills = %v", res.PackageSkills)
	}
	if len(res.PackagePrompts) != 1 || filepath.Base(res.PackagePrompts[0]) != "pkgprompt.md" {
		t.Fatalf("package prompts = %v", res.PackagePrompts)
	}
	if len(res.PackageThemes) != 1 || filepath.Base(res.PackageThemes[0]) != "custom.yaml" {
		t.Fatalf("package themes = %v", res.PackageThemes)
	}
	if len(res.DefaultPermissions) != 1 || res.DefaultPermissions[0] != "fs" {
		t.Fatalf("DefaultPermissions = %v", res.DefaultPermissions)
	}
	joined := strings.Join(res.Warnings, "\n")
	for _, want := range []string{"npm:remote", "https://example.com/catalog", "npm:not-local", "unknown-cap", "missing-pkg"} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings missing %q: %v", want, res.Warnings)
		}
	}

	// autoload false skips resources but still counts the local package.
	disabled := cfg
	disabled.Packages = []PackageConfig{{Source: "./pkg-one", Autoload: boolPtr(false)}}
	resDisabled := disabled.ResolveResources()
	if resDisabled.PackageCount != 1 || len(resDisabled.ExtensionPaths) != 0 || len(resDisabled.PackageSkills) != 0 || len(resDisabled.PackagePrompts) != 0 || len(resDisabled.PackageThemes) != 0 {
		t.Fatalf("autoload=false resources = %+v", resDisabled)
	}
}

// EOF: "resources_test.go"
