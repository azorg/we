// File: "resources_boundary_test.go"

package config

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestResolveResourcesClassifiesAndDeduplicatesLocalPaths(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	root := filepath.Join(dir, "container")
	ext := filepath.Join(dir, "extension")
	manifest := filepath.Join(ext, "manifest.json")
	otherFile := filepath.Join(dir, "notes.txt")
	writeBoundaryFixture(t, manifest, `{"name":"example"}`)
	writeBoundaryFixture(t, otherFile, "not a manifest")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	cfg.Extensions.Paths = []string{" explicit ", "explicit", " "}
	cfg.Extensions.Sources = []string{"", root, ext, otherFile}
	cfg.Extensions.Catalogs = []string{manifest, root, ext}
	cfg.Skills = []string{" skills-dir ", "", "skills-dir"}
	cfg.Prompts = []string{" prompts-dir ", "", "prompts-dir"}
	cfg.Themes = []string{" themes-dir ", "", "themes-dir"}
	cfg.Packages = []PackageConfig{{Source: " "}, {Source: "notes.txt"}}
	got := cfg.ResolveResources()
	if got.AgentDir != dir || got.ExtensionDir != filepath.Join(dir, "ext") || got.PackageCount != 0 {
		t.Fatalf("unexpected resource locations or package count: %+v", got)
	}
	for _, tc := range []struct {
		name      string
		got, want []string
	}{
		{"roots", got.ExtensionRoots, []string{root}},
		{"discovered extensions", got.ExtensionPaths, []string{ext, manifest}},
		{"declared extensions", got.DeclaredExtensionPaths, []string{"explicit"}},
		{"skills", got.SkillPaths, []string{"skills-dir"}},
		{"prompts", got.PromptPaths, []string{"prompts-dir"}},
		{"themes", got.ThemePaths, []string{"themes-dir"}},
	} {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, tc.got, tc.want)
		}
	}
	if len(got.Warnings) != 2 || !strings.Contains(got.Warnings[0], "not an extension directory or manifest") ||
		!strings.Contains(got.Warnings[1], `package "notes.txt" skipped: not a directory`) {
		t.Fatalf("unexpected warnings: %v", got.Warnings)
	}
}

func TestResolveResourcesPackageManifestFilteringAndFallback(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	for file, content := range map[string]string{
		"custom/package.json":                           `{"pi":{"extensions":["ext","","missing-dir","[","nothing-*.md"],"skills":["single","skills"],"themes":[]}}`,
		"custom/ext/manifest.json":                      `{"name":" published "}`,
		"custom/single/SKILL.md":                        "---\r\ndescription: single\r\nname: 'direct'\r\n---\r\n",
		"custom/skills/flat.md":                         "---\nname: incomplete",
		"custom/skills/ignored.txt":                     "ignore",
		"custom/skills/not-a-skill/README.md":           "ignore",
		"custom/prompts/yes.md":                         "---\nname: selected\n---\n",
		"custom/prompts/no.md":                          "plain markdown",
		"custom/prompts/sub/ignore.md":                  "ignore",
		"custom/prompts/ignore.txt":                     "ignore",
		"custom/themes/hidden.yaml":                     "theme: hidden",
		"fallback/package.json":                         `{`,
		"fallback/extensions/note.txt":                  "ignore",
		"fallback/extensions/not-an-extension/note.txt": "ignore",
		"fallback/themes/a.YML":                         "theme: a",
		"fallback/themes/b.json":                        `{}`,
		"fallback/themes/c.yaml":                        "theme: c",
		"fallback/themes/ignored.txt":                   "ignore",
		"fallback/themes/sub/ignored.yaml":              "ignore",
	} {
		writeBoundaryFixture(t, filepath.Join(dir, filepath.FromSlash(file)), content)
	}
	cfg := Default()
	cfg.Packages = []PackageConfig{
		{Source: "custom", Extensions: []string{"published"}, Skills: []string{" ", "[", "direct", "./skills/"}, Prompts: []string{"select*"}},
		{Source: "fallback"},
	}
	got := cfg.ResolveResources()
	wantPaths := func(paths ...string) []string {
		for i, path := range paths {
			paths[i] = filepath.Join(dir, filepath.FromSlash(path))
		}
		return paths
	}
	if got.PackageCount != 2 || !reflect.DeepEqual(got.ExtensionPaths, wantPaths("custom/ext")) ||
		!reflect.DeepEqual(got.PackageSkills, wantPaths("custom/single", "custom/skills/flat.md")) ||
		!reflect.DeepEqual(got.PackagePrompts, wantPaths("custom/prompts/yes.md")) ||
		!reflect.DeepEqual(got.PackageThemes, wantPaths("fallback/themes/a.YML", "fallback/themes/b.json", "fallback/themes/c.yaml")) {
		t.Fatalf("unexpected package resources: %+v", got)
	}
	wantWarnings := []string{`"missing-dir" not found`, `invalid pattern "["`, `"nothing-*.md" matched nothing`, `package "fallback": package.json:`}
	if len(got.Warnings) != len(wantWarnings) {
		t.Fatalf("warnings = %v, want %d warnings", got.Warnings, len(wantWarnings))
	}
	for i, want := range wantWarnings {
		if !strings.Contains(got.Warnings[i], want) {
			t.Errorf("warning %d = %q, want it to contain %q", i, got.Warnings[i], want)
		}
	}
}

// EOF: "resources_boundary_test.go"
