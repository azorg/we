// File: "main_test.go"

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repoRoot returns the module root from the tools/handbook test directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// copyFile copies one file creating parent directories.
func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// copyGlob copies all files matching a pattern relative to root.
func copyGlob(t *testing.T, root, dst, pattern string, skipTest bool) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(root, pattern))
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range matches {
		base := filepath.Base(src)
		if skipTest && strings.HasSuffix(base, "_test.go") {
			continue
		}
		if info, err := os.Stat(src); err != nil || info.IsDir() {
			continue
		}
		rel := strings.TrimPrefix(src, root+string(filepath.Separator))
		copyFile(t, src, filepath.Join(dst, rel))
	}
}

// makeFixture creates a minimal repository tree for generation tests.
func makeFixture(t *testing.T) string {
	t.Helper()
	root := repoRoot(t)
	dst := t.TempDir()
	for _, rel := range []string{
		"doc/GLOSSARY.md", "FAQ.md", "FEATURES.md", "README.md", "README.en.md", "ROADMAP.md",
		"doc/manual/manual.ru.md", "doc/manual/manual.en.md",
		"doc/manual/extensions.ru.md", "doc/manual/extensions.en.md",
		"doc/manual/extension-user-guide.ru.md", "doc/manual/extension-user-guide.en.md",
	} {
		copyFile(t, filepath.Join(root, rel), filepath.Join(dst, rel))
	}
	for _, pattern := range []string{
		"doc/handbook/ru/*.md", "doc/handbook/en/*.md", "doc/man/*.1",
		"internal/tools/*.go", "internal/core/*.go", "pkg/ext/*.go",
	} {
		copyGlob(t, root, dst, pattern, true)
	}
	return dst
}

