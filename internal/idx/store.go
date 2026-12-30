// File: "store.go"

package idx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

// SQLite store layout, policy and handler versions (ADR-0087).
const (
	// storeDirName is the dedicated private directory for the SQLite store.
	storeDirName = "we-idx-db"

	// storePolicyVersion identifies the active access and indexing policy.
	storePolicyVersion = "default-v2"

	// storeAnalyzerVersion versions the built-in analyzers and their output.
	storeAnalyzerVersion = "builtin-polyglot-cfamily-default-context-v2"

	// storeFormats lists the formats indexed by this build.
	storeFormats = "go,doc,c,cpp,c-family,csharp,rust,lua,python,js,ts,bash"

	// storeBusyTimeout bounds writer lock waiting per attempt.
	storeBusyTimeout = 250 * time.Millisecond

	// storeSyncAttempts bounds publication retries on concurrent changes.
	storeSyncAttempts = 4
)

// storeMaxBytes caps the database size; a rollback journal of an open
// transaction is bounded separately by the database it restores.
var storeMaxBytes int64 = MaxStoreBytes

// storeSizeError reports a database beyond storeMaxBytes or a rollback journal
// beyond storeJournalBound. The journal holds one copy of each original page
// modified by the open transaction, so it is bounded by the database it
// restores rather than by the headroom left under the limit; charging it to
// the headroom made every in-place full rewrite of a store above half the
// limit fail (BUG-0180).
func storeSizeError(dbBytes, journalBytes int64) error {
	if dbBytes > storeMaxBytes {
		return fmt.Errorf("%w: store size %d exceeds limit %d", errStoreBoundary, dbBytes, storeMaxBytes)
	}
	if bound := storeJournalBound(dbBytes); journalBytes > bound {
		return fmt.Errorf("%w: rollback journal %d exceeds bound %d beside database %d",
			errStoreBoundary, journalBytes, bound, dbBytes)
	}
	return nil
}

// storeJournalHeadroom covers the sector-padded journal headers at both ends
// of a rollback journal, including a journal beside a still empty database.
const storeJournalHeadroom = 1 << 20

// storeJournalBound returns the largest rollback journal accepted beside a
// database of dbBytes: the copy of every original page (12 bytes of record
// header per 4096-byte page, rounded up to 1/64) plus storeJournalHeadroom.
func storeJournalBound(dbBytes int64) int64 {
	if dbBytes <= 0 {
		return storeJournalHeadroom
	}
	return dbBytes + dbBytes/64 + storeJournalHeadroom
}

// Store errors distinguish fail-closed boundaries, missing data and conflicts.
var (
	errStoreUnsupported   = errors.New("SQLite index store is unavailable on this platform (Linux profile only; native verification pending, QA-0106)")
	errStoreMissing       = errors.New("index store missing")
	errStoreBoundary      = errors.New("index store file boundary violation")
	errStoreIncompatible  = errors.New("index store metadata incompatible")
	errStoreCorrupt       = errors.New("index store corrupt")
	errStoreInputChanged  = errors.New("index store inputs changed during publication")
	errStoreNeedsRecovery = errors.New("index store needs writer recovery")
	errStoreDatabaseLink  = errors.New("store database path is a symlink")
)

// storeMode selects read-only or read-write store opening.
type storeMode int

const (
	storeRead storeMode = iota
	storeWrite
)

// storeHandle is an opened SQLite store bound to a validated file boundary.
type storeHandle interface {
	// Conn returns the SQLite connection owned by this handle.
	Conn() *sqlite.Conn

	// Path returns the absolute database path.
	Path() string

	// CheckLimits revalidates the file boundary and combined size limits.
	CheckLimits() error

	// CleanupFailed removes a newly created empty database after failure.
	CleanupFailed() error

	// Close closes the connection and directory handle.
	Close() error
}

// storeSymbol is one declaration stored in the SQLite index.
type storeSymbol struct {
	name, kind, owner, doc string
	start, end             int
}

// storeFile is one indexed file with its freshness and parsed records.
type storeFile struct {
	path, revision, format, pkg, kind, title string
	size, mtime                              int64
	lines                                    int
	partial                                  bool
	symbols                                  []storeSymbol
	sections                                 []snapshotSection
	imports                                  []string
}

// storeMeta describes one confirmed snapshot header.
type storeMeta struct {
	schemaVersion, generation  int64
	policy, root, head, module string
	analyzerVersion, formats   string
	built                      time.Time
}

// storeStamp returns the core transaction stamp of the snapshot.
func (m storeMeta) stamp() snapshotStamp {
	return snapshotStamp{m.generation, m.policy}
}

// storeSnapshot is a fully read or built snapshot.
type storeSnapshot struct {
	meta    storeMeta
	files   []storeFile
	partial []string
	index   *Index
}

// storeStamp returns the core transaction stamp of the snapshot.
func (s *storeSnapshot) stamp() snapshotStamp {
	return s.meta.stamp()
}

// storeErrorCode returns the first SQLite result code in an error chain.
func storeErrorCode(err error) sqlite.ResultCode {
	for err != nil {
		if code := sqlite.ErrCode(err); code != sqlite.ResultOK && code != sqlite.ResultError {
			return code
		}
		err = errors.Unwrap(err)
	}
	return sqlite.ResultOK
}

