// File: "state_filter_test.go"

package ext

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtensionEnabledConfigFilter(t *testing.T) {
	dir := t.TempDir()
	if !ExtensionEnabled(dir, "alpha", nil, nil) {
		t.Fatalf("default should be enabled")
	}
	if err := SetEnabled(dir, "alpha", false); err != nil {
		t.Fatal(err)
	}
	if ExtensionEnabled(dir, "alpha", nil, nil) {
		t.Fatalf("persisted disabled state ignored")
	}
	if !ExtensionEnabled(dir, "alpha", []string{"alpha"}, nil) {
		t.Fatalf("enabled list should override persisted state")
	}
	if ExtensionEnabled(dir, "alpha", []string{"alpha"}, []string{"alpha"}) {
		t.Fatalf("disabled list must win over enabled list")
	}
	if ExtensionEnabled(dir, "beta", []string{"alpha"}, nil) {
		t.Fatalf("non-empty enabled list must exclude unlisted extensions")
	}
	if !ExtensionEnabled(dir, "beta", []string{"alpha", "beta"}, nil) {
		t.Fatalf("listed extension should be enabled")
	}
	if err := SetEnabled(dir, "beta", false); err != nil {
		t.Fatal(err)
	}
	if ExtensionEnabled(dir, "beta", nil, nil) {
		t.Fatalf("persisted disabled beta should be disabled")
	}
	if ExtensionEnabled(dir, "beta", nil, []string{"beta"}) {
		t.Fatalf("disabled list should disable beta")
	}
}

func TestSkillDisableModelInvocationFrontmatter(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "hidden"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "shown"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "hidden", "SKILL.md"), []byte("---\nname: hidden\ndescription: hidden skill\ndisable-model-invocation: true\n---\nHidden body.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "shown", "SKILL.md"), []byte("---\nname: shown\ndescription: shown skill\n---\nShown body.\n"), 0o644)
	skills := LoadSkills(root)
	if len(skills) != 2 {
		t.Fatalf("skills = %+v", skills)
	}
	byName := map[string]Skill{}
	for _, sk := range skills {
		byName[sk.Name] = sk
	}
	if !byName["hidden"].DisableModelInvocation {
		t.Errorf("hidden skill DisableModelInvocation = false")
	}
	if byName["shown"].DisableModelInvocation {
		t.Errorf("shown skill DisableModelInvocation = true")
	}
	explicit := LoadSkillPaths(filepath.Join(root, "hidden"))
	if len(explicit) != 1 || !explicit[0].DisableModelInvocation {
		t.Errorf("LoadSkillPaths hidden = %+v", explicit)
	}
	validated, _, err := ValidateSkill(filepath.Join(root, "hidden"))
	if err != nil || !validated.DisableModelInvocation {
		t.Errorf("ValidateSkill hidden = %+v err=%v", validated, err)
	}
}

// EOF: "state_filter_test.go"
