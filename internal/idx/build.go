// File: "build.go"

package idx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FindRoot returns the workspace root for start: the nearest directory
// containing go.mod or .git, or the absolute start directory itself.
func FindRoot(start string) (string, error) {
	if strings.TrimSpace(start) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		start = wd
	}
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	dir := abs
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return abs, nil
		}
		dir = parent
	}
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

// CachePath returns the active SQLite index cache path for root. The store
// lives outside the repository in a dedicated private directory (see
// storeDirName). LegacyCachePath returns the previous JSON v2 cache path.
func CachePath(root string) (string, error) {
	abs, err := canonicalRoot(root)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	name := hex.EncodeToString(sum[:8]) + ".db"
	base := strings.TrimSpace(os.Getenv("WEIDX_CACHE"))
	if base == "" {
		base = strings.TrimSpace(os.Getenv("XDG_CACHE_HOME"))
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, ".cache")
		}
	}
	return filepath.Join(base, storeDirName, name), nil
}

// LegacyCachePath returns the JSON v2 cache path for root used by the
// previous index client. The SQLite store never writes this file.
func LegacyCachePath(root string) (string, error) {
	abs, err := canonicalRoot(root)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	name := hex.EncodeToString(sum[:8]) + ".json"
	if dir := strings.TrimSpace(os.Getenv("WEIDX_CACHE")); dir != "" {
		return filepath.Join(dir, name), nil
	}
	base := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME"))
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".cache")
	}
	return filepath.Join(base, cacheDirName, name), nil
}

// skipDir reports whether a directory is not indexed.
func skipDir(name string) bool {
	switch name {
	case ".git", "bin", "vendor", "node_modules", "testdata",
		"dist", "logs", ".cache", "build", ".venv",
		"__pycache__", "coverage", ".we":
		return true
	}
	return false
}

// skipRelDir reports whether a workspace-relative directory is generated.
func skipRelDir(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return false
	}
	return filepath.ToSlash(rel) == strings.Join([]string{"doc", "ai", "index"}, "/")
}

// skipFile reports whether a file name is not indexed.
func skipFile(name string) bool {
	if strings.HasSuffix(name, ".test-cover.html") ||
		strings.HasSuffix(name, ".out") || strings.HasSuffix(name, ".sum") {
		return true
	}
	return secretFileName(name)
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

// Sentinels returned by readRegularFile for skipped inputs.
var (
	errReadNotRegular = errors.New("not a regular file")
	errReadSizeLimit  = errors.New("file size limit")
)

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

// readPrefix reads up to maxBytes from a regular file without following a symlink.
func readPrefix(path string, maxBytes int64) ([]byte, error) {
	f, err := openNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	return io.ReadAll(io.LimitReader(f, maxBytes))
}

// isSourceCandidate reports whether a file can belong to the workspace index.
func isSourceCandidate(path, name string) bool {
	if classifySource(name, "") != "" {
		return true
	}
	if filepath.Ext(name) != "" {
		return false
	}
	prefix, err := readPrefix(path, 257)
	if err != nil {
		return false
	}
	return classifyShebang(string(prefix)) != ""
}

// snapshotFiles stats all indexable files under root.
func snapshotFiles(ctx context.Context, root string) (map[string]FileMeta, error) {
	out := map[string]FileMeta{}
	prefix := root
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, werr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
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
		if !isSourceCandidate(p, name) {
			return nil
		}
		size, mtime, regular, ok := lstatEntry(p)
		if !ok || !regular {
			return nil
		}
		var rel string
		if strings.HasPrefix(p, prefix) {
			rel = filepath.ToSlash(p[len(prefix):])
		} else {
			r, rerr := filepath.Rel(root, p)
			if rerr != nil {
				return nil
			}
			rel = filepath.ToSlash(r)
		}
		out[rel] = FileMeta{Path: rel, Size: size, ModTime: mtime}
		return nil
	})
	return out, err
}

