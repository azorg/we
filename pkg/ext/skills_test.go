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

// EOF: "skills_test.go"