// storePrimaryCode returns the primary SQLite result code (low byte).
func storePrimaryCode(err error) sqlite.ResultCode {
	return sqlite.ResultCode(int(storeErrorCode(err)) & 0xff)
}

// normalizeStoreErr classifies SQLite corruption errors.
func normalizeStoreErr(err error) error {
	if err == nil {
		return nil
	}
	switch storePrimaryCode(err) {
	case sqlite.ResultCorrupt, sqlite.ResultNotADB:
		return errors.Join(errStoreCorrupt, err)
	case sqlite.ResultCantOpen:
		return errors.Join(errStoreBoundary, err)
	}
	return err
}

// isStoreBusy reports whether err is a SQLite lock conflict.
func isStoreBusy(err error) bool {
	switch storePrimaryCode(err) {
	case sqlite.ResultBusy, sqlite.ResultLocked:
		return true
	}
	return false
}

// workspaceFile is one scanned indexable file and its content digest.
type workspaceFile struct {
	rel      string
	size     int64
	mtime    int64
	revision string
	format   string
	readable bool
	data     []byte
}

// scanWorkspace reads every indexable file once and computes its digest.
func scanWorkspace(ctx context.Context, root string) ([]workspaceFile, error) {
	return scanWorkspaceWith(ctx, root, captureSourceAnalysis())
}