// sameSnapshot compares cached files with the current file snapshot.
func sameSnapshot(cur map[string]FileMeta, files []FileMeta) bool {
	if len(cur) != len(files) {
		return false
	}
	for _, f := range files {
		c, ok := cur[f.Path]
		if !ok || c.Size != f.Size || c.ModTime != f.ModTime {
			return false
		}
	}
	return true
}

// idxFresh reports whether the cached index matches files and git HEAD.
func idxFresh(ctx context.Context, root string, idx *Index) bool {
	if idx == nil || idx.SchemaVersion != SchemaVersion ||
		filepath.Clean(idx.Root) != root {
		return false
	}
	cur, err := snapshotFiles(ctx, root)
	if err != nil || !sameSnapshot(cur, idx.Files) {
		return false
	}
	return gitCommitContext(ctx, root) == idx.Commit
}

// Build performs a full index rebuild and publishes it to the SQLite store.
func Build(root string) (*Index, error) {
	return storeBuildIndex(root)
}

// Load reads the stored snapshot without refreshing it.
func Load(root string) (*Index, error) {
	return storeLoadIndex(root)
}

// LoadFresh returns a fresh index, rebuilding and publishing it transparently
// when the store is missing, stale or has an incompatible schema.
func LoadFresh(root string) (*Index, error) {
	return loadFresh(context.Background(), root)
}

// loadFresh returns a fresh snapshot index for ctx.
func loadFresh(ctx context.Context, root string) (*Index, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	snap, err := storeLoadFreshIndex(ctx, root)
	if err != nil {
		return nil, err
	}
	return snap.index, nil
}

// Check reports whether the store exists and is fresh without rebuilding.
func Check(root string) (bool, string, error) {
	return storeCheck(root)
}

// Inspect returns the store state without building the index.
func Inspect(root string) Status {
	return storeInspect(root)
}

// saveIndex writes the cache atomically with mode 0600.
func saveIndex(ctx context.Context, cache string, idx *Index) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(data) > MaxCacheBytes {
		return fmt.Errorf("cache size %d exceeds limit %d", len(data), MaxCacheBytes)
	}
	dir := filepath.Dir(cache)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".we-idx-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, cache); err != nil {
		return err
	}
	if err := os.Chmod(cache, 0o600); err != nil {
		return err
	}
	rememberDecodedIndex(cache, data, idx)
	return nil
}

// Decoded-cache reuse bounds: entries and one byte-sized entry limit.
const (
	maxDecodedCaches     = 2
	maxDecodedCacheBytes = 8 << 20
)

// decodedCacheEntry stores one decoded index with the exact JSON byte copy
// it was decoded from so any cache change is re-read and re-decoded.
type decodedCacheEntry struct {
	data []byte
	idx  *Index
}

// decodedCaches keeps decoded indexes in memory for unchanged cache bytes.
// Shared returned indexes must be treated as read-only.
var decodedCaches = struct {
	sync.Mutex
	entries map[string]decodedCacheEntry
}{}

// fetchDecodedIndex returns a cached decoded index when data matches exactly.
func fetchDecodedIndex(cache string, data []byte) (*Index, bool) {
	decodedCaches.Lock()
	defer decodedCaches.Unlock()
	entry, ok := decodedCaches.entries[cache]
	if !ok || !bytes.Equal(entry.data, data) {
		return nil, false
	}
	return entry.idx, true
}

// storeDecodedIndex remembers a decoded index and its exact JSON bytes.
func storeDecodedIndex(cache string, data []byte, idx *Index) {
	if len(data) > maxDecodedCacheBytes {
		return
	}
	decodedCaches.Lock()
	defer decodedCaches.Unlock()
	if decodedCaches.entries == nil || len(decodedCaches.entries) >= maxDecodedCaches {
		decodedCaches.entries = make(map[string]decodedCacheEntry, maxDecodedCaches)
	}
	decodedCaches.entries[cache] = decodedCacheEntry{data: data, idx: idx}
}

