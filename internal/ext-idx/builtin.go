// File: "builtin.go"

package idxlua

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	embeddedAnalyzerVersion = "builtin-polyglot-cfamily-default-context-v2"
	embeddedFormatList      = "go,doc,c,cpp,c-family,csharp,rust,lua,python,js,ts,bash"
	maxAnalyzerFileBytes    = 1 << 20
)

// Builtin dispatches host-classified languages to embedded and user analyzers.
// User analyzers have priority; an embedded analyzer is used as a fallback when
// the selected user analyzer fails. Scripts are compiled lazily and reused;
// embedded analyzers pool their Lua state across clean calls, user analyzers
// always run in a fresh state.
type Builtin struct {
	mu           sync.Mutex
	embeddedOnce sync.Once
	embeddedErr  error
	embedded     []*Script
	userDirFun   func() string

	loaded       bool
	loadedDir    string
	lastSnapshot map[string]fileStamp
	user         []*Script
	diagnostics  []string

	userByLang     map[string]*Script
	embeddedByLang map[string]*Script
	extToLang      map[string]string
	kindSets       map[string]string
	analyzerVer    string
	formats        string
}

type fileStamp struct {
	size  int64
	mtime int64
}

// NewBuiltin creates the system adapter with embedded and lazily loaded user analyzers.
func NewBuiltin() *Builtin {
	return newBuiltin(defaultUserDir)
}

// NewEmbedded creates an adapter with embedded analyzers only.
func NewEmbedded() *Builtin {
	return newBuiltin(nil)
}

// NewWithUserDir creates an adapter loading user analyzers from dir.
func NewWithUserDir(dir string) *Builtin {
	if strings.TrimSpace(dir) == "" {
		return NewEmbedded()
	}
	return newBuiltin(func() string { return dir })
}

func newBuiltin(userDirFun func() string) *Builtin {
	return &Builtin{userDirFun: userDirFun}
}

func defaultUserDir() string {
	if dir := strings.TrimSpace(os.Getenv("WE_IDX_ANALYZERS_DIR")); dir != "" {
		return dir
	}
	agent := strings.TrimSpace(os.Getenv("WE_AGENT_DIR"))
	if agent == "" {
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			agent = filepath.Join(home, ".we")
		}
	}
	if agent == "" {
		return ""
	}
	if agent == "~" || strings.HasPrefix(agent, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if agent == "~" {
				agent = home
			} else {
				agent = filepath.Join(home, strings.TrimPrefix(agent, "~/"))
			}
		}
	}
	return filepath.Join(agent, "ext-idx")
}

