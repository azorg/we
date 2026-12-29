// File: "query.go"

package idx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// ErrPartial reports a structural query that depends on partial analysis.
var ErrPartial = errors.New("idx: partial analysis results in index; structural query refused")

// Stats returns the cache status for root.
func Stats(root string) Status {
	return Inspect(root)
}

// Text formats a status for CLI/tool/MCP output.
func (s Status) Text() string {
	built := "-"
	if !s.Built.IsZero() {
		built = s.Built.Format(timeLayout)
	}
	return fmt.Sprintf("root:     %s\nmodule:   %s\ncache:    %s (%d bytes)\nstate:    %s\nschema:   %d\ncommit:   %s\nbuilt:    %s\nfiles:    %d\ndecls:    %d\nsections: %d\ndocs:     %d\npackages: %d",
		s.Root, s.Module, s.Cache, s.CacheBytes, s.State, s.SchemaVersion,
		s.Commit, built, s.Files, s.Decls, s.Sections, s.Docs, s.Packages)
}

// NormalizeAction maps user/MCP action aliases to canonical actions.
func NormalizeAction(action string) (string, error) {
	a := strings.ToLower(strings.TrimSpace(action))
	switch a {
	case "search", "sym", "symbol", "refs", "file", "map", "docs", "stats":
		if a == "symbol" {
			a = "sym"
		}
		return a, nil
	}
	return "", fmt.Errorf("unknown idx action %q (search|sym|refs|file|map|docs|stats)", action)
}

// Run executes one index query against a fresh index.
func Run(root, action, query string, limit int) (Response, error) {
	return RunContext(context.Background(), root, action, query, limit)
}

// RunContext executes a query with cancellable index refresh and reference scan.
func RunContext(ctx context.Context, root, action, query string, limit int) (Response, error) {
	act, err := NormalizeAction(action)
	if err != nil {
		return Response{}, err
	}
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	if act != "map" && act != "docs" && act != "stats" && strings.TrimSpace(query) == "" {
		return Response{}, fmt.Errorf("idx %s requires a query", act)
	}
	snap, err := storeLoadFreshIndex(ctx, root)
	if err != nil {
		return Response{}, err
	}
	if perr := partialError(act, partialPathsForAction(act, query, snap)); perr != nil {
		return Response{}, perr
	}
	idx := snap.index
	resp := Response{Action: act, Query: strings.TrimSpace(query)}
	switch act {
	case "search":
		resp.Hits = Search(idx, query, limit)
	case "sym":
		resp.Hits = Sym(idx, query, limit)
	case "refs":
		hits, rerr := refs(ctx, idx.Root, idx, query, limit)
		if rerr != nil {
			return Response{}, rerr
		}
		resp.Hits = hits
	case "file":
		resp.Hits = File(idx, query, limit)
	case "map":
		resp.Hits = Map(idx, query, limit)
	case "docs":
		resp.Hits = Docs(idx, query, limit)
	case "stats":
		st := statusForIndex(idx)
		resp.Stats = &st
		return resp, nil
	}
	resp.Count = len(resp.Hits)
	return resp, nil
}

// partialPathsForAction selects partial files whose incompleteness affects act.
func partialPathsForAction(action, query string, snap *storeSnapshot) []string {
	if snap == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	switch action {
	case "refs":
		return nil
	case "file":
		var out []string
		for _, p := range snap.partial {
			if q == "" || strings.Contains(strings.ToLower(p), q) {
				out = append(out, p)
			}
		}
		return out
	case "docs":
		var out []string
		for _, f := range snap.files {
			if !f.partial || f.kind != "doc" {
				continue
			}
			if q == "" || strings.Contains(strings.ToLower(f.path), q) ||
				strings.Contains(strings.ToLower(f.title), q) {
				out = append(out, f.path)
			}
		}
		return out
	case "map":
		var out []string
		for _, f := range snap.files {
			if !f.partial || f.kind != "go" {
				continue
			}
			dir := pathpkg.Dir(f.path)
			if dir == "." {
				dir = ""
			}
			pkg := dir
			if snap.meta.module != "" {
				if dir == "" {
					pkg = snap.meta.module
				} else {
					pkg = snap.meta.module + "/" + dir
				}
			} else if pkg == "" {
				pkg = "."
			}
			if q == "" || strings.Contains(strings.ToLower(shortPackage(pkg, snap.meta.module)), q) ||
				strings.Contains(strings.ToLower(pkg), q) {
				out = append(out, f.path)
			}
		}
		return out
	default:
		// stats, search, sym and export depend on the whole snapshot.
		return snap.partial
	}
}

