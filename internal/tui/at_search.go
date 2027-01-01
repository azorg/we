// File: "at_search.go"

package tui

import (
	"context"
	"github.com/azorg/we/internal/cliui"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// atMaxResults bounds the live @ file completion suggestions.
	atMaxResults = 20

	// atMaxWalkEntries bounds one recursive @ completion scan.
	atMaxWalkEntries = 20000

	// atMaxCandidates bounds candidate slices kept during one scan.
	atMaxCandidates = 4000
)

// atCache stores the newest @ file completion result so recursive scanning
// stays asynchronous and cancellable in raw mode while remaining synchronous
// for line mode and explicit Tab cycles.
type atCache struct {
	seq    int64
	cancel context.CancelFunc
	key    string
	items  []completionItem
	ready  bool
	notify bool
}

type atEntry struct {
	rel   string
	isDir bool
	depth int
}

type ignoreRule struct {
	base     string
	pattern  string
	negate   bool
	dirOnly  bool
	anchored bool
}

// atCompletions returns @ path completion items. In raw TUI mode the
// recursive scan runs asynchronously (nil is returned until it finishes and
// the main loop is notified); line mode and Tab force a sync scan.
func (s *session) atCompletions(prefix string, quoted bool, force bool) []completionItem {
	if force || !s.rawMode {
		return s.atCompletionsSync(prefix, quoted)
	}
	key := prefix + "\x00" + s.atWorkDir() + "\x00" + boolMark(quoted)
	s.atMu.Lock()
	c := s.atCache
	if c == nil {
		c = &atCache{}
		s.atCache = c
	}
	if c.key == key {
		if c.ready {
			items := c.items
			s.atMu.Unlock()
			return items
		}
		s.atMu.Unlock()
		return nil
	}
	if c.cancel != nil {
		c.cancel()
	}
	c.seq++
	seq := c.seq
	c.key = key
	c.ready = false
	c.items = nil
	c.notify = false
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	workDir := s.atWorkDir()
	s.atMu.Unlock()
	go func() {
		defer guardPanic()
		items := computeAtCompletions(ctx, workDir, prefix, quoted)
		s.atMu.Lock()
		if c.seq == seq && c.key == key {
			c.items = items
			c.ready = true
			c.notify = true
			c.cancel = nil
		}
		s.atMu.Unlock()
	}()
	return nil
}

// atCompletionsSync computes @ path completions in the caller goroutine and
// primes the cache so a subsequent async lookup returns the same result.
func (s *session) atCompletionsSync(prefix string, quoted bool) []completionItem {
	key := prefix + "\x00" + s.atWorkDir() + "\x00" + boolMark(quoted)
	s.atMu.Lock()
	c := s.atCache
	if c == nil {
		c = &atCache{}
		s.atCache = c
	}
	if c.key == key && c.ready {
		items := c.items
		s.atMu.Unlock()
		return items
	}
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.seq++
	seq := c.seq
	c.key = key
	c.ready = false
	c.items = nil
	c.notify = false
	workDir := s.atWorkDir()
	s.atMu.Unlock()
	items := computeAtCompletions(context.Background(), workDir, prefix, quoted)
	s.atMu.Lock()
	if c.seq == seq {
		c.items = items
		c.ready = true
		c.cancel = nil
	}
	s.atMu.Unlock()
	return items
}

// atCancelPending cancels an in-flight @ scan when the cursor leaves the @
// token context.
func (s *session) atCancelPending() {
	s.atMu.Lock()
	if c := s.atCache; c != nil && c.cancel != nil {
		c.cancel()
		c.cancel = nil
		c.seq++
		c.key = ""
		c.ready = false
		c.items = nil
		c.notify = false
	}
	s.atMu.Unlock()
}

// atNotifyPending reports whether a background @ scan finished since the last
// check so the raw TUI loop can request a redraw.
func (s *session) atNotifyPending() bool {
	s.atMu.Lock()
	defer s.atMu.Unlock()
	if c := s.atCache; c != nil && c.notify {
		c.notify = false
		return true
	}
	return false
}