func scanWorkspaceWith(ctx context.Context, root string, a sourceAnalysis) ([]workspaceFile, error) {
	var out []workspaceFile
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
		format := classifySourceWith(name, "", a.classify)
		if format == "" {
			if filepath.Ext(name) != "" {
				return nil
			}
			prefix, err := readPrefix(p, shebangProbeBytes)
			if err != nil || classifyShebang(string(prefix)) == "" {
				return nil
			}
		}
		info, ierr := d.Info()
		if ierr != nil || !info.Mode().IsRegular() {
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		wf := workspaceFile{
			rel: rel, size: info.Size(), mtime: info.ModTime().UnixNano(),
			format: format,
		}
		limit := int64(MaxSourceBytes)
		if isDocFile(name) {
			limit = MaxDocBytes
		}
		data, rerr := readRegularFile(p, limit)
		if rerr != nil {
			switch {
			case errors.Is(rerr, errReadSizeLimit):
				return fileSizeLimitError(rel, wf.format, limit)
			case errors.Is(rerr, errReadNotRegular):
				wf.revision = "not-regular"
			default:
				wf.revision = "unreadable"
			}
		} else {
			sum := sha256.Sum256(data)
			wf.revision = hex.EncodeToString(sum[:])
			wf.data = data
			wf.readable = true
			if wf.format == "" {
				wf.format = classifyShebang(string(data[:min(len(data), 257)]))
			}
		}
		if wf.format == "" {
			return nil
		}
		out = append(out, wf)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, nil
}

// buildStoreFiles turns a scanned workspace into store records, reusing
// unchanged previous records when allowed.
func buildStoreFiles(ctx context.Context, scan []workspaceFile, prev map[string]storeFile, reuse bool) ([]storeFile, error) {
	return buildStoreFilesWith(ctx, scan, prev, reuse, captureSourceAnalysis())
}

func buildStoreFilesWith(ctx context.Context, scan []workspaceFile, prev map[string]storeFile, reuse bool, a sourceAnalysis) ([]storeFile, error) {
	out := make([]storeFile, len(scan))
	build := func(i int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		wf := scan[i]
		if old, ok := prev[wf.rel]; ok && reuse &&
			old.revision == wf.revision && old.size == wf.size && old.mtime == wf.mtime &&
			old.format == wf.format {
			out[i] = old
			return nil
		}
		f, err := buildStoreFile(ctx, wf, a)
		out[i] = f
		return err
	}
	// Keep custom analyzers sequential unless they provide a snapshot, and
	// bound concurrent Lua VMs and their replies for large inputs.
	workers := min(runtime.GOMAXPROCS(0), 2)
	if !a.parallel || workers < 2 || len(scan) < 2 {
		for i := range scan {
			if err := build(i); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	// Stop dispatching on error, retaining path order for results and errors.
	var next atomic.Int64
	var stop atomic.Bool
	type failure struct {
		i   int
		err error
	}
	failures := make([]failure, workers)
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Go(func() {
			for !stop.Load() {
				i := int(next.Add(1) - 1)
				if i >= len(scan) {
					return
				}
				if err := build(i); err != nil {
					failures[worker] = failure{i, err}
					stop.Store(true)
					return
				}
			}
		})
	}
	wg.Wait()
	first := len(scan)
	var err error
	for _, f := range failures {
		if f.err != nil && f.i < first {
			first, err = f.i, f.err
		}
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

func buildStoreFile(ctx context.Context, wf workspaceFile, a sourceAnalysis) (storeFile, error) {
	sf := storeFile{
		path: wf.rel, revision: wf.revision, format: wf.format,
		size: wf.size, mtime: wf.mtime,
	}
	if !wf.readable {
		sf.kind = "skipped"
		return sf, nil
	}
	if bytes.IndexByte(wf.data, 0) >= 0 {
		sf.kind = "binary"
		return sf, nil
	}
	sf.lines = countLines(wf.data)
	switch wf.format {
	case "go":
		sf.kind = "go"
		decls, pkg, imports, partial := parseGoFileStore(wf.rel, wf.data)
		sf.pkg = pkg
		sf.imports = imports
		sf.partial = partial
		sort.SliceStable(decls, func(i, j int) bool {
			if decls[i].Line != decls[j].Line {
				return decls[i].Line < decls[j].Line
			}
			return decls[i].Name < decls[j].Name
		})
		for _, d := range decls {
			bounds := declExtent(d, sf.lines)
			sf.symbols = append(sf.symbols, storeSymbol{
				name: d.Name, kind: d.Kind, owner: d.Recv, doc: d.Doc,
				start: bounds[0], end: bounds[1],
			})
		}
	case "doc":
		sf.kind = "doc"
		doc, sections := parseDocFile(wf.rel, wf.data, sf.lines)
		sf.title = doc.Title
		sort.SliceStable(sections, func(i, j int) bool {
			if sections[i].Start != sections[j].Start {
				return sections[i].Start < sections[j].Start
			}
			return sections[i].Title < sections[j].Title
		})
		for _, s := range sections {
			sf.sections = append(sf.sections, snapshotSection{s.Title, s.Level, s.Start, s.End})
		}
	default:
		if a.analyze == nil {
			return storeFile{}, errors.New("idx: source analyzer is not configured")
		}
		raw, aerr := a.analyze(ctx, wf.format, string(wf.data))
		if aerr != nil {
			if cerr := ctx.Err(); cerr != nil {
				return storeFile{}, cerr
			}
			return storeFile{}, fmt.Errorf("idx: analyze %q (%s): %w", wf.rel, wf.format, aerr)
		}
		reply, derr := decodeAnalysisWithKinds(raw, a.analysisKinds(wf.format), sf.lines, maxAnalysisReplyBytes, maxAnalysisRows)
		if derr != nil {
			return storeFile{}, fmt.Errorf("idx: analyze %q (%s): %w", wf.rel, wf.format, derr)
		}
		sf.kind = wf.format
		sf.partial = reply.partial
		for _, row := range reply.rows {
			sf.symbols = append(sf.symbols, storeSymbol{
				name: row.name, kind: row.kind, owner: row.owner,
				start: row.start, end: row.end,
			})
		}
	}
	return sf, nil
}

// declExtent returns the clamped start and end line of a declaration.
func declExtent(d Decl, lines int) [2]int {
	start := d.Line
	if start < 1 {
		start = 1
	}
	end := declEnd(d)
	if end < start {
		end = start
	}
	if lines > 0 && end > lines {
		end = lines
	}
	if start > end {
		start = end
	}
	return [2]int{start, end}
}

// indexFromStore builds the v2-compatible in-memory projection of a snapshot.
func indexFromStore(root, module, head string, built time.Time, files []storeFile) *Index {
	out := &Index{
		SchemaVersion: SchemaVersion, Module: module, Commit: head, Built: built, Root: root,
	}
	for i := range files {
		f := &files[i]
		if f.kind == "skipped" {
			// Unreadable or over-limit files are not exposed in results,
			// counters or export (REQ-SEC-052); freshness keeps the raw row.
			continue
		}
		var imports []string
		if len(f.imports) > 0 {
			imports = append([]string(nil), f.imports...)
		}
		out.Files = append(out.Files, FileMeta{
			Path: f.path, Size: f.size, ModTime: f.mtime, Kind: f.kind,
			Partial: f.partial, Lines: f.lines, Pkg: f.pkg, Imports: imports,
		})
		for _, s := range f.symbols {
			out.Decls = append(out.Decls, Decl{
				Name: s.name, Kind: s.kind, Recv: s.owner, File: f.path,
				Line: s.start, End: s.end, Doc: s.doc,
			})
		}
		for _, s := range f.sections {
			out.Sections = append(out.Sections, Section{
				Path: f.path, Title: s.title, Level: s.level, Start: s.start, End: s.end,
			})
		}
		if f.kind == "doc" {
			out.Docs = append(out.Docs, Doc{Path: f.path, Lines: f.lines, Title: f.title})
		}
	}
	out.Pkgs = buildPkgs(out.Files, module)
	return out
}

// makeStoreSnapshot assembles a snapshot and its projections.
func makeStoreSnapshot(meta storeMeta, files []storeFile) *storeSnapshot {
	snap := &storeSnapshot{meta: meta, files: files}
	for _, f := range files {
		if f.partial {
			snap.partial = append(snap.partial, f.path)
		}
	}
	snap.index = indexFromStore(meta.root, meta.module, meta.head, meta.built, files)
	return snap
}

// recoverStoreSnapshot opens the authorized writer path to roll back a hot
// journal and returns the last confirmed generation.
func recoverStoreSnapshot(ctx context.Context, root string) (*storeSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h, err := openStoreHandle(root, storeWrite)
	if err != nil {
		return nil, err
	}
	defer func() { _ = h.Close() }()
	conn := h.Conn()
	conn.SetBusyTimeout(storeBusyTimeout)
	if err := snapshotExec(conn, `BEGIN`); err != nil {
		return nil, normalizeStoreErr(err)
	}
	done := false
	defer func() {
		if !done {
			_ = snapshotExec(conn, `ROLLBACK`)
		}
	}()
	if err := storeQuickCheck(conn); err != nil {
		return nil, err
	}
	snap, err := readStoreTx(conn, root)
	if err != nil {
		return nil, err
	}
	done = true
	if err := snapshotExec(conn, `ROLLBACK`); err != nil {
		return nil, normalizeStoreErr(err)
	}
	return snap, nil
}

// storePostPublishCheck verifies that no journal or sidecar remains.
func storePostPublishCheck(cache string) error {
	total, err := storeTotalBytes(cache)
	if err != nil {
		return err
	}
	if total > storeMaxBytes {
		return fmt.Errorf("%w: store size %d exceeds limit %d", errStoreBoundary, total, storeMaxBytes)
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if _, err := os.Lstat(cache + suffix); err == nil {
			return fmt.Errorf("%w: sidecar remains after publication: %s%s", errStoreBoundary, cache, suffix)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// readStoreSnapshot opens the store read-only and reads one transaction.
func readStoreSnapshot(ctx context.Context, root string) (*storeSnapshot, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h, err := openStoreHandle(root, storeRead)
	if err != nil {
		return nil, err
	}
	defer func() { _ = h.Close() }()
	conn := h.Conn()
	conn.SetBusyTimeout(storeBusyTimeout)
	if err := snapshotExec(conn, `BEGIN`); err != nil {
		return nil, normalizeStoreErr(err)
	}
	done := false
	defer func() {
		if !done {
			_ = snapshotExec(conn, `ROLLBACK`)
		}
	}()
	if err := storeQuickCheck(conn); err != nil {
		return nil, err
	}
	snap, err := readStoreTx(conn, root)
	if err != nil {
		return nil, err
	}
	done = true
	if err := snapshotExec(conn, `ROLLBACK`); err != nil {
		return nil, normalizeStoreErr(err)
	}
	return snap, nil
}

// storeQuickCheck verifies SQLite file integrity.
func storeQuickCheck(conn *sqlite.Conn) error {
	var results []string
	err := sqlitex.Execute(conn, `PRAGMA quick_check`, &sqlitex.ExecOptions{
		ResultFunc: func(stmt *sqlite.Stmt) error {
			results = append(results, stmt.ColumnText(0))
			return nil
		},
	})
	if err != nil {
		return normalizeStoreErr(err)
	}
	if len(results) != 1 || results[0] != "ok" {
		return fmt.Errorf("%w: quick_check returned %q", errStoreCorrupt, strings.Join(results, "; "))
	}
	return nil
}

// readStoreTx reads and validates the snapshot in the current transaction.
func readStoreTx(conn *sqlite.Conn, root string) (*storeSnapshot, error) {
	meta := storeMeta{schemaVersion: snapshotSchemaVersion}
	foundMeta := false
	if err := sqlitex.Execute(conn, `SELECT schema_version, generation, policy, root, head, module, built_ns, analyzer_version, formats FROM meta WHERE id = 1`,
		&sqlitex.ExecOptions{ResultFunc: func(stmt *sqlite.Stmt) error {
			if foundMeta {
				return errStoreIncompatible
			}
			foundMeta = true
			meta.schemaVersion = stmt.ColumnInt64(0)
			meta.generation = stmt.ColumnInt64(1)
			meta.policy = stmt.ColumnText(2)
			meta.root = stmt.ColumnText(3)
			meta.head = stmt.ColumnText(4)
			meta.module = stmt.ColumnText(5)
			meta.built = time.Unix(0, stmt.ColumnInt64(6)).UTC()
			meta.analyzerVersion = stmt.ColumnText(7)
			meta.formats = stmt.ColumnText(8)
			return nil
		}}); err != nil {
		if storePrimaryCode(err) == sqlite.ResultError && strings.Contains(err.Error(), "no such table") {
			return nil, fmt.Errorf("%w: snapshot schema not initialized", errStoreIncompatible)
		}
		return nil, normalizeStoreErr(err)
	}
	if !foundMeta {
		return nil, fmt.Errorf("%w: missing snapshot metadata", errStoreIncompatible)
	}
	if meta.schemaVersion != snapshotSchemaVersion {
		return nil, fmt.Errorf("%w: schema_version %d", errStoreIncompatible, meta.schemaVersion)
	}
	a := captureSourceAnalysis()
	if meta.policy != storePolicyVersion || meta.analyzerVersion != a.version || meta.formats != a.formats {
		return nil, fmt.Errorf("%w: policy, analyzer or format set changed", errStoreIncompatible)
	}
	if meta.root == "" || meta.root != root {
		return nil, fmt.Errorf("%w: root mismatch", errStoreIncompatible)
	}
	if meta.generation < 1 {
		return nil, fmt.Errorf("%w: snapshot not published", errStoreIncompatible)
	}
	files := make([]storeFile, 0)
	indexByPath := make(map[string]int)
	if err := sqlitex.Execute(conn, `SELECT path, revision, format, package, lines, partial, kind, title, size, mtime_ns FROM files ORDER BY path`,
		&sqlitex.ExecOptions{ResultFunc: func(stmt *sqlite.Stmt) error {
			f := storeFile{
				path: stmt.ColumnText(0), revision: stmt.ColumnText(1), format: stmt.ColumnText(2),
				pkg: stmt.ColumnText(3), lines: stmt.ColumnInt(4), partial: stmt.ColumnInt(5) != 0,
				kind: stmt.ColumnText(6), title: stmt.ColumnText(7),
				size: stmt.ColumnInt64(8), mtime: stmt.ColumnInt64(9),
			}
			if f.path == "" || f.revision == "" || f.format == "" || f.lines < 0 || (f.partial && stmt.ColumnInt(5) != 1) {
				return errStoreCorrupt
			}
			indexByPath[f.path] = len(files)
			files = append(files, f)
			return nil
		}}); err != nil {
		return nil, normalizeStoreErr(err)
	}
	if err := sqlitex.Execute(conn, `SELECT path, name, kind, owner, start_line, end_line, doc FROM symbols ORDER BY path, ordinal`,
		&sqlitex.ExecOptions{ResultFunc: func(stmt *sqlite.Stmt) error {
			idx, ok := indexByPath[stmt.ColumnText(0)]
			if !ok {
				return errStoreCorrupt
			}
			sym := storeSymbol{
				name: stmt.ColumnText(1), kind: stmt.ColumnText(2), owner: stmt.ColumnText(3),
				start: stmt.ColumnInt(4), end: stmt.ColumnInt(5), doc: stmt.ColumnText(6),
			}
			f := &files[idx]
			if sym.start < 1 || sym.end < sym.start || (f.lines > 0 && sym.end > f.lines) {
				return errStoreCorrupt
			}
			f.symbols = append(f.symbols, sym)
			return nil
		}}); err != nil {
		return nil, normalizeStoreErr(err)
	}
	if err := sqlitex.Execute(conn, `SELECT path, ordinal, title, level, start_line, end_line FROM sections ORDER BY path, ordinal`,
		&sqlitex.ExecOptions{ResultFunc: func(stmt *sqlite.Stmt) error {
			idx, ok := indexByPath[stmt.ColumnText(0)]
			if !ok {
				return errStoreCorrupt
			}
			sec := snapshotSection{
				title: stmt.ColumnText(2), level: stmt.ColumnInt(3),
				start: stmt.ColumnInt(4), end: stmt.ColumnInt(5),
			}
			f := &files[idx]
			if sec.start < 1 || sec.end < sec.start || (f.lines > 0 && sec.end > f.lines) {
				return errStoreCorrupt
			}
			f.sections = append(f.sections, sec)
			return nil
		}}); err != nil {
		return nil, normalizeStoreErr(err)
	}
	if err := sqlitex.Execute(conn, `SELECT path, name FROM imports ORDER BY path, ordinal`,
		&sqlitex.ExecOptions{ResultFunc: func(stmt *sqlite.Stmt) error {
			idx, ok := indexByPath[stmt.ColumnText(0)]
			if !ok {
				return errStoreCorrupt
			}
			files[idx].imports = append(files[idx].imports, stmt.ColumnText(1))
			return nil
		}}); err != nil {
		return nil, normalizeStoreErr(err)
	}
	return makeStoreSnapshot(meta, files), nil
}

// storeMetaCurrent returns the metadata fields for a new snapshot.
func storeMetaCurrent(root, head, module string, built time.Time, a sourceAnalysis) storeMeta {
	return storeMeta{
		schemaVersion: snapshotSchemaVersion, policy: storePolicyVersion,
		root: root, head: head, module: module, built: built,
		analyzerVersion: a.version, formats: a.formats,
	}
}

// verifyFreshness compares a snapshot with workspace contents and metadata.
func verifyFreshness(ctx context.Context, root string, snap *storeSnapshot) (bool, string, error) {
	if snap == nil || snap.meta.root != root || snap.meta.schemaVersion != snapshotSchemaVersion {
		return false, "root or schema changed", nil
	}
	a := captureSourceAnalysis()
	if snap.meta.policy != storePolicyVersion || snap.meta.analyzerVersion != a.version || snap.meta.formats != a.formats {
		return false, "policy or analyzer version changed", nil
	}
	if snap.meta.generation < 1 {
		return false, "snapshot not published", nil
	}
	if err := ctx.Err(); err != nil {
		return false, "", err
	}
	if head := gitCommitContext(ctx, root); head != snap.meta.head {
		return false, "git HEAD changed", nil
	}
	if err := ctx.Err(); err != nil {
		return false, "", err
	}
	if module := readModule(root); module != snap.meta.module {
		return false, "module changed", nil
	}
	scan, err := scanWorkspaceWith(ctx, root, a)
	if err != nil {
		return false, "", err
	}
	if len(scan) != len(snap.files) {
		return false, "file set changed", nil
	}
	for i, wf := range scan {
		f := &snap.files[i]
		if wf.rel != f.path || wf.size != f.size || wf.mtime != f.mtime ||
			wf.revision != f.revision || wf.format != f.format {
			return false, "file content changed: " + wf.rel, nil
		}
	}
	if !a.current() {
		return false, "policy or analyzer version changed", nil
	}
	return true, "", nil
}

// sameStoreFile reports whether two records are identical.
func sameStoreFile(a, b storeFile) bool {
	if a.path != b.path || a.revision != b.revision || a.format != b.format ||
		a.pkg != b.pkg || a.kind != b.kind || a.title != b.title ||
		a.size != b.size || a.mtime != b.mtime || a.lines != b.lines || a.partial != b.partial {
		return false
	}
	if len(a.symbols) != len(b.symbols) || len(a.sections) != len(b.sections) ||
		len(a.imports) != len(b.imports) {
		return false
	}
	for i := range a.symbols {
		if a.symbols[i] != b.symbols[i] {
			return false
		}
	}
	if !slices.Equal(a.sections, b.sections) {
		return false
	}
	return slices.Equal(a.imports, b.imports)
}

// validateStoreFiles validates paths, unique names and record ranges.
func validateStoreFiles(removed []string, changed []storeFile) error {
	seen := make(map[string]struct{}, len(removed)+len(changed))
	unique := func(path string) bool {
		if _, dup := seen[path]; dup || path == "." || !fsValidPath(path) || strings.ContainsRune(path, 0) {
			return false
		}
		seen[path] = struct{}{}
		return true
	}
	for _, path := range removed {
		if !unique(path) {
			return errSnapshotDelta
		}
	}
	for _, f := range changed {
		if !unique(f.path) || f.revision == "" || f.format == "" || f.lines < 0 {
			return errSnapshotDelta
		}
		for _, s := range f.symbols {
			if s.name == "" || s.kind == "" || s.start < 1 || s.end < s.start || (f.lines > 0 && s.end > f.lines) {
				return errSnapshotDelta
			}
		}
		for _, s := range f.sections {
			if s.title == "" || s.start < 1 || s.end < s.start || (f.lines > 0 && s.end > f.lines) {
				return errSnapshotDelta
			}
		}
		for _, imp := range f.imports {
			if imp == "" {
				return errSnapshotDelta
			}
		}
	}
	return nil
}

// fsValidPath reports whether a slash-separated relative path is valid.
func fsValidPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// writeStoreFile replaces one file and all child records in the transaction.
func writeStoreFile(conn *sqlite.Conn, f storeFile) error {
	if err := snapshotExec(conn, `DELETE FROM files WHERE path = ?`, f.path); err != nil {
		return err
	}
	if err := snapshotExec(conn, `INSERT INTO files(path, revision, format, package, lines, partial, kind, title, size, mtime_ns) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.path, f.revision, f.format, f.pkg, f.lines, f.partial, f.kind, f.title, f.size, f.mtime); err != nil {
		return err
	}
	for ordinal, sym := range f.symbols {
		if err := snapshotExec(conn, `INSERT INTO symbols(path, ordinal, name, kind, owner, start_line, end_line, doc) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			f.path, ordinal, sym.name, sym.kind, sym.owner, sym.start, sym.end, sym.doc); err != nil {
			return err
		}
	}
	for ordinal, sec := range f.sections {
		if err := snapshotExec(conn, `INSERT INTO sections(path, ordinal, title, level, start_line, end_line) VALUES (?, ?, ?, ?, ?, ?)`,
			f.path, ordinal, sec.title, sec.level, sec.start, sec.end); err != nil {
			return err
		}
	}
	for ordinal, imp := range f.imports {
		if err := snapshotExec(conn, `INSERT INTO imports(path, ordinal, name) VALUES (?, ?, ?)`, f.path, ordinal, imp); err != nil {
			return err
		}
	}
	return nil
}

// makePublishVerify rechecks inputs, limits and cancellation before COMMIT.
func makePublishVerify(ctx context.Context, h storeHandle, meta storeMeta, files []storeFile, a sourceAnalysis) func() error {
	return func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := h.CheckLimits(); err != nil {
			return err
		}
		scan, err := scanWorkspaceWith(ctx, meta.root, a)
		if err != nil {
			return err
		}
		if len(scan) != len(files) {
			return errStoreInputChanged
		}
		for i, wf := range scan {
			f := &files[i]
			if wf.rel != f.path || wf.size != f.size || wf.mtime != f.mtime ||
				wf.revision != f.revision || wf.format != f.format {
				return errStoreInputChanged
			}
		}
		if gitCommitContext(ctx, meta.root) != meta.head || readModule(meta.root) != meta.module {
			return errStoreInputChanged
		}
		if !a.current() {
			return errStoreInputChanged
		}
		return ctx.Err()
	}
}

// publishStoreDelta publishes changed and removed files on an existing snapshot.
func publishStoreDelta(ctx context.Context, h storeHandle, base snapshotStamp, meta storeMeta,
	removed []string, changed []storeFile, verify func() error,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if verify == nil {
		return errSnapshotDelta
	}
	if err := validateStoreFiles(removed, changed); err != nil {
		return err
	}
	conn := h.Conn()
	oldInterrupt := conn.SetInterrupt(ctx.Done())
	defer conn.SetInterrupt(oldInterrupt)
	return snapshotWrite(conn, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := matchSnapshot(conn, base); err != nil {
			return err
		}
		for _, path := range removed {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := snapshotExec(conn, `DELETE FROM files WHERE path = ?`, path); err != nil {
				return fmt.Errorf("delete snapshot file: %w", err)
			}
		}
		for _, f := range changed {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := writeStoreFile(conn, f); err != nil {
				return fmt.Errorf("replace snapshot file: %w", err)
			}
		}
		if err := snapshotExec(conn, `UPDATE meta SET generation = ?, policy = ?, root = ?, head = ?, module = ?, built_ns = ?, analyzer_version = ?, formats = ? WHERE id = 1 AND generation = ? AND policy = ?`,
			meta.generation, meta.policy, meta.root, meta.head, meta.module, meta.built.UnixNano(),
			meta.analyzerVersion, meta.formats, base.generation, base.policy); err != nil {
			return normalizeStoreErr(err)
		}
		if conn.Changes() != 1 {
			return errSnapshotStale
		}
		if err := verify(); err != nil {
			return err
		}
		return ctx.Err()
	})
}

// publishStoreReset drops and recreates the schema, then publishes one snapshot.
func publishStoreReset(ctx context.Context, h storeHandle, meta storeMeta, files []storeFile, verify func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if verify == nil {
		return errSnapshotDelta
	}
	if err := validateStoreFiles(nil, files); err != nil {
		return err
	}
	if meta.generation != 1 {
		return errSnapshotDelta
	}
	conn := h.Conn()
	oldInterrupt := conn.SetInterrupt(ctx.Done())
	defer conn.SetInterrupt(oldInterrupt)
	return snapshotWrite(conn, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, table := range []string{"imports", "sections", "symbols", "files", "meta"} {
			if err := snapshotExec(conn, `DROP TABLE IF EXISTS `+table); err != nil {
				return normalizeStoreErr(err)
			}
		}
		for _, ddl := range snapshotDDL {
			if err := snapshotExec(conn, ddl); err != nil {
				return normalizeStoreErr(err)
			}
		}
		if err := snapshotExec(conn, `INSERT INTO meta(id, schema_version, generation, policy, root, head, module, built_ns, analyzer_version, formats) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			meta.schemaVersion, meta.generation, meta.policy, meta.root, meta.head, meta.module,
			meta.built.UnixNano(), meta.analyzerVersion, meta.formats); err != nil {
			return normalizeStoreErr(err)
		}
		for _, f := range files {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := writeStoreFile(conn, f); err != nil {
				return fmt.Errorf("insert snapshot file: %w", err)
			}
		}
		if err := verify(); err != nil {
			return err
		}
		return ctx.Err()
	})
}

// syncStore ensures a fresh snapshot, rebuilding incrementally then fully as needed.
func syncStore(ctx context.Context, root string, full bool) (*storeSnapshot, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 0; attempt < storeSyncAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		existing, rerr := readStoreSnapshot(ctx, root)
		if rerr != nil {
			if isStoreBusy(rerr) {
				lastErr = rerr
				time.Sleep(20 * time.Millisecond)
				continue
			}
			if errors.Is(rerr, errStoreNeedsRecovery) {
				rec, recErr := recoverStoreSnapshot(ctx, root)
				if recErr != nil {
					if errors.Is(recErr, errStoreIncompatible) {
						existing = nil
						rerr = nil
					} else {
						return nil, recErr
					}
				} else {
					existing = rec
					rerr = nil
				}
			}
			if rerr != nil {
				// Missing, incompatible or a replaceable database symlink rebuilds.
				if !errors.Is(rerr, errStoreMissing) && !errors.Is(rerr, errStoreIncompatible) &&
					!errors.Is(rerr, errStoreDatabaseLink) {
					return nil, rerr
				}
				existing = nil
			}
		}
		if existing != nil && !full {
			fresh, _, ferr := verifyFreshness(ctx, root, existing)
			if ferr != nil {
				return nil, ferr
			}
			if fresh {
				return existing, nil
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		a := captureSourceAnalysis()
		if existing != nil && (existing.meta.analyzerVersion != a.version || existing.meta.formats != a.formats) {
			existing = nil
		}
		scan, err := scanWorkspaceWith(ctx, root, a)
		if err != nil {
			return nil, err
		}
		prev := map[string]storeFile{}
		reuse := existing != nil && !full
		if existing != nil {
			for _, f := range existing.files {
				prev[f.path] = f
			}
		}
		files, err := buildStoreFilesWith(ctx, scan, prev, reuse, a)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		head := gitCommitContext(ctx, root)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		module := readModule(root)
		meta := storeMetaCurrent(root, head, module, time.Now().UTC(), a)
		reset := existing == nil
		var removed []string
		var changed []storeFile
		baseGen := int64(0)
		if existing != nil {
			baseGen = existing.meta.generation
			oldPaths := make(map[string]storeFile, len(existing.files))
			for _, f := range existing.files {
				oldPaths[f.path] = f
			}
			newPaths := make(map[string]struct{}, len(files))
			for _, f := range files {
				newPaths[f.path] = struct{}{}
			}
			for _, old := range existing.files {
				if _, ok := newPaths[old.path]; !ok {
					removed = append(removed, old.path)
				}
			}
			for _, f := range files {
				old, ok := oldPaths[f.path]
				if full || !ok || !sameStoreFile(old, f) {
					changed = append(changed, f)
				}
			}
			meta.generation = baseGen + 1
		} else {
			changed = files
			meta.generation = 1
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		h, err := openStoreHandle(root, storeWrite)
		if err != nil {
			if errors.Is(err, errStoreBoundary) || errors.Is(err, errStoreUnsupported) ||
				errors.Is(err, errStoreCorrupt) {
				return nil, err
			}
			lastErr = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
		verify := makePublishVerify(ctx, h, meta, files, a)
		if reset {
			err = publishStoreReset(ctx, h, meta, files, verify)
		} else {
			err = publishStoreDelta(ctx, h, existing.stamp(), meta, removed, changed, verify)
		}
		if err != nil {
			_ = h.CleanupFailed()
		}
		if storePrimaryCode(err) == sqlite.ResultFull {
			err = fmt.Errorf("idx: store %q ran out of space or reached its size limit (%d bytes including sidecars): %w",
				filepath.Base(h.Path()), storeMaxBytes, err)
		}
		closeErr := h.Close()
		if err == nil {
			err = closeErr
		}
		if err == nil {
			if cache, cerr := CachePath(root); cerr == nil {
				err = storePostPublishCheck(cache)
			}
		}
		if err == nil {
			return makeStoreSnapshot(meta, files), nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// A failed COMMIT may have an uncertain outcome; verify the confirmed stamp.
		if recon, rerr2 := readStoreSnapshot(ctx, root); rerr2 == nil {
			if (reset && recon.meta.generation == 1) || (!reset && recon.meta.generation > baseGen) {
				if fresh, _, ferr := verifyFreshness(ctx, root, recon); ferr == nil && fresh {
					return recon, nil
				}
			}
		}
		lastErr = err
		switch {
		case errors.Is(err, errStoreInputChanged), errors.Is(err, errSnapshotStale), isStoreBusy(err):
			time.Sleep(10 * time.Millisecond)
			continue
		default:
			return nil, err
		}
	}
	return nil, fmt.Errorf("index store update failed after %d attempts: %w", storeSyncAttempts, lastErr)
}

// storeBuildIndex forces a full rebuild into the SQLite store.
func storeBuildIndex(root string) (*Index, error) {
	abs, err := canonicalRoot(root)
	if err != nil {
		return nil, err
	}
	snap, err := syncStore(context.Background(), abs, true)
	if err != nil {
		return nil, err
	}
	return snap.index, nil
}

// storeLoadIndex reads the stored snapshot without refreshing it.
func storeLoadIndex(root string) (*Index, error) {
	abs, err := canonicalRoot(root)
	if err != nil {
		return nil, err
	}
	snap, err := readStoreSnapshot(context.Background(), abs)
	if err != nil {
		return nil, err
	}
	return snap.index, nil
}

// storeLoadFreshIndex returns a fresh snapshot, refreshing automatically.
func storeLoadFreshIndex(ctx context.Context, root string) (*storeSnapshot, error) {
	abs, err := canonicalRoot(root)
	if err != nil {
		return nil, err
	}
	return syncStore(ctx, abs, false)
}

// storeCheck reports whether the SQLite snapshot is fresh without writing.
func storeCheck(root string) (bool, string, error) {
	abs, err := canonicalRoot(root)
	if err != nil {
		return false, "", err
	}
	cache, err := CachePath(abs)
	if err != nil {
		return false, "", err
	}
	snap, rerr := readStoreSnapshot(context.Background(), abs)
	if rerr != nil {
		switch {
		case errors.Is(rerr, errStoreMissing):
			return false, fmt.Sprintf("index missing: %s (run: we idx build)", cache), nil
		case errors.Is(rerr, errStoreIncompatible), errors.Is(rerr, errStoreCorrupt),
			errors.Is(rerr, errStoreNeedsRecovery):
			return false, fmt.Sprintf("index invalid: %v (run: we idx build)", rerr), nil
		default:
			return false, "", rerr
		}
	}
	fresh, reason, ferr := verifyFreshness(context.Background(), abs, snap)
	if ferr != nil {
		return false, "", ferr
	}
	if !fresh {
		return false, fmt.Sprintf("index stale: %s (run: we idx build)", reason), nil
	}
	return true, fmt.Sprintf("index ok (%d files, %d decls, %d docs)",
		len(snap.index.Files), len(snap.index.Decls), len(snap.index.Docs)), nil
}

// storeInspect returns the store status without building.
func storeInspect(root string) Status {
	abs, err := canonicalRoot(root)
	if err != nil {
		return Status{State: "error"}
	}
	st := Status{Root: abs}
	cache, err := CachePath(abs)
	if err != nil {
		st.State = "error"
		return st
	}
	st.Cache = cache
	if total, terr := storeTotalBytes(cache); terr == nil {
		st.CacheBytes = total
	}
	snap, rerr := readStoreSnapshot(context.Background(), abs)
	if rerr != nil {
		if errors.Is(rerr, errStoreMissing) {
			st.State = "missing"
		} else {
			st.State = "error"
		}
		return st
	}
	st.SchemaVersion = SchemaVersion
	st.StorageSchema = int(snap.meta.schemaVersion)
	st.Module = snap.index.Module
	st.Commit = snap.index.Commit
	st.Built = snap.index.Built
	st.Files = len(snap.index.Files)
	st.Decls = len(snap.index.Decls)
	st.Sections = len(snap.index.Sections)
	st.Docs = len(snap.index.Docs)
	st.Packages = len(snap.index.Pkgs)
	if fresh, _, ferr := verifyFreshness(context.Background(), abs, snap); ferr != nil || !fresh {
		st.State = "stale"
	} else {
		st.State = "fresh"
	}
	return st
}

// storeTotalBytes sums the database and known sidecar sizes.
func storeTotalBytes(cache string) (int64, error) {
	var total int64
	for _, name := range []string{cache, cache + "-journal", cache + "-wal", cache + "-shm"} {
		info, err := os.Lstat(name)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return 0, err
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total, nil
}

// partialError builds the diagnosable refusal for structural partial-data reads.
func partialError(action string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	return fmt.Errorf("%w: idx %s: incomplete analysis (partial); fix the input or rebuild with we idx build",
		ErrPartial, action)
}

// EOF: "store.go"
