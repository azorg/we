// File: "public_test.go"

package main

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/handbook"
)

func TestPublicCopy(t *testing.T) {
	const sample = "[Guide](doc/manual/manual.en.md) [example](https://example.org) AGENTS.md\n"
	for _, lang := range []string{"ru", "en"} {
		text := sample + "[details](../doc/SPEC/SPEC.md#x) [rules](AGENTS.md)\n- Status: `doc/ai/STATE.md`\n"
		if got := publicCopy(text, lang); got != sample+"details rules\n" {
			t.Fatalf("%s: %q", lang, got)
		}
	}
	files := map[string]string{"internal/handbook/content/aliases.tsv": "doc/ai/STATE.md"}
	if !strings.Contains(strings.Join(validate(t.TempDir(), &glossaryData{}, files), "\n"), "internal reference:") {
		t.Fatal("unchecked internal reference")
	}
}

func TestPublicExport(t *testing.T) {
	for _, lang := range handbook.Languages() {
		full := handbook.Full(lang, "test")
		blocked := []string{"doc/ai/", "doc/SPEC/", "doc/GLOSSARY.md", "CODING-STANDARD.md", "CODING-STANDARD-LUA.md", "](AGENTS.md)"}
		for _, token := range blocked {
			if strings.Contains(full, token) {
				t.Errorf("%s: internal reference %s", lang, token)
			}
		}
	}
}

// EOF: "public_test.go"
