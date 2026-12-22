// File: "skills_catalog_test.go"

package core

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/tools"
)

func TestPreviewRequestSkillCatalog(t *testing.T) {
	skills := []SkillCatalogEntry{
		{Name: "review", Description: "code review", Location: "/skills/review/SKILL.md"},
	}
	req, err := PreviewRequest(Options{
		WorkDir: t.TempDir(),
		Model:   "m1",
		Skills:  skills,
	}, "hello")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<available_skills>", "<name>review</name>", "<description>code review</description>", "<location>/skills/review/SKILL.md</location>", "read tool"} {
		if !strings.Contains(req.System, want) {
			t.Errorf("system prompt missing %q:\n%s", want, req.System)
		}
	}
	if strings.Contains(req.System, "SECRET_BODY") {
		t.Errorf("skill body leaked into system prompt")
	}

	// Custom and appended system prompts still receive the catalog.
	req, err = PreviewRequest(Options{
		WorkDir:            t.TempDir(),
		Model:              "m1",
		SystemPrompt:       "custom system",
		AppendSystemPrompt: "appended text",
		Skills:             skills,
	}, "hello")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"custom system", "appended text", "<available_skills>", "<name>review</name>"} {
		if !strings.Contains(req.System, want) {
			t.Errorf("custom system prompt missing %q:\n%s", want, req.System)
		}
	}

	// No skills means no catalog block.
	req, err = PreviewRequest(Options{WorkDir: t.TempDir(), Model: "m1"}, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(req.System, "<available_skills>") {
		t.Errorf("catalog rendered without skills:\n%s", req.System)
	}

	// No read tool means no catalog block.
	reg := tools.NewRegistry()
	req, err = PreviewRequest(Options{WorkDir: t.TempDir(), Model: "m1", Registry: reg, Skills: skills}, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(req.System, "<available_skills>") {
		t.Errorf("catalog rendered without read tool:\n%s", req.System)
	}
}

// EOF: "skills_catalog_test.go"
