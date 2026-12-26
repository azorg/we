// File: "project_init_test.go"

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateProjectInstructions(t *testing.T) {
	dir := t.TempDir()
	created, err := CreateProjectInstructions(dir)
	if err != nil {
		t.Fatalf("CreateProjectInstructions: %v", err)
	}
	if len(created) != 1 || filepath.Base(created[0]) != "AGENTS.md" {
		t.Fatalf("created = %v, want only AGENTS.md", created)
	}
	data, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != ProjectInstructionsTemplate {
		t.Errorf("AGENTS.md content = %q", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Errorf("CLAUDE.md created without option: %v", err)
	}
	if _, err := CreateProjectInstructions(dir); err == nil || !strings.Contains(err.Error(), "AGENTS.md already exists") {
		t.Fatalf("second create error = %v, want AGENTS.md already exists", err)
	}
}

func TestCreateProjectInstructionsBothAndPreflight(t *testing.T) {
	dir := t.TempDir()
	created, err := CreateProjectInstructions(dir, "AGENTS.md", "CLAUDE.md", "AGENTS.md")
	if err != nil {
		t.Fatalf("CreateProjectInstructions both: %v", err)
	}
	if len(created) != 2 {
		t.Fatalf("created = %v, want 2 files", created)
	}
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !strings.Contains(string(data), "# Project instructions") {
			t.Errorf("%s content/error = %q, %v", name, data, err)
		}
	}

	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "CLAUDE.md"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateProjectInstructions(other, "AGENTS.md", "CLAUDE.md"); err == nil || !strings.Contains(err.Error(), "CLAUDE.md already exists") {
		t.Fatalf("expected CLAUDE.md exists error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(other, "AGENTS.md")); !os.IsNotExist(err) {
		t.Errorf("AGENTS.md created despite existing CLAUDE.md: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(other, "CLAUDE.md")); string(data) != "keep\n" {
		t.Errorf("existing CLAUDE.md changed to %q", data)
	}
}

func TestCreateProjectInstructionsValidation(t *testing.T) {
	dir := t.TempDir()
	if _, err := CreateProjectInstructions(dir, "OTHER.md"); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Errorf("unsupported name error = %v", err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateProjectInstructions(file); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("file dir error = %v", err)
	}
	if _, err := CreateProjectInstructions(filepath.Join(dir, "missing")); err == nil {
		t.Errorf("missing dir: expected error")
	}
}

func TestContextFilesReloadAfterCreate(t *testing.T) {
	dir := t.TempDir()
	if got := ContextFiles(dir); got != "" {
		t.Fatalf("ContextFiles before create = %q, want empty", got)
	}
	if _, err := CreateProjectInstructions(dir); err != nil {
		t.Fatal(err)
	}
	if got := ContextFiles(dir); !strings.Contains(got, "# Project instructions") {
		t.Fatalf("ContextFiles after create = %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("PROJECT-MARKER\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req, err := PreviewRequest(Options{WorkDir: dir, Model: "m1"}, "hello")
	if err != nil {
		t.Fatalf("PreviewRequest: %v", err)
	}
	if !strings.Contains(req.System, "\n# Project instructions\nPROJECT-MARKER\n") {
		t.Errorf("system prompt missing reloaded project instructions:\n%s", req.System)
	}
}

// EOF: "project_init_test.go"