func boolMark(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func (s *session) atWorkDir() string {
	if s.opts.WorkDir != "" {
		return s.opts.WorkDir
	}
	return "."
}

// atSearchRoot resolves an @ completion prefix into the directory to scan,
// the display prefix to keep in completed values and the fuzzy query.
func atSearchRoot(prefix, workDir string) (root, displayBase, query string) {
	if prefix == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home, "~/", ""
		}
		return workDir, "", prefix
	}
	if idx := strings.LastIndex(prefix, "/"); idx >= 0 {
		displayBase = prefix[:idx+1]
		query = prefix[idx+1:]
		dirRaw := strings.TrimSuffix(displayBase, "/")
		if displayBase == "/" {
			return "/", displayBase, query
		}
		return resolveAtPath(dirRaw, workDir), displayBase, query
	}
	return workDir, "", prefix
}

// computeAtCompletions recursively scans the @ completion root with bounded
// work, pi-style ranking and documented fallbacks.
func computeAtCompletions(ctx context.Context, workDir, prefix string, quoted bool) []completionItem {
	root, displayBase, query := atSearchRoot(prefix, workDir)
	entries, ok := walkAtEntries(ctx, root)
	if !ok {
		entries = readAtDirEntries(root)
	}
	if len(entries) == 0 {
		return nil
	}
	lowQuery := strings.ToLower(query)
	type scored struct {
		entry       atEntry
		score       int
		prefixMatch bool
	}
	cands := make([]scored, 0, len(entries))
	for _, e := range entries {
		if ctx.Err() != nil {
			return nil
		}
		score := 0
		if query != "" {
			score = scoreAtEntry(e, lowQuery)
			if score == 0 {
				continue
			}
		}
		prefixMatch := lowQuery == "" || strings.HasPrefix(strings.ToLower(pathpkg.Base(e.rel)), lowQuery)
		cands = append(cands, scored{entry: e, score: score, prefixMatch: prefixMatch})
	}
	if len(cands) == 0 {
		return nil
	}
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if query != "" && a.score != b.score {
			return a.score > b.score
		}
		if a.entry.depth != b.entry.depth {
			return a.entry.depth < b.entry.depth
		}
		if query != "" && len(a.entry.rel) != len(b.entry.rel) {
			return len(a.entry.rel) < len(b.entry.rel)
		}
		return a.entry.rel < b.entry.rel
	})
	anyPrefixMatch := false
	for _, c := range cands {
		if c.prefixMatch {
			anyPrefixMatch = true
			break
		}
	}
	items := make([]completionItem, 0, min(len(cands), atMaxResults))
	// Ranking limits the menu, not the set of branches used by Tab. Tab uses
	// basename-prefix matches as continuations when any exist, so substring
	// and fuzzy matches stay in the menu without blocking the common prefix.
	// Direct child directories of the typed directory take priority so path
	// completion matches /cd semantics (a nested or sibling file name must not
	// block completing the directory segment).
	var common string
	participating := 0
	prefixCount := 0
	var firstBase string
	var commonFold []rune
	var singleValue string
	directDirCount := 0
	var directDirValue, directDirBase string
	var directDirCommon []rune
	for _, c := range cands {
		display := displayBase + c.entry.rel
		if c.entry.isDir {
			display += "/"
		}
		value := "@" + display
		needsQuotes := quoted || strings.ContainsAny(display, " \t")
		base := pathpkg.Base(c.entry.rel)
		label := "@" + base
		if c.entry.isDir {
			label += "/"
		}
		if needsQuotes {
			value = `@"` + display + `"`
			label = value
		}
		if anyPrefixMatch {
			if c.prefixMatch {
				prefixCount++
				singleValue = value
				lower := []rune(strings.ToLower(base))
				if prefixCount == 1 {
					firstBase = base
					commonFold = append([]rune(nil), lower...)
				} else {
					n := min(len(commonFold), len(lower))
					i := 0
					for i < n && commonFold[i] == lower[i] {
						i++
					}
					commonFold = commonFold[:i]
				}
				if query != "" && c.entry.isDir && c.entry.depth == 1 {
					directDirCount++
					directDirValue = value
					if directDirCount == 1 {
						directDirBase = base
						directDirCommon = append([]rune(nil), lower...)
					} else {
						n := min(len(directDirCommon), len(lower))
						i := 0
						for i < n && directDirCommon[i] == lower[i] {
							i++
						}
						directDirCommon = directDirCommon[:i]
					}
				}
			}
		} else {
			participating++
			if participating == 1 {
				common = value
			} else {
				common = cliui.CommonCandidates("", []string{common, value})
			}
		}
		if len(items) < atMaxResults {
			items = append(items, completionItem{Value: value, Label: label, Desc: display})
		}
	}
	if anyPrefixMatch {
		original := "@" + prefix
		if quoted {
			original = `@"` + prefix
		}
		items[0].tabToken = original
		if directDirCount == 1 {
			items[0].tabToken = directDirValue
		} else if directDirCount > 1 {
			firstRunes := []rune(directDirBase)
			n := min(len(directDirCommon), len(firstRunes))
			commonName := string(firstRunes[:n])
			if n > len([]rune(query)) {
				display := displayBase + commonName
				if quoted || strings.ContainsAny(display, " \t") {
					items[0].tabToken = `@"` + display
				} else {
					items[0].tabToken = "@" + display
				}
			}
		} else if prefixCount == 1 {
			items[0].tabToken = singleValue
		} else {
			firstRunes := []rune(firstBase)
			n := min(len(commonFold), len(firstRunes))
			commonName := string(firstRunes[:n])
			if n > len([]rune(query)) {
				display := displayBase + commonName
				if quoted || strings.ContainsAny(display, " \t") {
					items[0].tabToken = `@"` + display
				} else {
					items[0].tabToken = "@" + display
				}
			}
		}
	} else if participating > atMaxResults {
		items[0].allPrefix = common
	}
	return items
}

