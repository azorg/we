// File: "skills_test.go"

package ext

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSkillsAndPrompts(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "skills", "review"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "skills", "review", "SKILL.md"), []byte("---\nname: review\ndescription: code review\n---\n\nReview checklist.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "prompts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "prompts", "summarize.md"), []byte("Summarize $ARGUMENTS focusing on $1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skills := LoadSkills(filepath.Join(root, "skills"))
	if len(skills) != 1 || skills[0].Name != "review" || !strings.Contains(skills[0].Content, "Review checklist") {
		t.Errorf("skills = %+v", skills)
	}
	prompts := LoadPrompts(filepath.Join(root, "prompts"))
	if len(prompts) != 1 || prompts[0].Name != "summarize" {
		t.Errorf("prompts = %+v", prompts)
	}
	if got := ExpandPrompt(prompts[0].Content, "security internals"); got != "Summarize security internals focusing on security" {
		t.Errorf("ExpandPrompt = %q", got)
	}
	fields, body, err := ParseFrontmatter("---\nname: x\n---\nbody")
	if err != nil || fields["name"] != "x" || body != "body" {
		t.Errorf("ParseFrontmatter = %v %q %v", fields, body, err)
	}
}

func TestLoadSkillAndPromptPaths(t *testing.T) {
	root := t.TempDir()
	skillDir := filepath.Join(root, "custom-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: custom\ndescription: custom skill\n---\n\nUse this skill.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	singleFile := filepath.Join(root, "solo.md")
	if err := os.WriteFile(singleFile, []byte("---\nname: solo\n---\nSolo body.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(root, "skills")
	if err := os.MkdirAll(filepath.Join(bundle, "bundle-skill"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "bundle-skill", "SKILL.md"), []byte("Bundle body.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skills := LoadSkillPaths(skillDir, singleFile, bundle, filepath.Join(root, "missing"))
	if len(skills) != 3 {
		t.Fatalf("LoadSkillPaths = %+v, want 3", skills)
	}
	names := map[string]bool{}
	for _, sk := range skills {
		names[sk.Name] = true
		if strings.TrimSpace(sk.Content) == "" {
			t.Errorf("empty skill content: %+v", sk)
		}
	}
	for _, want := range []string{"custom", "solo", "bundle-skill"} {
		if !names[want] {
			t.Errorf("LoadSkillPaths missing %q: %+v", want, skills)
		}
	}

	promptFile := filepath.Join(root, "tpl.md")
	if err := os.WriteFile(promptFile, []byte("---\nname: review\n---\nReview $ARGUMENTS\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	promptDir := filepath.Join(root, "prompts")
	if err := os.MkdirAll(promptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(promptDir, "summary.md"), []byte("Summarize $1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prompts := LoadPromptPaths(promptFile, promptDir, filepath.Join(root, "missing"))
	if len(prompts) != 2 {
		t.Fatalf("LoadPromptPaths = %+v, want 2", prompts)
	}
	pnames := map[string]bool{}
	for _, pr := range prompts {
		pnames[pr.Name] = true
	}
	if !pnames["review"] || !pnames["summary"] {
		t.Errorf("LoadPromptPaths names = %v", pnames)
	}
}

func TestValidateSkill(t *testing.T) {
	root := t.TempDir()
	validDir := filepath.Join(root, "valid")
	if err := os.MkdirAll(validDir, 0o755); err != nil {
		t.Fatal(err)
	}
	validPath := filepath.Join(validDir, "SKILL.md")
	if err := os.WriteFile(validPath, []byte("---\nname: valid\ndescription: valid skill\nversion: 1.0.0\n---\n\nDo the thing.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sk, ds, err := ValidateSkill(validDir)
	if err != nil || len(ds) != 0 || sk.Name != "valid" || !strings.Contains(sk.Content, "Do the thing") {
		t.Fatalf("ValidateSkill valid = %+v ds=%v err=%v", sk, ds, err)
	}
	if _, ds, err := ValidateSkill(validPath); err != nil || len(ds) != 0 {
		t.Errorf("ValidateSkill file = ds=%v err=%v", ds, err)
	}

	badPath := filepath.Join(root, "bad", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(badPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badPath, []byte("---\nname: Bad Name\n---\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, ds, err = ValidateSkill(badPath)
	if err != nil || len(ds) < 3 {
		t.Errorf("ValidateSkill bad = ds=%v err=%v, want name/description/content diagnostics", ds, err)
	}

	noFM := filepath.Join(root, "nofm", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(noFM), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(noFM, []byte("body without frontmatter\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ds, _ := ValidateSkill(noFM); len(ds) == 0 || ds[0].Field != "frontmatter" {
		t.Errorf("no frontmatter diagnostics = %v", ds)
	}
	unclosed := filepath.Join(root, "unclosed", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(unclosed), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unclosed, []byte("---\nname: x\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ds, _ := ValidateSkill(unclosed); len(ds) == 0 || ds[0].Field != "frontmatter" {
		t.Errorf("unclosed frontmatter diagnostics = %v", ds)
	}
	if _, _, err := ValidateSkill(filepath.Join(root, "missing")); err == nil {
		t.Errorf("missing skill file should error")
	}
}

// EOF: "skills_test.go"
