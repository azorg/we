// File: "manual_test.go"

package redact

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/redact/detect"
)

func manualPath(name string) string {
	return filepath.Join("..", "..", "doc", "manual", name)
}

func Test_ManualAppendixDocumentsTemplateFormatAndExamples(t *testing.T) {
	ru, err := os.ReadFile(manualPath("manual.ru.md"))
	if err != nil {
		t.Fatalf("read manual.ru.md: %v", err)
	}
	en, err := os.ReadFile(manualPath("manual.en.md"))
	if err != nil {
		t.Fatalf("read manual.en.md: %v", err)
	}
	ruText, enText := string(ru), string(en)
	if !strings.Contains(ruText, "Приложение B. Формат библиотеки шаблонов redaction") {
		t.Errorf("manual.ru.md has no Appendix B")
	}
	if !strings.Contains(enText, "Appendix B. Redaction template library format") {
		t.Errorf("manual.en.md has no Appendix B")
	}
	requiredFields := []string{
		"pattern", "capture", "captures", "validators", "replace",
		"classes", "preserve", "checksum", "dictionary", "LoadFile",
		"Options.Libraries", "surrogate", "placeholder",
	}
	for _, field := range requiredFields {
		if !strings.Contains(ruText, field) || !strings.Contains(enText, field) {
			t.Errorf("manual appendix does not document %q in both languages", field)
		}
	}
	// The embedded library example from Appendix B.3 must load and compile.
	for _, text := range []string{ruText, enText} {
		block := extractFencedYAML(text, "id: my-name")
		if block == "" {
			t.Fatalf("appendix YAML example (%s) not found", text[:20])
		}
		lib, err := detect.Load([]byte(block), "yaml")
		if err != nil {
			t.Fatalf("appendix YAML example does not load: %v", err)
		}
		if _, err := detect.Compile(lib, nil); err != nil {
			t.Fatalf("appendix YAML example does not compile: %v", err)
		}
		if len(lib.Templates) != 2 {
			t.Errorf("appendix YAML example templates = %d, want 2", len(lib.Templates))
		}
	}
}

func extractFencedYAML(text, marker string) string {
	start := strings.Index(text, "```yaml")
	for start >= 0 {
		bodyStart := start + len("```yaml\n")
		endRel := strings.Index(text[bodyStart:], "```")
		if endRel < 0 {
			return ""
		}
		block := text[bodyStart : bodyStart+endRel]
		if strings.Contains(block, marker) {
			return block
		}
		next := text[bodyStart+endRel+3:]
		idx := strings.Index(next, "```yaml")
		if idx < 0 {
			break
		}
		start = bodyStart + endRel + 3 + idx
	}
	return ""
}

// EOF: "manual_test.go"
