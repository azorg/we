// File: "handbook_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runHandbook runs the handbook applet with captured streams.
func runHandbook(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := handbookApp{}.Run(context.Background(), IO{Stdout: &out, Stderr: &errOut}, args)
	return code, out.String(), errOut.String()
}

func TestHandbookExplicitList(t *testing.T) {
	code, want, _ := runHandbook(t, "--lang=en")
	got, body, diagnostic := runHandbook(t, "list", "--lang=en")
	if code != 0 || got != 0 || want == "" || body != want || diagnostic != "" {
		t.Fatalf("explicit list differs: exit %d, %s", got, diagnostic)
	}
}

func TestHandbookAppletListShowSearch(t *testing.T) {
	if (handbookApp{}).Name() != "handbook" || (handbookApp{}).Description() == "" {
		t.Fatal("handbook applet name/description missing")
	}
	if _, ok := builtinApplets()["handbook"]; !ok {
		t.Fatal("handbook is not registered in builtinApplets")
	}
	code, out, errOut := runHandbook(t, "--lang", "en")
	if code != 0 || errOut != "" || !strings.Contains(out, "topic\toverview\t") {
		t.Fatalf("list: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runHandbook(t, "--lang=en", "overview")
	if code != 0 || !strings.Contains(out, "# What we is") {
		t.Fatalf("show: code=%d out=%q", code, out)
	}
	code, out, _ = runHandbook(t, "--lang", "en", "redaction", "--json")
	if code != 0 || !strings.Contains(out, `"id": "redaction"`) {
		t.Fatalf("show json: code=%d out=%q", code, out)
	}
	code, out, _ = runHandbook(t, "search", "redaction", "engine", "--lang", "en", "--limit", "2")
	if code != 0 || !strings.Contains(out, "redaction") {
		t.Fatalf("search: code=%d out=%q", code, out)
	}
	code, out, _ = runHandbook(t, "search", "zzzz-no-match-zzzz", "--lang", "en")
	if code != 0 || !strings.Contains(out, "no matches") {
		t.Fatalf("search no match: code=%d out=%q", code, out)
	}
	code, out, _ = runHandbook(t, "search", "redaction", "--lang", "en", "--json", "--limit=2")
	if code != 0 || !strings.HasPrefix(strings.TrimSpace(out), "[") {
		t.Fatalf("search json: code=%d out=%q", code, out)
	}
	code, out, _ = runHandbook(t, "manual", "Providers", "--lang", "en")
	if code != 0 || !strings.Contains(out, "## Providers") {
		t.Fatalf("manual section: code=%d out=%q", code, out[:minInt(120, len(out))])
	}
	code, out, _ = runHandbook(t, "manual", "Providers", "--lang", "en", "--json")
	if code != 0 || !strings.Contains(out, `"content"`) {
		t.Fatalf("manual json: code=%d out=%q", code, out[:minInt(120, len(out))])
	}
}

func TestHandbookAppletExportAndMan(t *testing.T) {
	dir := t.TempDir()
	code, out, errOut := runHandbook(t, "export", dir, "--lang", "en", "--format", "md")
	if code != 0 || errOut != "" {
		t.Fatalf("export dir: code=%d out=%q err=%q", code, out, errOut)
	}
	path := strings.TrimSpace(out)
	if filepath.Base(path) != "we-handbook-en.md" {
		t.Fatalf("export path = %q", path)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(data), "# We Extend") {
		t.Fatalf("export file: %v prefix=%q", err, string(data[:minInt(40, len(data))]))
	}
	file := filepath.Join(dir, "out.txt")
	code, out, _ = runHandbook(t, "export", file, "--lang", "ru", "--format", "txt")
	if code != 0 || strings.TrimSpace(out) != file {
		t.Fatalf("export file: code=%d out=%q", code, out)
	}
	if data, err := os.ReadFile(file); err != nil || strings.HasPrefix(string(data), "# We Extend") || !strings.Contains(string(data), "Содержание") {
		t.Fatalf("export txt file invalid: %v", err)
	}
	code, out, _ = runHandbook(t, "export", "-", "--lang", "en", "--format", "md")
	if code != 0 || !strings.Contains(out, "# We Extend") {
		t.Fatalf("export stdout: code=%d", code)
	}
	code, out, _ = runHandbook(t, "full", "--lang", "en")
	if code != 0 || !strings.Contains(out, "Contents") {
		t.Fatalf("full: code=%d", code)
	}
	code, out, _ = runHandbook(t, "all", "--lang", "en")
	if code != 0 || !strings.Contains(out, "Contents") {
		t.Fatalf("all: code=%d", code)
	}
	// Export into a new subdirectory.
	newDir := filepath.Join(dir, "nested")
	code, out, _ = runHandbook(t, "export", newDir, "--lang", "en")
	if code != 0 || !strings.HasPrefix(strings.TrimSpace(out), newDir) {
		t.Fatalf("export nested dir: code=%d out=%q", code, out)
	}
	// Man pages.
	code, out, _ = runHandbook(t, "man", "--lang", "en")
	if code != 0 || !strings.Contains(out, "`we`") {
		t.Fatalf("man list: code=%d out=%q", code, out)
	}
	code, out, _ = runHandbook(t, "man", "we", "--lang", "en")
	if code != 0 || !strings.Contains(out, "we") {
		t.Fatalf("man we: code=%d", code)
	}
}

func TestHandbookAppletErrorsAndDefaults(t *testing.T) {
	cases := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"unknown topic", []string{"no-such-topic"}, 2, "unknown topic"},
		{"bad lang", []string{"--lang", "de", "overview"}, 2, "invalid language"},
		{"missing lang value", []string{"--lang"}, 2, "--lang requires"},
		{"missing format value", []string{"--format"}, 2, "--format requires"},
		{"missing limit value", []string{"--limit"}, 2, "--limit requires"},
		{"bad limit", []string{"--limit", "x"}, 2, "invalid --limit"},
		{"unknown option", []string{"--bogus"}, 2, "unknown option"},
		{"empty search", []string{"search"}, 2, "requires a query"},
		{"bad export format", []string{"export", "--format", "pdf"}, 2, "invalid format"},
		{"man unknown", []string{"man", "no-such-page"}, 2, "unknown man page"},
		{"section missing", []string{"manual", "zzzz-no-section", "--lang", "en"}, 1, "not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errOut := runHandbook(t, tc.args...)
			if code != tc.code || !strings.Contains(errOut, tc.want) {
				t.Fatalf("code=%d err=%q, want %d containing %q", code, errOut, tc.code, tc.want)
			}
		})
	}
	// Short help and full help.
	code, out, _ := runHandbook(t, "-h")
	if code != 0 || !strings.Contains(out, "--lang") {
		t.Fatalf("short help: code=%d out=%q", code, out)
	}
	code, out, _ = runHandbook(t, "--help")
	if code != 0 || !strings.Contains(out, "handbook") {
		t.Fatalf("full help: code=%d", code)
	}
	// Default language from ui.lang in a config file.
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("ui:\n  lang: ru\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ = runHandbook(t, "overview")
	if code != 0 || !strings.Contains(out, "Что такое we") {
		t.Fatalf("ui.lang ru default: code=%d out=%q", code, out[:minInt(80, len(out))])
	}
	// Exposition: -- separator keeps a dash-prefixed topic positional.
	code, _, _ = runHandbook(t, "--lang", "en", "--", "-notatopic")
	if code != 2 {
		t.Fatalf("-- positional unknown topic code=%d, want 2", code)
	}
	// JSON list output is valid JSON with entries.
	code, out, _ = runHandbook(t, "--json", "--lang", "en")
	if code != 0 {
		t.Fatalf("json list code=%d", code)
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(out), &entries); err != nil || len(entries) == 0 {
		t.Fatalf("json list invalid: %v %q", err, out[:minInt(80, len(out))])
	}
	// Export error path (target is an existing file used as a directory).
	bad := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(bad, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, _ = runHandbook(t, "export", filepath.Join(bad, "sub"), "--lang", "en")
	if code != 1 {
		t.Fatalf("export under file code=%d, want 1", code)
	}
	// Export unwritable directory.
	ro := t.TempDir()
	if err := os.Chmod(ro, 0o500); err == nil {
		code, _, _ = runHandbook(t, "export", filepath.Join(ro, "x.md"), "--lang", "en")
		_ = os.Chmod(ro, 0o700)
		if code != 1 && os.Geteuid() != 0 {
			t.Fatalf("export unwritable code=%d, want 1", code)
		}
	}
}

func TestHandbookCLIHelpReference(t *testing.T) {
	specs := HandbookCLIHelp()
	if len(specs) < 10 {
		t.Fatalf("HandbookCLIHelp = %d specs", len(specs))
	}
	if specs[0].Name == "" || len(specs[0].Flags) == 0 {
		t.Fatalf("first spec incomplete: %+v", specs[0])
	}
	found := false
	for _, sp := range specs {
		if sp.Name == "handbook" {
			found = true
			if sp.Summary == "" || sp.Usage == "" || len(sp.Flags) == 0 {
				t.Errorf("handbook help spec incomplete: %+v", sp)
			}
		}
	}
	if !found {
		t.Error("HandbookCLIHelp missing handbook")
	}
}

// minInt returns the smaller of a and b.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// EOF: "handbook_test.go"