func TestRunGenerateAndCheck(t *testing.T) {
	root := makeFixture(t)
	var out, errOut bytes.Buffer
	if code := run(root, false, &out, &errOut); code != 0 {
		t.Fatalf("generate code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "file(s) generated") {
		t.Errorf("generate output = %q", out.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run(root, true, &out, &errOut); code != 0 {
		t.Fatalf("check code=%d err=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "handbook-check: ok") {
		t.Errorf("check output = %q", out.String())
	}
	// Tamper with a generated file: check must fail and report stale.
	target := filepath.Join(root, "doc", "handbook", "ru", "91-reference-cli.md")
	if err := os.WriteFile(target, []byte("tampered\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := run(root, true, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "stale file") {
		t.Fatalf("tampered check code=%d err=%q", code, errOut.String())
	}
	// Unexpected authored topic file is reported and rejected.
	if err := os.WriteFile(filepath.Join(root, "doc", "handbook", "ru", "99-zz.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := run(root, true, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "missing EN counterpart") {
		t.Fatalf("unexpected topic check code=%d err=%q", code, errOut.String())
	}
	// A stale file in the embedded content directory is reported.
	stale := filepath.Join(root, "internal", "handbook", "content", "stale.txt")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := run(root, true, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "stale embedded file") {
		t.Fatalf("stale embedded check code=%d err=%q", code, errOut.String())
	}
	// Generate again removes stale files and fixes generated content.
	out.Reset()
	errOut.Reset()
	if code := run(root, false, &out, &errOut); code != 0 {
		t.Fatalf("regenerate code=%d err=%q", code, errOut.String())
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale embedded file not removed: %v", err)
	}
}

func TestRunErrors(t *testing.T) {
	empty := t.TempDir()
	var out, errOut bytes.Buffer
	if code := run(empty, true, &out, &errOut); code != 2 {
		t.Fatalf("missing glossary code=%d err=%q", code, errOut.String())
	}
	// Glossary exists but layer-2 source is missing.
	root := makeFixture(t)
	if err := os.Remove(filepath.Join(root, "FAQ.md")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := run(root, true, &out, &errOut); code != 2 {
		t.Fatalf("missing layer2 code=%d err=%q", code, errOut.String())
	}
}

func TestHelpers(t *testing.T) {
	if cells := parseTableCells("| a | b |"); len(cells) != 2 || cells[0] != "a" {
		t.Errorf("parseTableCells = %v", cells)
	}
	if cells := parseTableCells("| a "); cells != nil {
		t.Errorf("parseTableCells short = %v", cells)
	}
	ru, en := splitTerm("исполняемый файл (executable file)")
	if ru != "исполняемый файл" || en != "executable file" {
		t.Errorf("splitTerm = %q %q", ru, en)
	}
	if a, b := splitTerm("`MCP`"); a != "MCP" || b != "MCP" {
		t.Errorf("splitTerm plain = %q %q", a, b)
	}
	aliases := map[string]string{}
	addAliases(aliases, "дефолт, умолчание", "значение по умолчанию")
	if aliases["дефолт"] == "" || aliases["умолчание"] == "" {
		t.Errorf("addAliases = %v", aliases)
	}
	addAliases(aliases, "—", "x")
	addAliases(nil, "a", "")
	if forms := splitForms("бинарник, бинарь, config (EN)"); len(forms) != 3 {
		t.Errorf("splitForms = %v", forms)
	}
	if forms := splitForms("—"); forms != nil {
		t.Errorf("splitForms dash = %v", forms)
	}
	if !hasCyrillic("бинарник") || hasCyrillic("binary") {
		t.Errorf("hasCyrillic mismatch")
	}
	gd := &glossaryData{jargon: map[string][]*regexp.Regexp{}}
	addJargon(gd, "бинарь")
	addJargon(gd, "binary")
	addJargon(gd, "")
	if len(gd.jargon["ru"]) != 1 || len(gd.jargon["en"]) != 1 {
		t.Errorf("addJargon counts = %v", gd.jargon)
	}
	if got := oneLine("  a \n b  "); got != "a b" {
		t.Errorf("oneLine = %q", got)
	}
	if got := uniqueSorted([]string{"b", "a", "b", ""}); strings.Join(got, ",") != "a,b" {
		t.Errorf("uniqueSorted = %v", got)
	}
	re := regexp.MustCompile(`x(\d+)`)
	if got := extractMatch(re, "x1 x2 x1"); strings.Join(got, ",") != "1,2" {
		t.Errorf("extractMatch = %v", got)
	}
	if got := luaTableModule("weTable"); got != "" {
		t.Errorf("luaTableModule weTable = %q", got)
	}
	if got := luaTableModule("jsonTable"); got != "json" {
		t.Errorf("luaTableModule jsonTable = %q", got)
	}
	if got := luaTableModule("netTable"); got != "net" {
		t.Errorf("luaTableModule netTable = %q", got)
	}
	if got := luaTableModule("other"); got != "" {
		t.Errorf("luaTableModule other = %q", got)
	}
	clean := stripCode(stripFrontMatter("---\na: b\n---\n# H\n`config` text\n```\n# code\n```\n"))
	if strings.Contains(clean, "config") || strings.Contains(clean, "# code") || strings.Contains(clean, "a: b") {
		t.Errorf("stripCode/stripFrontMatter = %q", clean)
	}
	if got := stripFrontMatter("plain"); got != "plain" {
		t.Errorf("stripFrontMatter plain = %q", got)
	}
	if got := stripFrontMatter("---\nbroken"); got != "---\nbroken" {
		t.Errorf("stripFrontMatter broken = %q", got)
	}
	root := makeFixture(t)
	gd2, err := parseGlossary(root)
	if err != nil || len(gd2.rows) == 0 || len(gd2.aliases["ru"]) == 0 || len(gd2.jargon["ru"]) == 0 {
		t.Errorf("parseGlossary fixture = %+v err=%v", gd2, err)
	}
	if tools, err := extractTools(root); err != nil || len(tools) == 0 {
		t.Errorf("extractTools = %v err=%v", tools, err)
	}
	if events, err := extractEvents(root); err != nil || len(events) == 0 {
		t.Errorf("extractEvents = %v err=%v", events, err)
	}
	if fields, err := extractManifestFields(root); err != nil || len(fields) == 0 {
		t.Errorf("extractManifestFields = %v err=%v", fields, err)
	}
	if syms, err := extractLuaAPI(root); err != nil || len(syms) == 0 {
		t.Errorf("extractLuaAPI = %v err=%v", syms, err)
	}
	if text, err := fileTexts(root, "missing/*.go", nil); err != nil || text != "" {
		t.Errorf("fileTexts missing = %q err=%v", text, err)
	}
}

// EOF: "main_test.go"