// rememberDecodedIndex stores idx for the JSON bytes just published.
func rememberDecodedIndex(cache string, data []byte, idx *Index) {
	storeDecodedIndex(cache, data, idx)
}

// loadIndex reads the cache without following a final symlink.

// loadIndex reads the cache without following a final symlink.
func loadIndex(cache string) (*Index, error) {
	f, err := openNoFollow(cache)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("cache is not a regular file")
	}
	if st.Size() < 0 || st.Size() > MaxCacheBytes {
		return nil, errors.New("cache size limit")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxCacheBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > MaxCacheBytes {
		return nil, errors.New("cache size limit")
	}
	if cached, ok := fetchDecodedIndex(cache, data); ok {
		return cached, nil
	}
	var idx Index
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, err
	}
	storeDecodedIndex(cache, data, &idx)
	return &idx, nil
}

// rebuild incrementally rebuilds the index from root using old when valid.
func rebuild(ctx context.Context, root string, old *Index) (*Index, error) {
	snap, err := snapshotFiles(ctx, root)
	if err != nil {
		return nil, err
	}
	idx := &Index{SchemaVersion: SchemaVersion, Root: root, Module: readModule(root)}
	if old != nil && old.SchemaVersion == SchemaVersion &&
		filepath.Clean(old.Root) == root {
		oldFiles := make(map[string]FileMeta, len(old.Files))
		for _, f := range old.Files {
			oldFiles[f.Path] = f
		}
		keep := map[string]bool{}
		var parsePaths []string
		for rel, meta := range snap {
			if !isGoFile(rel) && !isDocFile(rel) {
				continue
			}
			prev, ok := oldFiles[rel]
			if ok && prev.Size == meta.Size && prev.ModTime == meta.ModTime {
				idx.Files = append(idx.Files, prev)
				keep[rel] = true
				continue
			}
			parsePaths = append(parsePaths, rel)
		}
		for _, d := range old.Decls {
			if keep[d.File] {
				idx.Decls = append(idx.Decls, d)
			}
		}
		for _, s := range old.Sections {
			if keep[s.Path] {
				idx.Sections = append(idx.Sections, s)
			}
		}
		for _, d := range old.Docs {
			if keep[d.Path] {
				idx.Docs = append(idx.Docs, d)
			}
		}
		sort.Strings(parsePaths)
		for _, rel := range parsePaths {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if err := parseOne(ctx, root, rel, snap[rel], idx); err != nil {
				return nil, err
			}
		}
	} else {
		paths := make([]string, 0, len(snap))
		for rel := range snap {
			if !isGoFile(rel) && !isDocFile(rel) {
				continue
			}
			paths = append(paths, rel)
		}
		sort.Strings(paths)
		for _, rel := range paths {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if err := parseOne(ctx, root, rel, snap[rel], idx); err != nil {
				return nil, err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sort.Slice(idx.Decls, func(i, j int) bool {
		if idx.Decls[i].File != idx.Decls[j].File {
			return idx.Decls[i].File < idx.Decls[j].File
		}
		if idx.Decls[i].Line != idx.Decls[j].Line {
			return idx.Decls[i].Line < idx.Decls[j].Line
		}
		if idx.Decls[i].Name != idx.Decls[j].Name {
			return idx.Decls[i].Name < idx.Decls[j].Name
		}
		if idx.Decls[i].Kind != idx.Decls[j].Kind {
			return idx.Decls[i].Kind < idx.Decls[j].Kind
		}
		if idx.Decls[i].Recv != idx.Decls[j].Recv {
			return idx.Decls[i].Recv < idx.Decls[j].Recv
		}
		return idx.Decls[i].End < idx.Decls[j].End
	})
	sort.Slice(idx.Sections, func(i, j int) bool {
		if idx.Sections[i].Path != idx.Sections[j].Path {
			return idx.Sections[i].Path < idx.Sections[j].Path
		}
		return idx.Sections[i].Start < idx.Sections[j].Start
	})
	sort.Slice(idx.Docs, func(i, j int) bool { return idx.Docs[i].Path < idx.Docs[j].Path })
	sort.Slice(idx.Files, func(i, j int) bool { return idx.Files[i].Path < idx.Files[j].Path })
	idx.Pkgs = buildPkgs(idx.Files, idx.Module)
	idx.Commit = gitCommitContext(ctx, root)
	idx.Built = time.Now().UTC()
	return idx, nil
}

// parseOne parses one file and appends its declarations or document data.
func parseOne(ctx context.Context, root, rel string, meta FileMeta, idx *Index) error {
	path := filepath.Join(root, filepath.FromSlash(rel))
	limit := int64(MaxSourceBytes)
	if isDocFile(filepath.Base(rel)) {
		limit = MaxDocBytes
	}
	data, err := readRegularFile(path, limit)
	if errors.Is(err, errReadSizeLimit) {
		return fileSizeLimitError(rel, classifySource(rel, ""), limit)
	}
	if err != nil {
		meta.Kind = "skipped"
		idx.Files = append(idx.Files, meta)
		return nil
	}
	if bytes.IndexByte(data, 0) >= 0 {
		meta.Kind = "binary"
		idx.Files = append(idx.Files, meta)
		return nil
	}
	lines := countLines(data)
	meta.Lines = lines
	language := classifySource(rel, string(data[:min(len(data), 257)]))
	switch language {
	case "":
		// The file changed between snapshot and read, or is unsupported.
		return nil
	case "go":
		meta.Kind = "go"
		decls, pkgName, imports, perr := parseGoFile(rel, data)
		meta.Pkg = pkgName
		meta.Imports = imports
		if perr == nil {
			idx.Decls = append(idx.Decls, decls...)
		}
	case "doc":
		meta.Kind = "doc"
		doc, sections := parseDocFile(rel, data, lines)
		idx.Docs = append(idx.Docs, doc)
		idx.Sections = append(idx.Sections, sections...)
	default:
		analyzer := currentSourceAnalyzer()
		if analyzer == nil {
			return errors.New("idx: source analyzer is not configured")
		}
		raw, aerr := analyzer.Analyze(ctx, language, string(data))
		if aerr != nil {
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			return fmt.Errorf("idx: analyze %q (%s): %w", rel, language, aerr)
		}
		reply, derr := decodeAnalysis(raw, language, lines, maxAnalysisReplyBytes, maxAnalysisRows)
		if derr != nil {
			return fmt.Errorf("idx: analyze %q (%s): %w", rel, language, derr)
		}
		meta.Kind = language
		meta.Partial = reply.partial
		for _, row := range reply.rows {
			idx.Decls = append(idx.Decls, Decl{
				Name: row.name, Kind: row.kind, Recv: row.owner,
				File: rel, Line: row.start, End: row.end,
			})
		}
	}
	idx.Files = append(idx.Files, meta)
	return nil
}

// parseGoFile parses declarations, package name and imports of one file.
func parseGoFile(rel string, data []byte) ([]Decl, string, []string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, rel, data, parser.ParseComments)
	if err != nil || f == nil {
		return nil, "", nil, err
	}
	out, pkg, imports := collectGoFile(fset, f, rel)
	return out, pkg, imports, nil
}

// parseGoFileStore parses one Go file for the SQLite store. Incomplete input
// yields its confirmed declarations with partial=true instead of an error.
func parseGoFileStore(rel string, data []byte) (decls []Decl, pkg string, imports []string, partial bool) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, rel, data, parser.ParseComments)
	if f == nil {
		return nil, "", nil, true
	}
	decls, pkg, imports = collectGoFile(fset, f, rel)
	return decls, pkg, imports, err != nil
}

