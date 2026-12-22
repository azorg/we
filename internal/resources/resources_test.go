// File: "resources_test.go"

package resources

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/ext"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveLoadsConfigPackagesAndExplicitResources(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	writeTestFile(t, filepath.Join(agentDir, "skills", "disc", "SKILL.md"), "---\nname: disc\ndescription: discovered\n---\nDisc body.\n")
	writeTestFile(t, filepath.Join(agentDir, "prompts", "disc.md"), "Discovered prompt $ARGUMENTS\n")

	pkgDir := filepath.Join(agentDir, "pkg")
	writeTestFile(t, filepath.Join(pkgDir, "skills", "pkgskill", "SKILL.md"), "---\nname: pkgskill\ndescription: package skill\n---\nPkg body.\n")
	writeTestFile(t, filepath.Join(pkgDir, "prompts", "pkgprompt.md"), "Package prompt.\n")
	writeTestFile(t, filepath.Join(pkgDir, "themes", "pkgtheme.yaml"), "header: \"#010101\"\n")

	cfgDir := filepath.Join(t.TempDir(), "cfgskill")
	writeTestFile(t, filepath.Join(cfgDir, "SKILL.md"), "---\nname: cfgskill\ndescription: configured\n---\nCfg body.\n")
	cfgPromptDir := filepath.Join(t.TempDir(), "cfgprompt.md")
	writeTestFile(t, cfgPromptDir, "Configured prompt $1.\n")
	flagSkillDir := filepath.Join(t.TempDir(), "flagskill")
	writeTestFile(t, filepath.Join(flagSkillDir, "SKILL.md"), "---\nname: flagskill\ndescription: flag\n---\nFlag body.\n")
	flagPrompt := filepath.Join(t.TempDir(), "flagprompt.md")
	writeTestFile(t, flagPrompt, "Flag prompt $ARGUMENTS.\n")
	cfgTheme := filepath.Join(t.TempDir(), "cfgtheme.yaml")
	writeTestFile(t, cfgTheme, "header: \"#020202\"\n")
	flagTheme := filepath.Join(t.TempDir(), "flagtheme.yaml")
	writeTestFile(t, flagTheme, "header: \"#030303\"\n")

	cfg := config.Default()
	cfg.Skills = []string{cfgDir}
	cfg.Prompts = []string{cfgPromptDir}
	cfg.Themes = []string{cfgTheme}
	cfg.Packages = []config.PackageConfig{{Source: "./pkg"}}

	res := Resolve(Options{
		Config:      cfg,
		WorkDir:     ws,
		Trusted:     false,
		SkillPaths:  []string{flagSkillDir},
		PromptPaths: []string{flagPrompt},
		ThemePaths:  []string{flagTheme},
	})
	skillNames := map[string]bool{}
	for _, sk := range res.Skills {
		skillNames[sk.Name] = true
	}
	for _, want := range []string{"disc", "pkgskill", "cfgskill", "flagskill"} {
		if !skillNames[want] {
			t.Errorf("skills missing %q: %v", want, skillNames)
		}
	}
	promptNames := map[string]bool{}
	for _, pr := range res.Prompts {
		promptNames[pr.Name] = true
	}
	for _, want := range []string{"disc", "pkgprompt", "cfgprompt", "flagprompt"} {
		if !promptNames[want] {
			t.Errorf("prompts missing %q: %v", want, promptNames)
		}
	}
	themeFiles := map[string]bool{}
	for _, p := range res.ThemePaths {
		themeFiles[filepath.Base(p)] = true
	}
	for _, want := range []string{"flagtheme.yaml", "cfgtheme.yaml", "pkgtheme.yaml"} {
		if !themeFiles[want] {
			t.Errorf("theme paths missing %q: %v", want, res.ThemePaths)
		}
	}

	// --no-skills/--no-prompt-templates disable discovery and packages but
	// explicit/configured paths still load.
	resNo := Resolve(Options{
		Config:      cfg,
		WorkDir:     ws,
		SkillPaths:  []string{flagSkillDir},
		NoSkills:    true,
		PromptPaths: []string{flagPrompt},
		NoPrompts:   true,
		ThemePaths:  []string{flagTheme},
		NoThemes:    true,
	})
	noSkills := map[string]bool{}
	for _, sk := range resNo.Skills {
		noSkills[sk.Name] = true
	}
	if noSkills["disc"] || noSkills["pkgskill"] || !noSkills["cfgskill"] || !noSkills["flagskill"] {
		t.Errorf("--no-skills skills = %v", noSkills)
	}
	noPrompts := map[string]bool{}
	for _, pr := range resNo.Prompts {
		noPrompts[pr.Name] = true
	}
	if noPrompts["disc"] || noPrompts["pkgprompt"] || !noPrompts["cfgprompt"] || !noPrompts["flagprompt"] {
		t.Errorf("--no-prompt-templates prompts = %v", noPrompts)
	}
	noThemes := map[string]bool{}
	for _, p := range resNo.ThemePaths {
		noThemes[filepath.Base(p)] = true
	}
	if noThemes["pkgtheme.yaml"] || !noThemes["flagtheme.yaml"] || !noThemes["cfgtheme.yaml"] {
		t.Errorf("--no-themes theme paths = %v", resNo.ThemePaths)
	}
}

func TestExpandCommandAndSkillCatalog(t *testing.T) {
	skills := []ext.Skill{
		{Name: "review", Description: "code review", Content: "Review $ARGUMENTS", Path: "/skills/review/SKILL.md"},
		{Name: "hidden", Description: "hidden", Content: "Hidden", Path: "/skills/hidden/SKILL.md", DisableModelInvocation: true},
	}
	prompts := []ext.Prompt{{Name: "fix", Content: "Fix $1 in $ARGUMENTS", Path: "/prompts/fix.md"}}

	out, ok := ExpandCommand("/fix bug file.go", skills, prompts, true)
	if !ok || out != "Fix bug in bug file.go" {
		t.Errorf("ExpandCommand prompt = %q ok=%v", out, ok)
	}
	out, ok = ExpandCommand("/skill:review src", skills, prompts, true)
	if !ok || !strings.Contains(out, "Review $ARGUMENTS") || !strings.Contains(out, "src") {
		t.Errorf("ExpandCommand skill = %q ok=%v", out, ok)
	}
	if _, ok := ExpandCommand("/skill:review src", skills, prompts, false); ok {
		t.Errorf("ExpandCommand skill succeeded with skill commands disabled")
	}
	if _, ok := ExpandCommand("/unknown arg", skills, prompts, true); ok {
		t.Errorf("ExpandCommand unknown command expanded")
	}
	if _, ok := ExpandCommand("plain prompt", skills, prompts, true); ok {
		t.Errorf("ExpandCommand plain prompt expanded")
	}

	cat := SkillCatalog(skills)
	if len(cat) != 1 || cat[0].Name != "review" || cat[0].Description != "code review" || cat[0].Location != "/skills/review/SKILL.md" {
		t.Errorf("SkillCatalog = %+v", cat)
	}
}

// EOF: "resources_test.go"
