// File: "walk.go"

package idxmaps

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
)

// sourceFile is one indexable source or document file read during the walk.
type sourceFile struct {
	path string
	data []byte
}

// skipDir reports whether a directory name is excluded from the map walk.
func skipDir(name string) bool {
	switch name {
	case ".git", "bin", "vendor", "node_modules", "testdata",
		"dist", "logs", ".cache", "build", ".venv",
		"__pycache__", "coverage", ".we":
		return true
	}
	return false
}

// skipRelDir reports whether a workspace-relative directory is the generated
// static index map directory.
func skipRelDir(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return false
	}
	return filepath.ToSlash(rel) == strings.Join([]string{"doc", "ai", "index"}, "/")
}

// skipFile reports whether a file name is excluded from the map walk.
func skipFile(name string) bool {
	if strings.HasSuffix(name, ".test-cover.html") ||
		strings.HasSuffix(name, ".out") || strings.HasSuffix(name, ".sum") {
		return true
	}
	return secretFileName(name)
}

// secretFileName reports whether a file name looks like a secret store.
func secretFileName(name string) bool {
	lower := strings.ToLower(name)
	switch lower {
	case ".env", ".netrc", "credentials", "credentials.json",
		"id_rsa", "id_ed25519", "id_ecdsa", "id_dsa",
		".npmrc", ".pypirc":
		return true
	}
	if strings.HasPrefix(lower, ".env.") || strings.HasPrefix(lower, "id_rsa.") ||
		strings.HasPrefix(lower, "id_ed25519.") || strings.HasPrefix(lower, "id_ecdsa.") {
		return true
	}
	switch filepath.Ext(lower) {
	case ".pem", ".key", ".p12", ".pfx", ".kdbx":
		return true
	}
	return false
}

// isGoFile reports whether a file name is a Go source file.
func isGoFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".go")
}

// isDocFile reports whether a file name is an indexed document.
func isDocFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".txt", ".1", ".5", ".8":
		return true
	}
	return false
}

// countLines counts lines in data.
func countLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	n := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// walkSources returns the indexable Go and document files under root in
// lexical walk order. Symlinks, skipped directories, generated artifacts,
// secret-like names and binary content are excluded; unreadable entries
// are skipped silently.
func walkSources(root string) []sourceFile {
	var out []sourceFile
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (skipDir(name) || skipRelDir(root, p)) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || skipFile(name) {
			return nil
		}
		if !isGoFile(name) && !isDocFile(name) {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		// #nosec G304 G122 -- reads source/document files found under the workspace root
		data, err := os.ReadFile(p)
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		out = append(out, sourceFile{path: filepath.ToSlash(rel), data: data})
		return nil
	})
	return out
}

// EOF: "walk.go"