// Analyze runs the selected analyzer for language on source text.
func (b *Builtin) Analyze(ctx context.Context, language, source string) ([]byte, error) {
	if b == nil {
		return nil, errors.New("idxlua: nil builtin analyzer")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.refreshLocked(false)
	user := b.userByLang[language]
	embedded := b.embeddedByLang[language]
	b.mu.Unlock()
	return analyzeSelected(ctx, language, source, user, embedded)
}

// SnapshotAnalyzer captures one analyzer generation for an index operation.
// The captured maps are immutable; embedded analyzers reuse state only after
// a complete reply, so an interrupted call never carries into the next file.
func (b *Builtin) SnapshotAnalyzer() (analyze func(context.Context, string, string) ([]byte, error),
	classify, kinds func(string) string, version, formats string,
) {
	if b == nil {
		return nil, func(string) string { return "" }, func(string) string { return "" }, embeddedAnalyzerVersion, embeddedFormatList
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refreshLocked(true)
	user, embedded := b.userByLang, b.embeddedByLang
	extensions, kindSets := b.extToLang, b.kindSets
	analyze = func(ctx context.Context, language, source string) ([]byte, error) {
		return analyzeSelected(ctx, language, source, user[language], embedded[language])
	}
	classify = func(ext string) string { return extensions[normalizeExtension(ext)] }
	kinds = func(language string) string { return kindSets[language] }
	return analyze, classify, kinds, b.analyzerVer, b.formats
}

func analyzeSelected(ctx context.Context, language, source string, user, embedded *Script) ([]byte, error) {
	if user != nil {
		raw, err := user.AnalyzeLanguage(ctx, language, source)
		if err == nil {
			return raw, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if embedded != nil {
			return embedded.AnalyzeLanguage(ctx, language, source)
		}
		return nil, err
	}
	if embedded != nil {
		return embedded.AnalyzeLanguage(ctx, language, source)
	}
	return nil, errors.New("idxlua: unsupported language")
}

func normalizeExtension(ext string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
}

// ClassifyExtension returns the selected language for a lowercase file extension.
func (b *Builtin) ClassifyExtension(ext string) string {
	if b == nil {
		return ""
	}
	ext = normalizeExtension(ext)
	if ext == "" {
		return ""
	}
	b.mu.Lock()
	b.refreshLocked(false)
	language := b.extToLang[ext]
	b.mu.Unlock()
	return language
}

// AnalysisKinds returns the space-padded kinds accepted for language.
func (b *Builtin) AnalysisKinds(language string) string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	b.refreshLocked(false)
	kinds := b.kindSets[language]
	b.mu.Unlock()
	return kinds
}

// AnalyzerVersion returns the metadata version including active user analyzers.
func (b *Builtin) AnalyzerVersion() string {
	if b == nil {
		return embeddedAnalyzerVersion
	}
	b.mu.Lock()
	b.refreshLocked(true)
	version := b.analyzerVer
	b.mu.Unlock()
	if version == "" {
		return embeddedAnalyzerVersion
	}
	return version
}

// Formats returns the stored format list including user-declared languages.
func (b *Builtin) Formats() string {
	if b == nil {
		return embeddedFormatList
	}
	b.mu.Lock()
	b.refreshLocked(true)
	formats := b.formats
	b.mu.Unlock()
	if formats == "" {
		return embeddedFormatList
	}
	return formats
}

// Diagnostics returns load diagnostics for rejected user analyzer files.
func (b *Builtin) Diagnostics() []string {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	b.refreshLocked(false)
	out := append([]string(nil), b.diagnostics...)
	b.mu.Unlock()
	return out
}

func (b *Builtin) refreshLocked(force bool) {
	b.ensureEmbeddedLocked()
	dir := ""
	if b.userDirFun != nil {
		dir = b.userDirFun()
	}
	if dir == "" {
		b.loaded = true
		b.loadedDir = ""
		b.lastSnapshot = nil
		b.rebuildLocked()
		return
	}
	snapshot, err := snapshotUserDir(dir)
	if err != nil {
		b.diagnostics = []string{"user analyzer directory is not readable"}
		b.user = nil
		b.loaded = true
		b.loadedDir = dir
		b.lastSnapshot = nil
		b.rebuildLocked()
		return
	}
	if !force && b.loaded && b.loadedDir == dir && equalSnapshots(b.lastSnapshot, snapshot) {
		return
	}
	b.loaded = true
	b.loadedDir = dir
	b.lastSnapshot = snapshot
	b.loadUserLocked(dir)
	b.rebuildLocked()
}

func (b *Builtin) ensureEmbeddedLocked() {
	b.embeddedOnce.Do(func() {
		b.embedded, b.embeddedErr = loadEmbeddedScripts()
	})
}

func loadEmbeddedScripts() ([]*Script, error) {
	items := []struct {
		fileName string
		source   string
		language string
	}{
		{"idx-bash.lua", bashSource, "bash"},
		{"idx-lua.lua", luaSource, "lua"},
		{"idx-python.lua", pythonSource, "python"},
		{"idx-rust.lua", rustSource, "rust"},
		{"idx-c-family.lua", cFamilySource, "c"},
		{"idx-csharp.lua", csharpSource, "csharp"},
		{"idx-js-ts.lua", jsTSSource, "js"},
	}
	out := make([]*Script, 0, len(items))
	for _, item := range items {
		script, err := loadEmbedded(item.source, item.fileName, item.language)
		if err != nil {
			return nil, err
		}
		out = append(out, script)
	}
	return out, nil
}

func snapshotUserDir(dir string) (map[string]fileStamp, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]fileStamp{}, nil
		}
		return nil, err
	}
	out := make(map[string]fileStamp)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "idx-") || !strings.HasSuffix(name, ".lua") {
			continue
		}
		info, ierr := entry.Info()
		if ierr != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			continue
		}
		out[name] = fileStamp{size: info.Size(), mtime: info.ModTime().UnixNano()}
	}
	return out, nil
}

func equalSnapshots(a, b map[string]fileStamp) bool {
	if len(a) != len(b) {
		return false
	}
	for name, stamp := range a {
		if other, ok := b[name]; !ok || other != stamp {
			return false
		}
	}
	return true
}