// statusForIndex builds status metadata for a loaded index.
func statusForIndex(idx *Index) Status {
	st := Status{
		Root: idx.Root, Module: idx.Module, State: "fresh",
		SchemaVersion: idx.SchemaVersion, Commit: idx.Commit, Built: idx.Built,
		Files: len(idx.Files), Decls: len(idx.Decls), Sections: len(idx.Sections),
		Docs: len(idx.Docs), Packages: len(idx.Pkgs),
	}
	if cache, err := CachePath(idx.Root); err == nil {
		st.Cache = cache
		st.StorageSchema = StorageSchemaVersion
		if total, terr := storeTotalBytes(cache); terr == nil {
			st.CacheBytes = total
		}
	}
	return st
}

// Text formats a response for CLI/tool/MCP output.
func (r Response) Text() string {
	if r.Stats != nil {
		return r.Stats.Text()
	}
	if len(r.Hits) == 0 {
		return "no matches"
	}
	return FormatHits(r.Hits)
}

// TruncateOutput caps text at max bytes with an explicit marker.
func TruncateOutput(text string, max int) string {
	if max <= 0 || len(text) <= max {
		return text
	}
	if max > len(text) {
		max = len(text)
	}
	return text[:max] + "\n...[truncated]"
}

// declEnd returns the declaration end line (at least the start line).
func declEnd(d Decl) int {
	if d.End >= d.Line && d.End > 0 {
		return d.End
	}
	return d.Line
}

// Search matches declarations and documents by case-insensitive substring.
func Search(idx *Index, query string, limit int) []Hit {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || idx == nil {
		return nil
	}
	var out []Hit
	for _, d := range idx.Decls {
		if len(out) >= limit {
			return out
		}
		if !isDeclaration(d.Kind) {
			continue
		}
		if strings.Contains(strings.ToLower(d.Name), q) ||
			strings.Contains(strings.ToLower(d.Doc), q) {
			out = append(out, Hit{
				Path: d.File, Start: d.Line, End: declEnd(d), Kind: d.Kind,
				Name: RedactLine(d.Name), Recv: d.Recv, Doc: RedactLine(d.Doc),
			})
		}
	}
	for _, d := range idx.Docs {
		if len(out) >= limit {
			return out
		}
		if strings.Contains(strings.ToLower(d.Path), q) ||
			strings.Contains(strings.ToLower(d.Title), q) {
			out = append(out, Hit{
				Path: d.Path, Start: 1, End: docEnd(d), Kind: "doc",
				Title: RedactLine(d.Title), Lines: d.Lines,
			})
		}
	}
	return out
}

// Sym returns declarations of a symbol (exact name, else substring).
func Sym(idx *Index, name string, limit int) []Hit {
	name = strings.TrimSpace(name)
	if name == "" || idx == nil {
		return nil
	}
	exact := false
	for _, d := range idx.Decls {
		if isDeclaration(d.Kind) && d.Name == name {
			exact = true
			break
		}
	}
	var out []Hit
	for _, d := range idx.Decls {
		if len(out) >= limit {
			return out
		}
		if !isDeclaration(d.Kind) {
			continue
		}
		if d.Name != name && (exact || !strings.Contains(d.Name, name)) {
			continue
		}
		out = append(out, Hit{
			Path: d.File, Start: d.Line, End: declEnd(d), Kind: d.Kind,
			Name: RedactLine(d.Name), Recv: d.Recv, Doc: RedactLine(d.Doc),
		})
	}
	return out
}

