// File: "index.go"

package main

// Index building: tree walk, Go AST declarations, document headings and
// package map.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxSourceBytes = 4 << 20
	maxDocBytes    = 4 << 20
)

// Decl is a Go declaration.
type Decl struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // func|method|type|const|var
	Recv string `json:"recv,omitempty"`
	File string `json:"file"`
	Line int    `json:"line"`
	Doc  string `json:"doc,omitempty"` // first line of doc comment
}

// Doc is a document (md/txt/man) with a title.
type Doc struct {
	Path  string `json:"path"`
	Lines int    `json:"lines"`
	Title string `json:"title"`
}

// Package is a module package.
type Package struct {
	Path  string   `json:"path"`
	Dir   string   `json:"dir"`
	Files int      `json:"files"`
	Lines int      `json:"lines"`
	Tests int      `json:"tests"`
	Imps  []string `json:"imports,omitempty"`
}

// FileMeta is a lightweight snapshot of an indexed file for freshness checks.
type FileMeta struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime_ns"`
}

// Index is the persisted index.
type Index struct {
	Commit string    `json:"commit"`
	Built  time.Time `json:"built"`
	Root   string    `json:"root"`

	Decls []Decl     `json:"decls"`
	Docs  []Doc      `json:"docs"`
	Pkgs  []Package  `json:"pkgs"`
	Files []FileMeta `json:"files,omitempty"`
}

// skipDir reports whether the directory is not indexed.
func skipDir(name string) bool {
	switch name {
	case ".git", "bin", "vendor", "node_modules", "testdata",
		"dist", "logs", ".cache", "build", "target", ".venv",
		"__pycache__", "coverage":
		return true
	}
	return false
}

// skipFile reports whether the file is not indexed.
func skipFile(name string) bool {
	if strings.HasSuffix(name, ".test-cover.html") ||
		strings.HasSuffix(name, ".out") || strings.HasSuffix(name, ".sum") {
		return true
	}
	return false
}

// buildIndex walks root and builds the index.
func buildIndex(root string) (*Index, error) {
	idx := &Index{Root: root, Built: time.Now()}

	fset := token.NewFileSet()
	lineCounts := make(map[string]int)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries are skipped
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (skipDir(name) || skipRelDir(root, path)) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || skipFile(name) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)

		switch {
		case strings.HasSuffix(name, ".go"):
			data, rerr := readRegularFile(path, maxSourceBytes)
			if rerr != nil {
				return nil
			}
			lineCounts[filepath.ToSlash(filepath.Dir(rel))] += countLines(data)
			decls, perr := parseGoFile(fset, path, rel, data)
			if perr != nil {
				return nil // a broken file does not fail indexing
			}
			idx.Decls = append(idx.Decls, decls...)
			if meta, ok := fileMeta(path, rel, d); ok {
				idx.Files = append(idx.Files, meta)
			}
		case isDocFile(name):
			if doc, ok := docEntry(path, rel); ok {
				idx.Docs = append(idx.Docs, doc)
				if meta, ok := fileMeta(path, rel, d); ok {
					idx.Files = append(idx.Files, meta)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	idx.Pkgs = packageMap(root)
	for i := range idx.Pkgs {
		dir, err := filepath.Rel(root, idx.Pkgs[i].Dir)
		if err == nil {
			idx.Pkgs[i].Lines = lineCounts[filepath.ToSlash(dir)]
		}
	}
	sort.Slice(idx.Decls, func(i, j int) bool {
		if idx.Decls[i].Name != idx.Decls[j].Name {
			return idx.Decls[i].Name < idx.Decls[j].Name
		}
		if idx.Decls[i].File != idx.Decls[j].File {
			return idx.Decls[i].File < idx.Decls[j].File
		}
		return idx.Decls[i].Line < idx.Decls[j].Line
	})
	sort.Slice(idx.Docs, func(i, j int) bool {
		return idx.Docs[i].Path < idx.Docs[j].Path
	})
	idx.Commit = gitCommit(root)
	return idx, nil
}

// skipRelDir reports whether a generated directory is not indexed.
func skipRelDir(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return filepath.ToSlash(rel) == "doc/ai/index"
}

// fileMeta snapshots file size and modification time.
func fileMeta(path, rel string, d os.DirEntry) (FileMeta, bool) {
	info, err := d.Info()
	if err != nil {
		return FileMeta{}, false
	}
	return FileMeta{Path: rel, Size: info.Size(),
		ModTime: info.ModTime().UnixNano()}, true
}

// collectFileMeta walks root and returns the lightweight file snapshot.
func collectFileMeta(root string) ([]FileMeta, error) {
	var out []FileMeta
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (skipDir(name) || skipRelDir(root, path)) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || skipFile(name) {
			return nil
		}
		if !strings.HasSuffix(name, ".go") && !isDocFile(name) {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return nil
		}
		if meta, ok := fileMeta(path, filepath.ToSlash(rel), d); ok {
			out = append(out, meta)
		}
		return nil
	})
	return out, err
}

