// File: "walk.go"

package idxbroker

import (
	"bytes"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// shebangProbeBytes is the number of leading bytes inspected for a shebang.
const shebangProbeBytes = 257

// extNameRe validates lowercase alphanumerics and plus signs, without a
// leading dot. The filter must contain at least one alphanumeric character.
var extNameRe = regexp.MustCompile(`^[a-z0-9+]{1,16}$`)

// skipDir reports whether a directory name is excluded from the workspace
// index policy.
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
func skipRelDir(rel string) bool {
	dir := strings.Join([]string{"doc", "ai", "index"}, "/")
	return rel == dir || strings.HasPrefix(rel, dir+"/")
}

// skipFile reports whether a file name is excluded from the workspace index
// policy (generated artifacts and secret-like names).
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

// validateExtensions checks an extension filter list.
func validateExtensions(extensions []string) error {
	for _, ext := range extensions {
		if !extNameRe.MatchString(ext) || strings.Trim(ext, "+") == "" {
			return fmt.Errorf("%w: invalid extension filter entry", ErrInvalidPath)
		}
	}
	return nil
}

// validateRel checks a broker-relative path: non-empty, relative, clean,
// slash-separated, without dot-dot elements or control characters.
func validateRel(rel string) error {
	if rel == "" {
		return fmt.Errorf("%w: empty path", ErrInvalidPath)
	}
	for i := 0; i < len(rel); i++ {
		if rel[i] < 0x20 || rel[i] == 0x7f {
			return fmt.Errorf("%w: control character in path", ErrInvalidPath)
		}
	}
	if strings.ContainsRune(rel, '\\') {
		return fmt.Errorf("%w: backslash in path", ErrInvalidPath)
	}
	if strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) {
		return fmt.Errorf("%w: absolute path", ErrInvalidPath)
	}
	if path.Clean(rel) != rel {
		return fmt.Errorf("%w: uncleaned path", ErrInvalidPath)
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("%w: invalid path element", ErrInvalidPath)
		}
	}
	return nil
}

// policyError applies the index path policy to a validated relative path.
// Secret-like names are rejected without echoing the name.
func policyError(rel string) error {
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		if secretFileName(part) {
			return ErrSecret
		}
		if i == len(parts)-1 {
			if skipFile(part) {
				return fmt.Errorf("%w: file excluded by index policy", ErrDenied)
			}
			continue
		}
		if skipDir(part) {
			return fmt.Errorf("%w: directory excluded by index policy", ErrDenied)
		}
	}
	if skipRelDir(rel) {
		return fmt.Errorf("%w: generated index directory excluded", ErrDenied)
	}
	return nil
}

// fileExt returns the lowercase extension of a file name without the dot, or
// an empty string for an extensionless name.
func fileExt(name string) string {
	return strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
}

// shebangScript reports whether prefix starts with one of the accepted
// bash/sh shebang lines.
func shebangScript(prefix []byte) bool {
	line := prefix
	if i := bytes.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	line = bytes.TrimRight(line, "\r")
	if !bytes.HasPrefix(line, []byte("#!")) {
		return false
	}
	rest := strings.TrimSpace(string(line[2:]))
	for _, want := range []string{"/bin/sh", "/bin/bash", "/usr/bin/env bash", "/usr/bin/env sh"} {
		if !strings.HasPrefix(rest, want) {
			continue
		}
		tail := rest[len(want):]
		if tail == "" || tail[0] == ' ' || tail[0] == '\t' {
			return true
		}
	}
	return false
}

// filterMatcher selects allowed files for one scan.
type filterMatcher struct {
	extensions map[string]bool
	all        bool
	wantShell  bool
}

// newFilterMatcher builds a matcher from a validated extension list.
func newFilterMatcher(extensions []string) filterMatcher {
	m := filterMatcher{extensions: map[string]bool{}, all: len(extensions) == 0}
	for _, ext := range extensions {
		m.extensions[ext] = true
		if ext == "bash" || ext == "sh" {
			m.wantShell = true
		}
	}
	return m
}

// matchesName reports whether a file name with the given extension should be
// considered. Extensionless files require a shebang check.
func (m filterMatcher) matchesName(ext string) (ok bool, needShebang bool) {
	if ext != "" {
		if m.all {
			return true, false
		}
		return m.extensions[ext], false
	}
	if m.all || m.wantShell {
		return false, true
	}
	return false, false
}

// EOF: "walk.go"
