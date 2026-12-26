// File: "redaction_templates_test.go"

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactionTemplatesCommand(t *testing.T) {
	s := setupTestSession(t)
	out := s.handleCommand("/redaction templates")
	if strings.Contains(out, "unknown operation") || strings.Contains(out, "unknown path") {
		t.Fatalf("/redaction templates rejected: %q", out)
	}
	if !strings.Contains(out, "version: 1") || !strings.Contains(out, "templates:") {
		head := out
		if len(head) > 200 {
			head = head[:200]
		}
		t.Fatalf("/redaction templates output is not the embedded YAML: %q", head)
	}
}

func TestRedactionTemplatesWriteCommand(t *testing.T) {
	dir := t.TempDir()
	s := setupTestSession(t)
	t.Setenv("WE_AGENT_DIR", dir)
	out := s.handleCommand("/redaction templates write")
	if strings.Contains(out, "error:") || !strings.Contains(out, "redaction templates written") {
		t.Fatalf("/redaction templates write = %q", out)
	}
	path := filepath.Join(dir, "redaction-templates.yaml")
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "version: 1") {
		t.Fatalf("templates file missing: %v %q", err, data)
	}
	if out := s.handleCommand("/redaction templates write"); !strings.Contains(out, "already exists") {
		t.Fatalf("second write must fail closed: %q", out)
	}
	if out := s.handleCommand("/redaction templates write force"); strings.Contains(out, "error:") {
		t.Fatalf("force write = %q", out)
	}
}

// EOF: "redaction_templates_test.go"
