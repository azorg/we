// File: "main_test.go"

package main

// Tests of parsing and output (without running go list/git).

import (
	"bytes"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test_ParseGoFile_Decls checks func/method/type/const/var declarations
// with receiver and first doc-comment line.
func Test_ParseGoFile_Decls(t *testing.T) {
	src := `package sample

// Item is an item.
type Item struct{ N int }

// Do is a method.
func (i *Item) Do() {}

// Make makes an item.
func Make() *Item { return &Item{} }

const Answer = 42
var Global = "x"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	decls, err := parseGoFile(token.NewFileSet(), path, "sample.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]Decl)
	for _, d := range decls {
		got[d.Kind+":"+d.Name] = d
	}
	for _, key := range []string{"type:Item", "method:Do", "func:Make",
		"const:Answer", "var:Global"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("missing declaration %s: %+v", key, decls)
		}
	}
	if got["method:Do"].Recv != "Item" {
		t.Errorf("receiver Do = %q", got["method:Do"].Recv)
	}
	if got["type:Item"].Doc != "Item is an item." {
		t.Errorf("doc Item = %q", got["type:Item"].Doc)
	}
}

// Test_DocEntry checks document title and line count.
func Test_DocEntry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(path, []byte("# Heading\n\ntext\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d, ok := docEntry(path, "doc.md")
	if !ok {
		t.Fatal("docEntry failed")
	}
	if d.Title != "Heading" || d.Lines != 4 {
		t.Errorf("docEntry = %+v", d)
	}
}

// Test_CmdSym checks exact symbol name and unknown symbol.
func Test_CmdSym(t *testing.T) {
	idx := &Index{Decls: []Decl{
		{Name: "Run", Kind: "func", File: "a.go", Line: 3},
		{Name: "Runner", Kind: "type", File: "b.go", Line: 5},
	}}
	var buf bytes.Buffer
	if n := cmdSym(&buf, idx, "Run"); n != 1 {
		t.Errorf("sym Run: n=%d, out=%q", n, buf.String())
	}
	if !strings.Contains(buf.String(), "a.go:3") {
		t.Errorf("sym output = %q", buf.String())
	}
	buf.Reset()
	if n := cmdSym(&buf, idx, "Absent"); n != 0 {
		t.Errorf("sym Absent: n=%d", n)
	}
}

// Test_CmdMap_Docs checks filtering of the package map and documents.
func Test_CmdMap_Docs(t *testing.T) {
	idx := &Index{
		Pkgs: []Package{
			{Path: modulePath + "/pkg/a", Files: 10, Tests: 5, Lines: 1000},
			{Path: modulePath + "/pkg/b", Files: 5, Tests: 2, Lines: 500},
		},
		Docs: []Doc{{Path: "doc/a.txt", Lines: 10, Title: "A"},
			{Path: "doc/ai/b.txt", Lines: 20, Title: "B"}},
	}
	var buf bytes.Buffer
	if n := cmdMap(&buf, idx, "pkg/a"); n != 1 {
		t.Errorf("map filter: n=%d, out=%q", n, buf.String())
	}
	buf.Reset()
	if n := cmdDocs(&buf, idx, "doc/ai"); n != 1 {
		t.Errorf("docs filter: n=%d, out=%q", n, buf.String())
	}
	buf.Reset()
	if n := cmdFile(&buf, idx, "doc/ai"); n != 1 {
		t.Errorf("file filter: n=%d, out=%q", n, buf.String())
	}
}

// Test_CachePath_Env checks cache directory override.
func Test_CachePath_Env(t *testing.T) {
	t.Setenv("WEIDX_CACHE", "/tmp/weidx-test")
	path, err := cachePath()
	if err != nil {
		t.Fatal(err)
	}
	if path != "/tmp/weidx-test/index.json" {
		t.Errorf("cachePath = %q", path)
	}
}

// Test_RedactLine checks basic redaction of secret-like values.
func Test_RedactLine(t *testing.T) {
	for _, in := range []string{
		"token = sk-abcdefghijklmnopqrstuvwx",
		"password=hunter2",
		"api_key: verysecret",
	} {
		out := redactLine(in)
		if strings.Contains(out, "sk-abcdefghijklmnopqrstuvwx") ||
			strings.Contains(out, "hunter2") ||
			strings.Contains(out, "verysecret") {
			t.Errorf("not redacted: %q -> %q", in, out)
		}
	}
}