// scoreAtEntry ranks one candidate like pi: exact basename, basename prefix,
// basename substring, full path substring, then fuzzy subsequence; directories
// get a bonus.
func scoreAtEntry(e atEntry, lowQuery string) int {
	name := strings.ToLower(pathpkg.Base(e.rel))
	full := strings.ToLower(e.rel)
	score := 0
	switch {
	case name == lowQuery:
		score = 100
	case strings.HasPrefix(name, lowQuery):
		score = 80
	case strings.Contains(name, lowQuery):
		score = 50
	case strings.Contains(full, lowQuery):
		score = 30
	default:
		if _, ok := fuzzyMatchRank(e.rel, lowQuery); ok {
			score = 20
		}
	}
	if score > 0 && e.isDir {
		score += 10
	}
	return score
}

// walkAtEntries walks root recursively (hidden files included, .git skipped,
// .gitignore rules applied, bounded by atMaxWalkEntries and ctx cancellation).
// ok is false when the root itself cannot be walked so callers can fall back.
func walkAtEntries(ctx context.Context, root string) ([]atEntry, bool) {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, false
	}
	var rules []ignoreRule
	// WalkDir reads the root itself with Lstat, so a root that is a symlink to
	// a directory would be reported as a non-directory and never listed (the
	// documented ~/ paths are commonly symlinked). Walk the resolved path and
	// keep the caller's display prefix; the walk still does not follow
	// symlinked subdirectories, matching the /cd completion.
	walkRoot := root
	if resolved, rerr := filepath.EvalSymlinks(root); rerr == nil && resolved != "" {
		walkRoot = resolved
	}
	entries := make([]atEntry, 0, 64)
	visited := 0
	rootOK := true
	var directDirs []string
	listingRoot := true
	walk := func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		if err != nil {
			if path == walkRoot {
				rootOK = false
				return err
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(walkRoot, path)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			loadIgnoreFile(path, "", &rules)
			return nil
		}
		base := pathpkg.Base(rel)
		isDir := d.IsDir()
		if isDir && base == ".git" {
			return fs.SkipDir
		}
		if isIgnored(rules, rel, isDir) {
			if isDir {
				return fs.SkipDir
			}
			return nil
		}
		if isDir {
			if listingRoot {
				directDirs = append(directDirs, path)
			} else {
				loadIgnoreFile(path, rel, &rules)
			}
		}
		if len(entries) < atMaxCandidates {
			entries = append(entries, atEntry{rel: rel, isDir: isDir, depth: strings.Count(rel, "/") + 1})
		}
		visited++
		if visited >= atMaxWalkEntries || len(entries) >= atMaxCandidates {
			return fs.SkipAll
		}
		if listingRoot && isDir {
			return fs.SkipDir
		}
		return nil
	}
	// Spend the scan budget on the requested directory before its subtrees.
	walkErr := filepath.WalkDir(walkRoot, walk)
	listingRoot = false
	for _, dir := range directDirs {
		if ctx.Err() != nil || visited >= atMaxWalkEntries || len(entries) >= atMaxCandidates {
			break
		}
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if path == dir {
				if err != nil || ctx.Err() != nil || !d.IsDir() {
					return fs.SkipAll
				}
				// The directory itself was already counted in the first pass.
				rel, err := filepath.Rel(walkRoot, path)
				if err != nil {
					return fs.SkipAll
				}
				loadIgnoreFile(path, filepath.ToSlash(rel), &rules)
				return nil
			}
			return walk(path, d, err)
		})
	}
	if !rootOK {
		return nil, false
	}
	if walkErr != nil && len(entries) == 0 {
		return nil, false
	}
	return entries, true
}