// parseGoFile parses declarations of one file.
func parseGoFile(fset *token.FileSet, path, rel string, data []byte) ([]Decl, error) {
	f, err := parser.ParseFile(fset, path, data, parser.ParseComments)
	if err != nil || f == nil {
		return nil, err
	}
	var out []Decl
	docText := func(d *ast.CommentGroup) string {
		if d == nil {
			return ""
		}
		t := strings.TrimSpace(d.Text())
		if i := strings.IndexByte(t, '\n'); i >= 0 {
			t = t[:i]
		}
		return t
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			kind := "func"
			recv := ""
			if d.Recv != nil && len(d.Recv.List) > 0 {
				kind = "method"
				recv = recvName(d.Recv)
			}
			out = append(out, Decl{
				Name: d.Name.Name, Kind: kind, Recv: recv,
				File: rel, Line: fset.Position(d.Pos()).Line,
				Doc: docText(d.Doc),
			})
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch sp := spec.(type) {
				case *ast.TypeSpec:
					out = append(out, Decl{
						Name: sp.Name.Name, Kind: "type",
						File: rel, Line: fset.Position(sp.Pos()).Line,
						Doc: docText(pickDoc(sp.Doc, d.Doc)),
					})
				case *ast.ValueSpec:
					kind := "var"
					if d.Tok == token.CONST {
						kind = "const"
					}
					for _, n := range sp.Names {
						out = append(out, Decl{
							Name: n.Name, Kind: kind,
							File: rel, Line: fset.Position(sp.Pos()).Line,
							Doc: docText(pickDoc(sp.Doc, d.Doc)),
						})
					}
				}
			}
		}
	}
	return out, nil
}

// pickDoc returns the spec comment when present, otherwise the group comment.
func pickDoc(spec, group *ast.CommentGroup) *ast.CommentGroup {
	if spec != nil {
		return spec
	}
	return group
}

// recvName returns the method receiver type name (T or *T).
func recvName(fl *ast.FieldList) string {
	if fl == nil || len(fl.List) == 0 {
		return ""
	}
	expr := fl.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// isDocFile reports whether the document goes into the index.
func isDocFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".txt", ".1", ".5", ".8":
		return true
	}
	return false
}

// docEntry reads the document title and line count.
func docEntry(path, rel string) (Doc, bool) {
	data, err := readRegularFile(path, maxDocBytes)
	if err != nil {
		return Doc{}, false
	}
	lines := countLines(data)
	title := ""
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "<!--") {
			continue
		}
		l = strings.TrimPrefix(l, "# ")
		l = strings.TrimPrefix(l, "## ")
		title = l
		break
	}
	return Doc{Path: rel, Lines: lines, Title: title}, true
}

// packageMap builds the package map through `go list`.
func packageMap(root string) []Package {
	out, err := runGo(root, "list", "-f",
		"{{.ImportPath}}\t{{.Dir}}\t{{len .GoFiles}}\t{{len .TestGoFiles}}{{range .Imports}}\t{{.}}{{end}}",
		"./...")
	if err != nil {
		return nil
	}
	var pkgs []Package
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 4 {
			continue
		}
		p := Package{Path: f[0], Dir: f[1]}
		fmt.Sscanf(f[2], "%d", &p.Files)
		fmt.Sscanf(f[3], "%d", &p.Tests)
		if len(f) > 4 {
			p.Imps = append([]string(nil), f[4:]...)
		}
		pkgs = append(pkgs, p)
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].Path < pkgs[j].Path })
	return pkgs
}

// saveIndex writes the index to the cache (0600) atomically.
func saveIndex(idx *Index) (string, error) {
	path, err := cachePath()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	data, err := json.Marshal(idx)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".we-idx-*.tmp")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return "", err
	}
	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return "", err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// loadIndex reads the index from the cache.
func loadIndex() (*Index, error) {
	path, err := cachePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w (run: go run ./tools/weidx index)", err)
	}
	var idx Index
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, err
	}
	return &idx, nil
}
