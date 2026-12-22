// File: "parity_resources_test.go"

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/ext"
)

func writeParityFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTUIResourcesPackagesConfigAndExtensionFilter(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)

	extRoot := filepath.Join(agentDir, "custom-ext")
	for _, name := range []string{"enabledext", "disabledext"} {
		if _, err := ext.New(extRoot, name, "prompt"); err != nil {
			t.Fatal(err)
		}
	}
	pkgDir := filepath.Join(agentDir, "pkg")
	if _, err := ext.New(filepath.Join(pkgDir, "extensions"), "pkgext", "prompt"); err != nil {
		t.Fatal(err)
	}
	writeParityFile(t, filepath.Join(pkgDir, "skills", "pkgskill", "SKILL.md"), "---\nname: pkgskill\ndescription: package skill\n---\nPackage body.\n")
	writeParityFile(t, filepath.Join(pkgDir, "skills", "hiddenskill", "SKILL.md"), "---\nname: hiddenskill\ndescription: hidden\ndisable-model-invocation: true\n---\nHidden body.\n")
	writeParityFile(t, filepath.Join(pkgDir, "prompts", "pkgprompt.md"), "Package prompt $ARGUMENTS\n")
	writeParityFile(t, filepath.Join(pkgDir, "themes", "pkgtheme.yaml"), "header: \"#0a0b0c\"\n")

	cfg := config.Default()
	cfg.Extensions.Dir = extRoot
	cfg.Extensions.Disabled = []string{"disabledext"}
	cfg.Packages = []config.PackageConfig{{Source: "./pkg"}}

	var catalogs [][]core.SkillCatalogEntry
	s := &session{
		opts: Options{WorkDir: ws, Config: cfg},
		cfg:  cfg,
		skillsChanged: func(entries []core.SkillCatalogEntry) {
			catalogs = append(catalogs, append([]core.SkillCatalogEntry(nil), entries...))
		},
	}
	s.loadResources()
	hasSkill := func(name string) bool {
		for _, sk := range s.skills {
			if sk.Name == name {
				return true
			}
		}
		return false
	}
	if !hasSkill("pkgskill") || !hasSkill("hiddenskill") {
		t.Errorf("package skills not loaded: %+v", s.skills)
	}
	hasPrompt := false
	for _, pr := range s.prompts {
		if pr.Name == "pkgprompt" {
			hasPrompt = true
		}
	}
	if !hasPrompt {
		t.Errorf("package prompt missing: %+v", s.prompts)
	}
	if _, ok := s.lookupTheme("pkgtheme"); !ok {
		t.Errorf("package theme missing: %+v", s.extraThemes)
	}
	items := strings.Join(s.extensionResourceItems(), "\n")
	if !strings.Contains(items, "enabledext") || !strings.Contains(items, "pkgext") {
		t.Errorf("extension resources missing configured/package extensions:\n%s", items)
	}
	if strings.Contains(items, "disabledext") {
		t.Errorf("config-disabled extension listed:\n%s", items)
	}
	if len(catalogs) == 0 {
		t.Fatalf("skills callback not called")
	}
	var names []string
	for _, e := range catalogs[len(catalogs)-1] {
		names = append(names, e.Name)
	}
	if !strings.Contains(strings.Join(names, ","), "pkgskill") || strings.Contains(strings.Join(names, ","), "hiddenskill") {
		t.Errorf("catalog entries = %v", names)
	}
}

func TestTUIReloadUpdatesSkillCatalog(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	skillPath := filepath.Join(agentDir, "skills", "review", "SKILL.md")
	writeParityFile(t, skillPath, "---\nname: review\ndescription: review skill\n---\nReview body.\n")
	cfg, err := config.LoadWorkspace("", ws, false)
	if err != nil {
		t.Fatal(err)
	}
	var catalogs [][]core.SkillCatalogEntry
	s := &session{
		opts: Options{WorkDir: ws, Config: cfg},
		cfg:  cfg,
		skillsChanged: func(entries []core.SkillCatalogEntry) {
			catalogs = append(catalogs, append([]core.SkillCatalogEntry(nil), entries...))
		},
	}
	s.loadResources()
	if len(catalogs) == 0 || len(catalogs[len(catalogs)-1]) != 1 || catalogs[len(catalogs)-1][0].Name != "review" {
		t.Fatalf("initial catalog = %+v", catalogs)
	}
	writeParityFile(t, skillPath, "---\nname: review\ndescription: review skill\ndisable-model-invocation: true\n---\nReview body.\n")
	_ = s.reloadConfig()
	if len(catalogs) < 2 {
		t.Fatalf("/reload did not refresh skills callback: %d calls", len(catalogs))
	}
	if len(catalogs[len(catalogs)-1]) != 0 {
		t.Errorf("reloaded catalog includes disable-model-invocation skill: %+v", catalogs[len(catalogs)-1])
	}
	if len(s.skills) != 1 || s.skills[0].Name != "review" {
		t.Errorf("reload dropped skill resource: %+v", s.skills)
	}
}

// EOF: "parity_resources_test.go"