// Refs scans indexed files for lines mentioning name.
func Refs(root string, idx *Index, name string, limit int) ([]Hit, error) {
	return refs(context.Background(), root, idx, name, limit)
}

func refs(ctx context.Context, root string, idx *Index, name string, limit int) ([]Hit, error) {
	name = strings.TrimSpace(name)
	if name == "" || idx == nil {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		return nil, nil
	}
	needle := []byte(name)
	files := make([]FileMeta, 0, len(idx.Files))
	for _, f := range idx.Files {
		if f.Kind != "binary" && f.Kind != "skipped" {
			files = append(files, f)
		}
	}
	var out []Hit
	for start := 0; start < len(files); start += refsChunkFiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := start + refsChunkFiles
		if end > len(files) {
			end = len(files)
		}
		res, err := refsScanChunk(ctx, root, files[start:end], needle, limit)
		if err != nil {
			return nil, err
		}
		for i := range res {
			for _, h := range res[i] {
				out = append(out, h)
				if len(out) >= limit {
					return out, nil
				}
			}
		}
	}
	return out, nil
}

// refsChunkFiles is the ordered batch size for parallel reference scans.
const refsChunkFiles = 64

// refsScanChunk scans one ordered batch of files in parallel and returns
// hits in batch order. Unreadable files contribute no hits, as in a serial scan.
func refsScanChunk(ctx context.Context, root string, files []FileMeta, needle []byte, limit int) ([][]Hit, error) {
	res := make([][]Hit, len(files))
	workers := runtime.GOMAXPROCS(0)
	if workers > 4 {
		workers = 4
	}
	if workers > len(files) {
		workers = len(files)
	}
	if workers <= 1 {
		for i, f := range files {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			res[i] = refsScanFile(root, f, needle, limit)
		}
		return res, nil
	}
	var wg sync.WaitGroup
	var firstErr error
	var errOnce sync.Once
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := w; i < len(files); i += workers {
				if err := ctx.Err(); err != nil {
					errOnce.Do(func() { firstErr = err })
					return
				}
				res[i] = refsScanFile(root, files[i], needle, limit)
			}
		}(w)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return res, nil
}

// refsScanFile scans one indexed file for lines mentioning needle.
func refsScanFile(root string, f FileMeta, needle []byte, limit int) []Hit {
	limitBytes := int64(MaxSourceBytes)
	if f.Kind == "doc" {
		limitBytes = MaxDocBytes
	}
	path := filepath.Join(root, filepath.FromSlash(f.Path))
	data, err := readRegularFile(path, limitBytes)
	if err != nil || len(data) == 0 {
		return nil
	}
	var out []Hit
	for start, lineNo := 0, 1; start <= len(data); lineNo++ {
		var line []byte
		next := -1
		if i := bytes.IndexByte(data[start:], '\n'); i >= 0 {
			line = data[start : start+i]
			next = start + i + 1
		} else {
			line = data[start:]
		}
		if bytes.Contains(line, needle) {
			text := truncateText(strings.TrimSpace(string(line)), maxRefLineBytes)
			out = append(out, Hit{
				Path: f.Path, Start: lineNo, End: lineNo, Line: lineNo,
				Kind: "ref", Text: RedactLine(text),
			})
			if len(out) >= limit {
				break
			}
		}
		if next < 0 {
			break
		}
		start = next
	}
	return out
}

// File returns declarations, sections and the document entry of matching files.
func File(idx *Index, filter string, limit int) []Hit {
	q := strings.ToLower(strings.TrimSpace(filter))
	if q == "" || idx == nil {
		return nil
	}
	var out []Hit
	for _, d := range idx.Decls {
		if len(out) >= limit {
			return out
		}
		if !strings.Contains(strings.ToLower(d.File), q) {
			continue
		}
		out = append(out, Hit{
			Path: d.File, Start: d.Line, End: declEnd(d), Kind: d.Kind,
			Name: RedactLine(d.Name), Recv: d.Recv, Doc: RedactLine(d.Doc),
		})
	}
	for _, s := range idx.Sections {
		if len(out) >= limit {
			return out
		}
		if !strings.Contains(strings.ToLower(s.Path), q) {
			continue
		}
		out = append(out, Hit{
			Path: s.Path, Start: s.Start, End: s.End, Kind: "section",
			Title: RedactLine(s.Title),
		})
	}
	for _, d := range idx.Docs {
		if len(out) >= limit {
			return out
		}
		if !strings.Contains(strings.ToLower(d.Path), q) {
			continue
		}
		out = append(out, Hit{
			Path: d.Path, Start: 1, End: docEnd(d), Kind: "doc",
			Title: RedactLine(d.Title), Lines: d.Lines,
		})
	}
	return out
}