// collectGoFile extracts declarations, package name and imports from a parsed Go file.
func collectGoFile(fset *token.FileSet, f *ast.File, rel string) ([]Decl, string, []string) {
	var out []Decl
	docText := func(d *ast.CommentGroup) string {
		if d == nil {
			return ""
		}
		t := strings.TrimSpace(d.Text())
		if i := strings.IndexByte(t, '\n'); i >= 0 {
			t = t[:i]
		}
		if len(t) > 160 {
			t = t[:160] + "..."
		}
		return t
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Name == nil {
				continue
			}
			kind := "func"
			recv := ""
			if d.Recv != nil && len(d.Recv.List) > 0 {
				kind = "method"
				recv = recvName(d.Recv)
			}
			line := fset.Position(d.Pos()).Line
			end := fset.Position(d.End()).Line
			if end < line {
				end = line
			}
			out = append(out, Decl{
				Name: d.Name.Name, Kind: kind, Recv: recv,
				File: rel, Line: line, End: end, Doc: docText(d.Doc),
			})
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch sp := spec.(type) {
				case *ast.TypeSpec:
					if sp.Name == nil {
						continue
					}
					line := fset.Position(sp.Pos()).Line
					end := fset.Position(sp.End()).Line
					if end < line {
						end = line
					}
					out = append(out, Decl{
						Name: sp.Name.Name, Kind: "type",
						File: rel, Line: line, End: end,
						Doc: docText(pickDoc(sp.Doc, d.Doc)),
					})
				case *ast.ValueSpec:
					kind := "var"
					if d.Tok == token.CONST {
						kind = "const"
					}
					line := fset.Position(sp.Pos()).Line
					end := fset.Position(sp.End()).Line
					if end < line {
						end = line
					}
					for _, n := range sp.Names {
						if n == nil {
							continue
						}
						out = append(out, Decl{
							Name: n.Name, Kind: kind,
							File: rel, Line: line, End: end,
							Doc: docText(pickDoc(sp.Doc, d.Doc)),
						})
					}
				}
			}
		}
	}
	pkg := ""
	if f.Name != nil {
		pkg = f.Name.Name
	}
	imports := make([]string, 0, len(f.Imports))
	seen := map[string]bool{}
	for _, spec := range f.Imports {
		if spec.Path == nil {
			continue
		}
		p, uerr := strconv.Unquote(spec.Path.Value)
		if uerr != nil || p == "" || seen[p] {
			continue
		}
		seen[p] = true
		imports = append(imports, p)
	}
	sort.Strings(imports)
	return out, pkg, imports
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