func (b *Builtin) loadUserLocked(dir string) {
	b.user = nil
	b.diagnostics = nil
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			b.diagnostics = append(b.diagnostics, "user analyzer directory is not readable")
		}
		return
	}
	claimedLanguage := make(map[string]string)
	claimedExtension := make(map[string]string)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "idx-") || !strings.HasSuffix(name, ".lua") {
			continue
		}
		info, ierr := entry.Info()
		if ierr != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			b.diagnostics = append(b.diagnostics, name+": not a regular file")
			continue
		}
		source, rerr := readAnalyzerFile(dir, name)
		if rerr != nil {
			b.diagnostics = append(b.diagnostics, name+": rejected input")
			continue
		}
		proto, cerr := compileProto(source, strings.TrimSuffix(name, ".lua"))
		if cerr != nil {
			b.diagnostics = append(b.diagnostics, name+": compile failed")
			continue
		}
		desc, derr := inspectDescriptor(proto, name, sourceFingerprint(source))
		if derr != nil {
			b.diagnostics = append(b.diagnostics, name+": invalid descriptor")
			continue
		}
		conflict := false
		for language := range desc.languages {
			if _, exists := claimedLanguage[language]; exists {
				conflict = true
			}
		}
		for ext := range desc.extensions {
			if _, exists := claimedExtension[ext]; exists {
				conflict = true
			}
		}
		if conflict {
			b.diagnostics = append(b.diagnostics, name+": conflict with another user analyzer")
			continue
		}
		for language := range desc.languages {
			claimedLanguage[language] = name
		}
		for ext := range desc.extensions {
			claimedExtension[ext] = name
		}
		script := &Script{proto: proto, desc: desc, defaultLanguage: desc.id}
		b.user = append(b.user, script)
	}
}

func readAnalyzerFile(dir, name string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(name)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Size() > maxAnalyzerFileBytes {
		return "", errors.New("invalid analyzer file")
	}
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxAnalyzerFileBytes+1))
	if err != nil || len(data) > maxAnalyzerFileBytes || !utf8.Valid(data) || bytes.ContainsRune(data, 0) {
		return "", errors.New("invalid analyzer file")
	}
	return string(data), nil
}

func (b *Builtin) rebuildLocked() {
	b.userByLang = make(map[string]*Script)
	b.embeddedByLang = make(map[string]*Script)
	b.extToLang = make(map[string]string)
	b.kindSets = make(map[string]string)
	b.analyzerVer = embeddedAnalyzerVersion
	b.formats = embeddedFormatList
	if b.embeddedErr != nil {
		b.diagnostics = append(b.diagnostics, "embedded analyzers unavailable")
	}
	for _, script := range b.embedded {
		for language, spec := range script.desc.languages {
			b.embeddedByLang[language] = script
			for _, ext := range spec.extensions {
				b.extToLang[ext] = language
			}
			b.addKindsLocked(language, spec)
		}
	}
	baseLanguages := map[string]bool{
		"go": true, "doc": true, "c": true, "cpp": true, "c-family": true,
		"csharp": true, "rust": true, "lua": true, "python": true, "js": true, "ts": true, "bash": true,
	}
	extraLanguages := make(map[string]bool)
	var hashParts []string
	for _, script := range b.user {
		b.userByLang[script.desc.id] = script
		for language, spec := range script.desc.languages {
			b.userByLang[language] = script
			for _, ext := range spec.extensions {
				b.extToLang[ext] = language
			}
			b.addKindsLocked(language, spec)
			if !baseLanguages[language] {
				extraLanguages[language] = true
			}
		}
		hashParts = append(hashParts, strings.Join([]string{
			script.desc.id, strconvItoa(script.desc.version), script.desc.fingerprint,
		}, ":"))
	}
	if len(b.user) > 0 {
		sort.Strings(hashParts)
		sum := sha256.Sum256([]byte(strings.Join(hashParts, "\n")))
		b.analyzerVer = embeddedAnalyzerVersion + "+" + hex.EncodeToString(sum[:8])
		var extras []string
		for language := range extraLanguages {
			extras = append(extras, language)
		}
		sort.Strings(extras)
		if len(extras) > 0 {
			b.formats = embeddedFormatList + "," + strings.Join(extras, ",")
		}
	}
}

func (b *Builtin) addKindsLocked(language string, spec languageSpec) {
	current := b.kindSets[language]
	if current == "" {
		b.kindSets[language] = spec.kindSet
		return
	}
	merged := current
	for _, kind := range spec.kinds {
		if !strings.Contains(merged, " "+kind+" ") {
			merged += kind + " "
		}
	}
	b.kindSets[language] = merged
}

func strconvItoa(value int) string {
	if value == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for value > 0 {
		i--
		digits[i] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[i:])
}

// EOF: "builtin.go"