// readAtDirEntries is the fallback when the recursive walk is unavailable:
// it lists only the direct entries of root.
func readAtDirEntries(root string) []atEntry {
	dirEntries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := make([]atEntry, 0, len(dirEntries))
	for _, e := range dirEntries {
		if e.Name() == ".git" {
			continue
		}
		out = append(out, atEntry{rel: e.Name(), isDir: e.IsDir(), depth: 1})
	}
	return out
}

func loadIgnoreFile(dir, relBase string, rules *[]ignoreRule) {
	// #nosec G304 -- reads .gitignore in the workspace directory during @ search
	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		r := ignoreRule{base: relBase}
		if strings.HasPrefix(line, "!") {
			r.negate = true
			line = strings.TrimPrefix(line, "!")
		}
		if strings.HasSuffix(line, "/") {
			r.dirOnly = true
			line = strings.TrimSuffix(line, "/")
		}
		if strings.HasPrefix(line, "/") {
			r.anchored = true
			line = strings.TrimPrefix(line, "/")
		}
		if line == "" {
			continue
		}
		r.pattern = line
		*rules = append(*rules, r)
	}
}

func isIgnored(rules []ignoreRule, rel string, isDir bool) bool {
	ignored := false
	for _, r := range rules {
		if r.dirOnly && !isDir {
			continue
		}
		sub := rel
		if r.base != "" {
			prefix := r.base + "/"
			if !strings.HasPrefix(rel, prefix) {
				continue
			}
			sub = strings.TrimPrefix(rel, prefix)
		}
		matched := false
		if r.anchored || strings.Contains(r.pattern, "/") {
			matched = globMatch(r.pattern, sub)
		} else {
			matched = globMatch(r.pattern, pathpkg.Base(sub)) || globMatch(r.pattern, sub)
		}
		if matched {
			ignored = !r.negate
		}
	}
	return ignored
}

// globMatch matches slash-separated paths supporting path.Match patterns and
// ** segments for .gitignore rules.
func globMatch(pattern, name string) bool {
	if !strings.Contains(pattern, "**") {
		ok, err := pathpkg.Match(pattern, name)
		return err == nil && ok
	}
	return matchGlobSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchGlobSegments(pats, segs []string) bool {
	if len(pats) == 0 {
		return len(segs) == 0
	}
	if pats[0] == "**" {
		if matchGlobSegments(pats[1:], segs) {
			return true
		}
		if len(segs) > 0 {
			return matchGlobSegments(pats, segs[1:])
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	ok, err := pathpkg.Match(pats[0], segs[0])
	if err != nil || !ok {
		return false
	}
	return matchGlobSegments(pats[1:], segs[1:])
}

// EOF: "at_search.go"