// markdownHeadingRe matches one Markdown ATX heading.
var markdownHeadingRe = regexp.MustCompile(`^(#{1,6})[ \t]+(.+?)[ \t]*#*[ \t]*$`)

// parseDocFile extracts the document title and heading sections.
func parseDocFile(rel string, data []byte, lines int) (Doc, []Section) {
	raw := strings.Split(string(data), "\n")
	title := ""
	for i := 0; i < len(raw); i++ {
		t := strings.TrimSpace(raw[i])
		if t == "" || strings.HasPrefix(t, "<!--") {
			continue
		}
		if i == 0 && t == "---" {
			// Skip the leading YAML front matter block (skills carry one).
			for j := 1; j < len(raw); j++ {
				if strings.TrimSpace(raw[j]) == "---" {
					i = j
					break
				}
			}
			continue
		}
		t = strings.TrimLeft(t, "#")
		t = strings.TrimSpace(t)
		if len(t) > 120 {
			t = t[:120]
		}
		title = t
		break
	}
	var sections []Section
	ext := strings.ToLower(filepath.Ext(rel))
	if ext == ".md" {
		type openSection struct {
			level int
			index int
		}
		var stack []openSection
		inFence := false
		for i, l := range raw {
			trimmed := strings.TrimSpace(l)
			if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}
			m := markdownHeadingRe.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			level := len(m[1])
			for len(stack) > 0 && stack[len(stack)-1].level >= level {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				end := i
				if end < sections[top.index].Start {
					end = sections[top.index].Start
				}
				sections[top.index].End = end
			}
			sections = append(sections, Section{
				Path: rel, Title: truncateText(strings.TrimSpace(m[2]), 120),
				Level: level, Start: i + 1, End: lines,
			})
			stack = append(stack, openSection{level: level, index: len(sections) - 1})
		}
		for _, top := range stack {
			sections[top.index].End = lines
		}
	} else if ext == ".txt" {
		type openSection struct {
			level int
			index int
		}
		var stack []openSection
		for i := 0; i < len(raw); i++ {
			if i+1 >= len(raw) {
				break
			}
			heading := strings.TrimSpace(raw[i])
			underline := strings.TrimSpace(raw[i+1])
			if heading == "" || !isSetextUnderline(underline) {
				continue
			}
			level := 2
			if strings.HasPrefix(underline, "=") {
				level = 1
			}
			line := i + 1
			for len(stack) > 0 && stack[len(stack)-1].level >= level {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				end := line - 1
				if end < sections[top.index].Start {
					end = sections[top.index].Start
				}
				sections[top.index].End = end
			}
			sections = append(sections, Section{
				Path: rel, Title: truncateText(heading, 120),
				Level: level, Start: line, End: lines,
			})
			stack = append(stack, openSection{level: level, index: len(sections) - 1})
			i++
		}
		for _, top := range stack {
			sections[top.index].End = lines
		}
	}
	return Doc{Path: rel, Lines: lines, Title: title}, sections
}

