// File: "export.go"

package idx

import (
	"context"
	"encoding/json"
	"fmt"
)

// Export returns a fresh v2-compatible snapshot projection of the SQLite index.
// It reads one confirmed generation and refuses partial or inaccessible data.
func Export(root string) (*Index, error) {
	return ExportContext(context.Background(), root)
}

// ExportContext returns a v2-compatible projection using a cancellable context.
func ExportContext(ctx context.Context, root string) (*Index, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	abs, err := canonicalRoot(root)
	if err != nil {
		return nil, err
	}
	if _, err := syncStore(ctx, abs, false); err != nil {
		return nil, err
	}
	snap, err := readStoreSnapshot(ctx, abs)
	if err != nil {
		return nil, err
	}
	if perr := partialError("export", exportPartialPaths(snap)); perr != nil {
		return nil, perr
	}
	fresh, reason, ferr := verifyFreshness(ctx, abs, snap)
	if ferr != nil {
		return nil, ferr
	}
	if !fresh {
		return nil, fmt.Errorf("export: snapshot changed: %s", reason)
	}
	return exportProjection(snap), nil
}

// ExportJSON marshals the v2-compatible snapshot projection as compact JSON.
func ExportJSON(root string) ([]byte, error) {
	return ExportJSONContext(context.Background(), root)
}

// ExportJSONContext marshals the projection using a cancellable context.
func ExportJSONContext(ctx context.Context, root string) ([]byte, error) {
	projection, err := ExportContext(ctx, root)
	if err != nil {
		return nil, err
	}
	return json.Marshal(projection)
}

// exportPartialPaths returns partial files that belong to the v2 projection.
func exportPartialPaths(snap *storeSnapshot) []string {
	var paths []string
	for _, f := range snap.files {
		if f.partial && (f.format == "go" || f.format == "doc") && f.kind != "skipped" {
			paths = append(paths, f.path)
		}
	}
	return paths
}

// exportProjection copies legacy-format records with output masking applied.
func exportProjection(snap *storeSnapshot) *Index {
	files := make([]storeFile, 0, len(snap.files))
	for _, f := range snap.files {
		if (f.format != "go" && f.format != "doc") || f.kind == "skipped" {
			continue
		}
		copied := storeFile{
			path: f.path, revision: f.revision, format: f.format, pkg: f.pkg,
			kind: f.kind, title: RedactLine(f.title), size: f.size, mtime: f.mtime,
			lines: f.lines, partial: f.partial,
		}
		if len(f.symbols) > 0 {
			copied.symbols = make([]storeSymbol, len(f.symbols))
			for i, s := range f.symbols {
				s.doc = RedactLine(s.doc)
				copied.symbols[i] = s
			}
		}
		if len(f.sections) > 0 {
			copied.sections = make([]snapshotSection, len(f.sections))
			for i, s := range f.sections {
				s.title = RedactLine(s.title)
				copied.sections[i] = s
			}
		}
		if len(f.imports) > 0 {
			copied.imports = append([]string(nil), f.imports...)
		}
		files = append(files, copied)
	}
	return indexFromStore(snap.meta.root, snap.meta.module, snap.meta.head, snap.meta.built, files)
}

// EOF: "export.go"
