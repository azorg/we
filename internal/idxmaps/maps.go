// File: "maps.go"

package idxmaps

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Maps holds the rendered static index maps of a workspace.
type Maps struct {
	Packages string
	Docs     string
	Readme   string
}

// MapsDir returns the static index maps directory under root.
func MapsDir(root string) string {
	return filepath.Join(root, strings.Join([]string{"doc", "ai", "index"}, string(filepath.Separator)))
}

// Render renders the static maps of the workspace at root without writing
// files.
func Render(root string) (Maps, error) {
	abs, err := canonicalRoot(root)
	if err != nil {
		return Maps{}, err
	}
	return renderAt(abs), nil
}

// Write renders and writes the static maps of the workspace at root.
func Write(root string) error {
	abs, err := canonicalRoot(root)
	if err != nil {
		return err
	}
	maps := renderAt(abs)
	dir := MapsDir(abs)
	// #nosec G301 -- static index maps are repository docs (0755 directory)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range mapFiles {
		// #nosec G306 -- static index maps are repository docs (0644)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(maps.mapContent(name)), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Check compares the static maps rendered from the tree at root with the
// map files on disk and returns one "<map path>: <reason>" line per drifted
// or missing map file. The volatile commit/build header line is ignored;
// nothing is written.
func Check(root string) ([]string, error) {
	abs, err := canonicalRoot(root)
	if err != nil {
		return nil, err
	}
	maps := renderAt(abs)
	dir := MapsDir(abs)
	relDir := strings.Join([]string{"doc", "ai", "index"}, "/")
	var drift []string
	for _, name := range mapFiles {
		rel := path.Join(relDir, name)
		// #nosec G304 -- reads generated index map under the repository index directory
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				drift = append(drift, rel+": missing")
				continue
			}
			return nil, err
		}
		if !sameMapContent(maps.mapContent(name), string(data)) {
			drift = append(drift, rel+": out of date")
		}
	}
	return drift, nil
}

// renderAt renders the static maps of a canonical workspace root.
func renderAt(abs string) Maps {
	return renderMaps(readModule(abs), gitCommit(abs), time.Now(), walkSources(abs))
}

// canonicalRoot returns an absolute, symlink-resolved workspace root.
func canonicalRoot(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		root = wd
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return filepath.Clean(abs), nil
}

// readModule reads the module path from go.mod.
func readModule(root string) string {
	// #nosec G304 -- repository go.mod under the indexed workspace root
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			mod := strings.TrimSpace(strings.TrimPrefix(line, "module "))
			mod = strings.Trim(mod, `"`)
			return mod
		}
	}
	return ""
}

// gitCommit returns the short git hash of HEAD (empty when git is absent).
func gitCommit(root string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--short", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// sameMapContent compares two rendered maps ignoring the volatile header.
func sameMapContent(want, got string) bool {
	return normalizeMapHeader(want) == normalizeMapHeader(got)
}

// normalizeMapHeader replaces the commit/build header line with a fixed
// marker so timestamps and revisions do not count as map drift.
func normalizeMapHeader(content string) string {
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "# commit:") {
			lines[i] = "# commit:"
		}
	}
	return strings.Join(lines, "\n")
}

// EOF: "maps.go"