// isSetextUnderline reports whether a line is a setext heading underline.
func isSetextUnderline(line string) bool {
	if len(line) < 3 {
		return false
	}
	ch := line[0]
	if ch != '=' && ch != '-' {
		return false
	}
	for i := 0; i < len(line); i++ {
		if line[i] != ch {
			return false
		}
	}
	return true
}

// truncateText shortens text to at most n runes.
func truncateText(text string, n int) string {
	r := []rune(text)
	if len(r) <= n {
		return text
	}
	return string(r[:n])
}

// buildPkgs builds the package map from Go file metadata.
func buildPkgs(files []FileMeta, module string) []Package {
	type acc struct {
		files int
		tests int
		lines int
		imps  map[string]bool
	}
	byDir := map[string]*acc{}
	for _, f := range files {
		if f.Kind != "go" {
			continue
		}
		dir := path.Dir(f.Path)
		if dir == "." {
			dir = ""
		}
		a := byDir[dir]
		if a == nil {
			a = &acc{imps: map[string]bool{}}
			byDir[dir] = a
		}
		if strings.HasSuffix(f.Path, "_test.go") {
			a.tests++
		} else {
			a.files++
		}
		a.lines += f.Lines
		if !strings.HasSuffix(f.Path, "_test.go") {
			for _, imp := range f.Imports {
				a.imps[imp] = true
			}
		}
	}
	dirs := make([]string, 0, len(byDir))
	for dir := range byDir {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	out := make([]Package, 0, len(dirs))
	for _, dir := range dirs {
		a := byDir[dir]
		p := Package{Files: a.files, Tests: a.tests, Lines: a.lines, Dir: dir}
		if module != "" {
			if dir == "" {
				p.Path = module
			} else {
				p.Path = module + "/" + dir
			}
		} else {
			p.Path = dir
			if p.Path == "" {
				p.Path = "."
			}
		}
		for imp := range a.imps {
			p.Imports = append(p.Imports, imp)
		}
		sort.Strings(p.Imports)
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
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
	return gitCommitContext(context.Background(), root)
}

func gitCommitContext(parent context.Context, root string) string {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--short", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Maps holds the rendered static index maps of a workspace.
type Maps struct {
	Packages string
	Docs     string
	Readme   string
}

// mapFiles lists the static map files under the workspace index maps
// directory in render order.
var mapFiles = []string{"PACKAGES.txt", "DOCS.txt", "README.txt"}

// mapContent returns the rendered content of one static map file.
func (m Maps) mapContent(name string) string {
	switch name {
	case "PACKAGES.txt":
		return m.Packages
	case "DOCS.txt":
		return m.Docs
	default:
		return m.Readme
	}
}

// RenderMaps renders the static package/document maps of the workspace from
// an index without writing files.
func RenderMaps(idx *Index) Maps {
	var pkgs strings.Builder
	fmt.Fprintf(&pkgs, "# Package map of we (generated by we idx build --maps, do not edit by hand)\n")
	fmt.Fprintf(&pkgs, "# commit: %s, built: %s\n\n", idx.Commit, idx.Built.Format(timeLayout))
	fmt.Fprintf(&pkgs, "%-46s %6s %6s %6s\n", "PACKAGE", "FILES", "TESTS", "LINES")
	for _, p := range idx.Pkgs {
		short := shortPackage(p.Path, idx.Module)
		fmt.Fprintf(&pkgs, "%-46s %6d %6d %6d\n", short, p.Files, p.Tests, p.Lines)
	}
	var docs strings.Builder
	fmt.Fprintf(&docs, "# Document index of we (generated by we idx build --maps, do not edit by hand)\n")
	fmt.Fprintf(&docs, "# commit: %s, built: %s\n\n", idx.Commit, idx.Built.Format(timeLayout))
	fmt.Fprintf(&docs, "%-60s %6s  %s\n", "PATH", "LINES", "TITLE")
	for _, d := range idx.Docs {
		fmt.Fprintf(&docs, "%-60s %6d  %s\n", d.Path, d.Lines, d.Title)
	}
	readme := `we idx: generated artifacts (DO NOT EDIT BY HAND)

PACKAGES.txt - package map of the module (files, tests, lines).
DOCS.txt     - document index (path, lines, title).

Update: make index (we idx build --maps).
The index store (SQLite, storage schema v1) lives outside git:
${XDG_CACHE_HOME:-~/.cache}/we-idx-db/<workspace-hash>.db (mode 0600, dir 0700).
The legacy JSON v2 cache under we-idx/ is not updated; use we idx export
for a v2-compatible JSON snapshot.

Agent queries:
  we idx check             verify freshness (exit 1 if stale)
  we idx stats             index cache state
  we idx search <text>     declarations and documents
  we idx sym <name>        declarations of a symbol
  we idx refs <name>       all mentions
  we idx file <path>       declarations/document/sections of one file
  we idx map [filter]      package map
  we idx docs [filter]     documents
  we idx export            print a v2-compatible JSON snapshot
  we idx build [--maps]    rebuild the cache (--maps regenerates these files)
  we idx mcp               stdio MCP server for other agents
`
	return Maps{Packages: pkgs.String(), Docs: docs.String(), Readme: readme}
}

// WriteMaps regenerates the static package/document maps of the workspace.
func WriteMaps(root string, idx *Index) error {
	dir := filepath.Join(root, "doc", "ai", "index")
	// #nosec G301 -- static index maps are repository docs (0755 directory)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	maps := RenderMaps(idx)
	for _, name := range mapFiles {
		// #nosec G306 -- static index maps are repository docs (0644)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(maps.mapContent(name)), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// CheckMaps compares the static maps rendered from idx with the map files
// on disk and returns one "<map path>: <reason>" line per drifted or
// missing map file. The volatile commit/build header line is ignored;
// nothing is written.
func CheckMaps(root string, idx *Index) ([]string, error) {
	dir := filepath.Join(root, "doc", "ai", "index")
	maps := RenderMaps(idx)
	var drift []string
	for _, name := range mapFiles {
		rel := path.Join("doc", "ai", "index", name)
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

// timeLayout is the index build timestamp format.
const timeLayout = "2006.01.02 15:04"

// shortPackage strips the module prefix from a package import path.
func shortPackage(pkg, module string) string {
	if module != "" {
		if short := strings.TrimPrefix(pkg, module); short != pkg {
			if short == "" {
				return "."
			}
			return strings.TrimPrefix(short, "/")
		}
	}
	if pkg == "" {
		return "."
	}
	return pkg
}

// EOF: "build.go"
