// File: "index_test.go"

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile creates a file with the given content (test helper).
func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Test_BuildIndex checks the tree walk: Go declarations and documents;
// service directories (bin, .git) are skipped.
func Test_BuildIndex(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), `package sample
// Run runs the sample.
func Run() {}
`)
	writeFile(t, filepath.Join(root, "doc", "d.md"), "# Heading\n\ntext\n")
	writeFile(t, filepath.Join(root, "bin", "b.go"), "package bin\nfunc Hidden() {}\n")

	idx, err := buildIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Decls) != 1 || idx.Decls[0].Name != "Run" {
		t.Fatalf("decls = %+v", idx.Decls)
	}
	if idx.Decls[0].Doc != "Run runs the sample." {
		t.Errorf("doc = %q", idx.Decls[0].Doc)
	}
	if len(idx.Docs) != 1 || idx.Docs[0].Title != "Heading" {
		t.Fatalf("docs = %+v", idx.Docs)
	}
}

// Test_SaveLoadIndex checks that the index survives write/read through the cache.
func Test_SaveLoadIndex(t *testing.T) {
	t.Setenv("WEIDX_CACHE", t.TempDir())
	idx := &Index{Commit: "abc", Decls: []Decl{{Name: "X", Kind: "func", File: "x.go", Line: 1}}}
	if _, err := saveIndex(idx); err != nil {
		t.Fatal(err)
	}
	got, err := loadIndex()
	if err != nil {
		t.Fatal(err)
	}
	if got.Commit != "abc" || len(got.Decls) != 1 || got.Decls[0].Name != "X" {
		t.Fatalf("loaded = %+v", got)
	}
}

// Test_CmdSearch_Refs checks search over declarations/documents and refs.
func Test_CmdSearch_Refs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), `package sample
// Run runs the sample.
func Run() {}
var Use = Run
`)
	writeFile(t, filepath.Join(root, "n.txt"), "call Run here\n")

	idx, err := buildIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if n := cmdSearch(&buf, idx, "run"); n < 1 ||
		!bytes.Contains(buf.Bytes(), []byte("a.go:3")) {
		t.Errorf("search: n=%d out=%q", n, buf.String())
	}
	buf.Reset()
	if n := cmdRefs(&buf, root, idx, "Run"); n < 3 {
		t.Errorf("refs: n=%d out=%q", n, buf.String())
	}
}

// Test_CmdRefs_Redacts checks secret-like values in refs output.
func Test_CmdRefs_Redacts(t *testing.T) {
	root := t.TempDir()
	secret := "password=supersecretvalue"
	writeFile(t, filepath.Join(root, "a.go"), "package sample\nvar token = \""+secret+"\"\n")
	idx, err := buildIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if n := cmdRefs(&buf, root, idx, "token"); n < 1 {
		t.Fatalf("refs: n=%d out=%q", n, buf.String())
	}
	if strings.Contains(buf.String(), "supersecretvalue") {
		t.Errorf("secret leaked: %q", buf.String())
	}
}

// Test_Skip checks skipped directories and files.
func Test_Skip(t *testing.T) {
	for _, d := range []string{".git", "bin", "vendor", "node_modules", "logs", ".cache"} {
		if !skipDir(d) {
			t.Errorf("skipDir(%q) = false", d)
		}
	}
	if skipDir("pkg") {
		t.Error("skipDir(pkg) = true")
	}
	if !skipFile("x.out") {
		t.Error("skipFile(x.out) = false")
	}
}

// Test_ReadRegularFile_RejectsSymlink checks symlink rejection.
func Test_ReadRegularFile_RejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	link := filepath.Join(dir, "link.txt")
	writeFile(t, target, "secret\n")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if _, err := readRegularFile(link, 1024); err == nil {
		t.Error("symlink should be rejected")
	}
}

// Test_CollectFileMeta checks freshness snapshot matching and change detection.
func Test_CollectFileMeta(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package sample\nfunc A() {}\n")
	writeFile(t, filepath.Join(root, "doc", "d.md"), "# D\n")
	idx, err := buildIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := collectFileMeta(root)
	if err != nil {
		t.Fatal(err)
	}
	if !equalMeta(idx.Files, cur) {
		t.Fatalf("fresh snapshot differs: idx=%v cur=%v", idx.Files, cur)
	}
	writeFile(t, filepath.Join(root, "a.go"), "package sample\nfunc A() { /* edited */ }\n")
	cur, err = collectFileMeta(root)
	if err != nil {
		t.Fatal(err)
	}
	if equalMeta(idx.Files, cur) {
		t.Fatal("edited file should make snapshot stale")
	}
}
