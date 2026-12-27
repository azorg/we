// File: "main_test.go"

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseStructTag(t *testing.T) {
	if got := parseStructTag(`yaml:"foo-bar,omitempty" json:"foo-bar,omitempty"`); got != "foo-bar,omitempty" {
		t.Fatalf("parseStructTag = %q", got)
	}
	if got := parseStructTag(`json:"-"`); got != "-" {
		t.Fatalf("parseStructTag dash = %q", got)
	}
}

func TestKebabTag(t *testing.T) {
	for _, name := range []string{"default-model", "md-heading", "v2", "a"} {
		if !kebabTag.MatchString(name) {
			t.Errorf("kebabTag rejected %q", name)
		}
	}
	for _, name := range []string{"defaultModel", "validate_full", "Default"} {
		if kebabTag.MatchString(name) {
			t.Errorf("kebabTag accepted %q", name)
		}
	}
}

func TestScanFindsCamelCaseAndAllowsExternal(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("internal/own/own.go", "package own\ntype S struct { A string `json:\"camelCase\"`; B string `json:\"kebab-case\"` }\n")
	write("internal/llm/wire.go", "package llm\ntype S struct { A string `json:\"maxTokens\"` }\n")
	findings, err := scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].field != "A" {
		t.Fatalf("findings = %+v", findings)
	}
}

func TestRunReportsOKViolationAndError(t *testing.T) {
	dir := t.TempDir()
	var out, errOut strings.Builder
	if code := run(dir, &out, &errOut); code != 0 || !strings.Contains(out.String(), "tags-check: ok") {
		t.Fatalf("run empty = %d out=%q err=%q", code, out.String(), errOut.String())
	}
	path := filepath.Join(dir, "internal", "own", "bad.go")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("package own\ntype S struct { A string `json:\"camelCase\"` }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := run(dir, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "non-kebab") || !strings.Contains(errOut.String(), "violation") {
		t.Fatalf("run violation = %d out=%q err=%q", code, out.String(), errOut.String())
	}
	if code := run(filepath.Join(dir, "missing"), &out, &errOut); code != 2 {
		t.Fatalf("missing root = %d err=%q", code, errOut.String())
	}
	badGo := filepath.Join(dir, "internal", "own", "broken.go")
	if err := os.WriteFile(badGo, []byte("package own\ntype S struct {\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := run(dir, &out, &errOut); code != 2 {
		t.Fatalf("parse error = %d err=%q", code, errOut.String())
	}
}

// EOF: "main_test.go"
