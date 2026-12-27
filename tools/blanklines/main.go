// File: "main.go"

// Command blanklines checks the blank-line rule for Go documentation
// comments: a blank line separates a documented top-level declaration,
// struct field, interface method or member of a top-level const, var or
// type group from the preceding declaration.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	findings, files, err := checkTree(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "blanklines-check: %v\n", err)
		os.Exit(2)
	}
	for _, f := range findings {
		fmt.Println(f)
	}
	if len(findings) > 0 {
		fmt.Fprintf(os.Stderr, "blanklines-check: %d finding(s)\n", len(findings))
		os.Exit(1)
	}
	fmt.Printf("blanklines-check: ok (%d files)\n", files)
}

func checkTree(root string) ([]string, int, error) {
	fset := token.NewFileSet()
	var findings []string
	files := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "bin", "build", "dist":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		// #nosec G122 G304 -- repository tree walk reads source files under the explicit root; single-user check
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fileFindings, err := checkFile(fset, path, src)
		if err != nil {
			return err
		}
		files++
		findings = append(findings, fileFindings...)
		return nil
	})
	sort.Strings(findings)
	return findings, files, err
}

func checkFile(fset *token.FileSet, path string, src []byte) ([]string, error) {
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(src), "\n")
	var out []string
	hasBlankBetween := func(prevEnd, nextStart int) bool {
		for l := prevEnd + 1; l < nextStart; l++ {
			if l-1 >= 0 && l-1 < len(lines) && strings.TrimSpace(lines[l-1]) == "" {
				return true
			}
		}
		return false
	}
	checkDoc := func(kind string, prevEnd int, doc *ast.CommentGroup) {
		if doc == nil || prevEnd == 0 {
			return
		}
		start := fset.Position(doc.Pos()).Line
		if !hasBlankBetween(prevEnd, start) {
			out = append(out, fmt.Sprintf("%s:%d: CODING-STANDARD §17: %s doc comment needs a preceding blank line", path, start, kind))
		}
	}
	prevEnd := fset.Position(f.Name.End()).Line
	for _, decl := range f.Decls {
		var doc *ast.CommentGroup
		var end int
		switch d := decl.(type) {
		case *ast.FuncDecl:
			doc = d.Doc
			end = fset.Position(d.End()).Line
		case *ast.GenDecl:
			doc = d.Doc
			end = fset.Position(d.End()).Line
			for i, spec := range d.Specs {
				if i == 0 || d.Tok == token.IMPORT {
					continue
				}
				prev := fset.Position(d.Specs[i-1].End()).Line
				switch s := spec.(type) {
				case *ast.ValueSpec:
					checkDoc(d.Tok.String()+" element", prev, s.Doc)
				case *ast.TypeSpec:
					checkDoc("type element", prev, s.Doc)
				}
			}
		}
		checkDoc("top-level declaration", prevEnd, doc)
		prevEnd = end
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.StructType:
			if x.Fields == nil {
				return true
			}
			prevEnd := 0
			for _, fld := range x.Fields.List {
				checkDoc("struct field", prevEnd, fld.Doc)
				prevEnd = fset.Position(fld.End()).Line
			}
		case *ast.InterfaceType:
			if x.Methods == nil {
				return true
			}
			prevEnd := 0
			for _, fld := range x.Methods.List {
				checkDoc("interface method", prevEnd, fld.Doc)
				prevEnd = fset.Position(fld.End()).Line
			}
		}
		return true
	})
	return out, nil
}

// EOF: "main.go"