// Map returns the package map, optionally filtered by a package substring.
func Map(idx *Index, filter string, limit int) []Hit {
	q := strings.ToLower(strings.TrimSpace(filter))
	if idx == nil {
		return nil
	}
	var out []Hit
	for _, p := range idx.Pkgs {
		if len(out) >= limit {
			break
		}
		short := shortPackage(p.Path, idx.Module)
		if q != "" && !strings.Contains(strings.ToLower(short), q) &&
			!strings.Contains(strings.ToLower(p.Path), q) {
			continue
		}
		out = append(out, Hit{
			Path: short, Package: p.Path, Kind: "package",
			Files: p.Files, Tests: p.Tests, Lines: p.Lines,
		})
	}
	return out
}

// Docs returns the document list filtered by path or title substring.
func Docs(idx *Index, filter string, limit int) []Hit {
	q := strings.ToLower(strings.TrimSpace(filter))
	if idx == nil {
		return nil
	}
	var out []Hit
	for _, d := range idx.Docs {
		if len(out) >= limit {
			break
		}
		if q != "" && !strings.Contains(strings.ToLower(d.Path), q) &&
			!strings.Contains(strings.ToLower(d.Title), q) {
			continue
		}
		out = append(out, Hit{
			Path: d.Path, Start: 1, End: docEnd(d), Kind: "doc",
			Title: RedactLine(d.Title), Lines: d.Lines,
		})
	}
	return out
}

// docEnd returns the last line of a document entry.
func docEnd(d Doc) int {
	if d.Lines > 0 {
		return d.Lines
	}
	return 1
}

// isDeclaration reports whether a declaration kind is a symbol rather than
// an import or source relation.
func isDeclaration(kind string) bool {
	return kind != "import" && kind != "source"
}

// FormatHits renders hits as compact text lines.
func FormatHits(hits []Hit) string {
	lines := make([]string, 0, len(hits))
	for _, h := range hits {
		var line string
		switch h.Kind {
		case "package":
			line = fmt.Sprintf("%-40s files=%-3d tests=%-3d lines=%d",
				h.Path, h.Files, h.Tests, h.Lines)
		case "doc":
			end := h.End
			if end <= 0 {
				end = docEnd(Doc{Lines: h.Lines})
			}
			line = fmt.Sprintf("%s:1-%d: doc %s", h.Path, end, h.Title)
		case "section":
			line = fmt.Sprintf("%s:%d-%d: section %s", h.Path, h.Start, h.End, h.Title)
		case "ref":
			lineNum := h.Line
			if lineNum == 0 {
				lineNum = h.Start
			}
			line = fmt.Sprintf("%s:%d: %s", h.Path, lineNum, h.Text)
		default:
			start := h.Start
			if start == 0 {
				start = h.Line
			}
			end := h.End
			if end < start {
				end = start
			}
			recv := ""
			if h.Recv != "" {
				recv = "(" + h.Recv + ")."
			}
			line = fmt.Sprintf("%s:%d-%d: %s %s%s",
				h.Path, start, end, h.Kind, recv, h.Name)
			if h.Doc != "" {
				line += "  // " + truncateText(h.Doc, 70)
				if len([]rune(h.Doc)) > 70 {
					line += "..."
				}
			}
		}
		lines = append(lines, RedactLine(line))
	}
	return strings.Join(lines, "\n")
}

// EOF: "query.go"
