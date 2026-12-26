// File: "engine.go"

package redact

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/azorg/we/pkg/redact/detect"
	"github.com/azorg/we/pkg/redact/dict"
	"github.com/azorg/we/pkg/redact/transform"
)

// unresolvedPlaceholderRE matches the default placeholder token shape
// __WE_<nonce>_<KIND>_<seq>__ produced by tokenFor.
var unresolvedPlaceholderRE = regexp.MustCompile(`__WE_[0-9a-fA-F]+_[A-Za-z0-9_.-]+_[0-9]+__`)

// markerSettings is the resolved marker configuration.
type markerSettings struct {
	Enabled    bool
	Prefix     string
	AsIsPrefix string
	Close      string
	Escape     string
}

// Engine performs reversible masking of sensitive data at the model boundary.
// The vault mapping never leaves the process unless explicitly exported by the
// caller; masked text contains only reversible substitutions.
type Engine struct {
	mu             sync.Mutex
	enabled        bool
	style          string
	surrogateGuard string
	markers        markerSettings
	nonce          string
	nonceRaw       []byte
	valueTo        map[string]string
	tokenTo        map[string]string
	tokenTrie      *tokenTrieNode
	keepTo         map[string]string
	issued         map[string]bool
	keepSeq        int
	kindFor        map[string]string
	counter        map[string]int
	allowlist      map[string]bool
	tags           map[string]string
	entities       map[string]bool
	active         string
	policy         Policy
	sessionPolicy  Policy
	workspace      string
	decisions      map[string]string
	lib            detect.Library
	compiled       *detect.Compiled
	dicts          *dict.Set
	ruleCache      map[string]*transform.Compiled
	scanCache      map[string][]detect.Match
	scanCacheOrder []string
	scanCacheBytes int
	loadErr        error
}

// New creates an Engine with options. External library load errors do not
// disable the embedded zero-config library; use NewChecked to fail closed on
// them and Err to inspect a stored error.
func New(opts Options) *Engine {
	e, err := NewChecked(opts)
	if err == nil {
		return e
	}
	fallback := opts
	fallback.Libraries = nil
	fallback.Library = nil
	fallback.Dictionaries = nil
	fallback.DisableEmbedded = false
	e, err2 := NewChecked(fallback)
	if err2 != nil {
		disabled := &Engine{
			enabled:        false,
			style:          DefaultStyle,
			surrogateGuard: NormalizeSurrogateGuard(opts.SurrogateGuard),
			markers:        resolveMarkers(opts.Markers),
			valueTo:        map[string]string{},
			tokenTo:        map[string]string{},
			keepTo:         map[string]string{},
			kindFor:        map[string]string{},
			counter:        map[string]int{},
			allowlist:      map[string]bool{},
			tags:           map[string]string{},
			entities:       map[string]bool{},
			policy:         NormalizePolicy(string(opts.Policy)),
			decisions:      map[string]string{},
			ruleCache:      map[string]*transform.Compiled{},
		}
		disabled.loadErr = err2
		return disabled
	}
	e.loadErr = err
	return e
}

// NewChecked creates an Engine and returns any external library, dictionary
// or template compilation error.
func NewChecked(opts Options) (*Engine, error) {
	e := &Engine{
		enabled:        opts.Enabled,
		style:          normalizeStyle(opts.Style),
		surrogateGuard: NormalizeSurrogateGuard(opts.SurrogateGuard),
		markers:        resolveMarkers(opts.Markers),
		valueTo:        map[string]string{},
		tokenTo:        map[string]string{},
		keepTo:         map[string]string{},
		kindFor:        map[string]string{},
		counter:        map[string]int{},
		allowlist:      map[string]bool{},
		tags:           map[string]string{},
		entities:       map[string]bool{},
		policy:         NormalizePolicy(string(opts.Policy)),
		workspace:      strings.TrimSpace(opts.Workspace),
		decisions:      map[string]string{},
		dicts:          dict.New(),
		ruleCache:      map[string]*transform.Compiled{},
	}
	e.setOptionsLocked(opts)
	if err := e.buildLibraryLocked(opts); err != nil {
		return nil, err
	}
	return e, nil
}

// NewDefault returns a default enabled redaction engine.
func NewDefault() *Engine {
	return New(Options{Enabled: DefaultEnabled})
}

func (e *Engine) buildLibraryLocked(opts Options) error {
	var lib detect.Library
	if !opts.DisableEmbedded {
		lib = detect.Embedded()
		if len(lib.Templates) == 0 {
			return errEmptyEmbedded
		}
	} else {
		lib = detect.Library{Version: detect.EmbeddedVersion}
	}
	if opts.Library != nil {
		lib = detect.Merge(lib, *opts.Library)
	}
	for _, path := range opts.Libraries {
		extra, err := detect.LoadFile(path)
		if err != nil {
			return err
		}
		lib = detect.Merge(lib, extra)
	}
	for name, words := range lib.Dictionaries {
		if err := e.dicts.Add(name, words); err != nil {
			return err
		}
	}
	for name, words := range opts.Dictionaries {
		if err := e.dicts.Add(name, words); err != nil {
			return err
		}
	}
	compiled, err := detect.Compile(lib, e.dicts)
	if err != nil {
		return err
	}
	e.lib = lib
	e.compiled = compiled
	e.clearScanCacheLocked()
	return nil
}

type engineError string

func (e engineError) Error() string { return string(e) }

const errEmptyEmbedded = engineError("redact: embedded template library is empty")

// Err returns the external library load/compile error stored by New, if any.
func (e *Engine) Err() error {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.loadErr
}

// LoadLibrary merges an extra template library and recompiles the matcher.
func (e *Engine) LoadLibrary(extra detect.Library) error {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	merged := detect.Merge(e.lib, extra)
	for name, words := range extra.Dictionaries {
		if err := e.dicts.Add(name, words); err != nil {
			return err
		}
	}
	compiled, err := detect.Compile(merged, e.dicts)
	if err != nil {
		return err
	}
	e.lib = merged
	e.compiled = compiled
	e.clearScanCacheLocked()
	return nil
}

// LoadLibraryFile loads and merges an external YAML, JSON or TXT template
// library file.
func (e *Engine) LoadLibraryFile(path string) error {
	if e == nil {
		return nil
	}
	extra, err := detect.LoadFile(path)
	if err != nil {
		return err
	}
	return e.LoadLibrary(extra)
}

// Enabled reports whether masking is active.
func (e *Engine) Enabled() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.enabled
}

// SetEnabled toggles masking for subsequent calls.
func (e *Engine) SetEnabled(enabled bool) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.enabled = enabled
}

// SetOptions replaces masking options for subsequent calls while preserving
// the in-memory token vault. External libraries are not reloaded; use
// LoadLibrary or LoadLibraryFile for that.
func (e *Engine) SetOptions(opts Options) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.enabled = opts.Enabled
	e.style = normalizeStyle(opts.Style)
	e.surrogateGuard = NormalizeSurrogateGuard(opts.SurrogateGuard)
	e.markers = resolveMarkers(opts.Markers)
	e.policy = NormalizePolicy(string(opts.Policy))
	if strings.TrimSpace(opts.Workspace) != "" || e.workspace == "" {
		e.workspace = strings.TrimSpace(opts.Workspace)
	}
	e.setOptionsLocked(opts)
}

func (e *Engine) setOptionsLocked(opts Options) {
	e.allowlist = map[string]bool{}
	for _, a := range opts.Allowlist {
		if a != "" {
			e.allowlist[a] = true
		}
	}
	e.tags = map[string]string{}
	for value, tag := range opts.Tags {
		if value != "" {
			if tag == "" {
				tag = "CUSTOM"
			}
			e.tags[value] = strings.ToUpper(tag)
		}
	}
	e.entities = map[string]bool{}
	for _, ent := range opts.Entities {
		if ent != "" {
			e.entities[strings.ToUpper(ent)] = true
		}
	}
	e.clearScanCacheLocked()
}

func resolveMarkers(m *Markers) markerSettings {
	out := markerSettings{Enabled: DefaultEnabled, Prefix: DefaultMarkerPrefix, AsIsPrefix: DefaultAsIsPrefix, Close: DefaultMarkerClose, Escape: DefaultMarkerEscape}
	if m == nil {
		return out
	}
	out.Enabled = m.Enabled
	if m.Prefix != "" {
		out.Prefix = m.Prefix
	}
	if m.AsIsPrefix != "" {
		out.AsIsPrefix = m.AsIsPrefix
	}
	if m.Close != "" {
		out.Close = m.Close
	}
	if m.Escape != "" {
		out.Escape = m.Escape
	}
	return out
}

func normalizeStyle(style string) string {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case PlaceholderStyle:
		return PlaceholderStyle
	default:
		return SurrogateStyle
	}
}

func NormalizeSurrogateGuard(guard string) string {
	switch strings.ToLower(strings.TrimSpace(guard)) {
	case SurrogateGuardOff:
		return SurrogateGuardOff
	case SurrogateGuardWarn:
		return SurrogateGuardWarn
	case SurrogateGuardReject:
		return SurrogateGuardReject
	case SurrogateGuardAuto:
		return SurrogateGuardAuto
	default:
		return DefaultSurrogateGuard
	}
}

// SurrogateGuard returns the configured surrogate guard mode.
func (e *Engine) SurrogateGuard() string {
	if e == nil {
		return DefaultSurrogateGuard
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return NormalizeSurrogateGuard(e.surrogateGuard)
}

// Style returns the configured substitution style.
func (e *Engine) Style() string {
	if e == nil {
		return SurrogateStyle
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.style
}

// DefaultMarkers returns the default marker settings.
func DefaultMarkers() Markers {
	return Markers{Enabled: DefaultEnabled, Prefix: DefaultMarkerPrefix, Close: DefaultMarkerClose, Escape: DefaultMarkerEscape}
}

// Mask replaces explicit marked/tagged values and safe automatic candidates
// with stable reversible substitutions. It preserves escape syntax so
// repeated masking is idempotent. Workspace-relative context, public URLs and
// domains remain untouched per the safe candidate policy.
func (e *Engine) Mask(text string) string {
	if e == nil || text == "" {
		return text
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return text
	}
	masked := e.maskExplicitLocked(text)
	masked = e.maskCandidatesLocked(masked)
	return e.restoreAsIsLocked(masked)
}

// MaskForProvider returns the masked representation sent to the LLM, decoding
// escaped markers to their literal form without interpreting them as markers.
func (e *Engine) MaskForProvider(text string) string {
	if e == nil || text == "" {
		return text
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return text
	}
	masked := e.maskExplicitLocked(text)
	masked = e.maskCandidatesLocked(masked)
	masked = e.decodeEscapesLocked(masked)
	return e.restoreAsIsLocked(masked)
}

// MaskExplicitForScan masks explicit inline markers and configured tags like
// MaskExplicitForProvider, but keeps #as-is[...] exemptions as internal
// placeholders so a following ScanCandidates/MaskCandidates pass does not
// select values inside them. Call FinalizeAsIs on the final request text.
func (e *Engine) MaskExplicitForScan(text string) string {
	if e == nil || text == "" {
		return text
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return text
	}
	masked := e.maskExplicitLocked(text)
	return e.decodeEscapesLocked(masked)
}

// FinalizeAsIs restores the literal contents of #as-is[...] exemptions that
// were kept as internal placeholders by MaskExplicitForScan. The marker
// delimiters themselves are not restored.
func (e *Engine) FinalizeAsIs(text string) string {
	if e == nil || text == "" {
		return text
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.restoreAsIsLocked(text)
}

// MaskValue substitutes an arbitrary user-supplied value and stores it in the
// vault. An empty kind defaults to CUSTOM. It returns the value unchanged when
// masking is disabled.
func (e *Engine) MaskValue(value, kind string) string {
	if e == nil || value == "" {
		return value
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return value
	}
	if strings.TrimSpace(kind) == "" {
		kind = "CUSTOM"
	}
	return e.tokenFor(value, strings.ToUpper(strings.TrimSpace(kind)), nil, "", 0)
}

// MaskFragments masks occurrences of literal user-supplied fragments in text.
// The fragments map contains value to kind; empty kind defaults to CUSTOM.
func (e *Engine) MaskFragments(text string, fragments map[string]string) string {
	if e == nil || text == "" || len(fragments) == 0 {
		return text
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return text
	}
	e.active = text
	values := make([]string, 0, len(fragments))
	for value := range fragments {
		if value != "" {
			values = append(values, value)
		}
	}
	sort.Slice(values, func(i, j int) bool {
		if len(values[i]) != len(values[j]) {
			return len(values[i]) > len(values[j])
		}
		return values[i] < values[j]
	})
	for _, value := range values {
		kind := strings.ToUpper(strings.TrimSpace(fragments[value]))
		if kind == "" {
			kind = "CUSTOM"
		}
		text = strings.ReplaceAll(text, value, e.tokenFor(value, kind, nil, text, 0))
	}
	return text
}

type interval struct{ start, end int }

// protectedIntervals returns spans of known vault substitutions and internal
// as-is exemptions that must not be redacted again.
func (e *Engine) protectedIntervals(text string) []interval {
	if (len(e.tokenTo) == 0 && len(e.keepTo) == 0) || text == "" {
		return nil
	}
	var out []interval
	tokens := make([]string, 0, len(e.tokenTo)+len(e.keepTo))
	for token := range e.tokenTo {
		tokens = append(tokens, token)
	}
	for token := range e.keepTo {
		tokens = append(tokens, token)
	}
	for _, token := range tokens {
		if token == "" {
			continue
		}
		search := text
		offset := 0
		for {
			idx := strings.Index(search, token)
			if idx < 0 {
				break
			}
			out = append(out, interval{offset + idx, offset + idx + len(token)})
			offset += idx + len(token)
			search = text[offset:]
		}
	}
	return out
}

func overlapsAny(start, end int, ivs []interval) bool {
	for _, iv := range ivs {
		if start < iv.end && end > iv.start {
			return true
		}
	}
	return false
}

// applyMarkers processes explicit markers and preserves escape sequences in
// the internal (storage) representation. The #as-is[...] form is replaced by
// an internal placeholder that is restored only after all masking stages.
func (e *Engine) applyMarkers(text string) string {
	m := e.markers
	if !m.Enabled || m.Prefix == "" || m.Close == "" {
		return text
	}
	var b strings.Builder
	i := 0
	for i < len(text) {
		if m.Escape != "" {
			if strings.HasPrefix(text[i:], m.Escape+m.Prefix) {
				b.WriteString(text[i : i+len(m.Escape)+len(m.Prefix)])
				i += len(m.Escape) + len(m.Prefix)
				continue
			}
			if m.AsIsPrefix != "" && strings.HasPrefix(text[i:], m.Escape+m.AsIsPrefix) {
				b.WriteString(text[i : i+len(m.Escape)+len(m.AsIsPrefix)])
				i += len(m.Escape) + len(m.AsIsPrefix)
				continue
			}
			if strings.HasPrefix(text[i:], m.Escape+m.Close) {
				b.WriteString(text[i : i+len(m.Escape)+len(m.Close)])
				i += len(m.Escape) + len(m.Close)
				continue
			}
			if strings.HasPrefix(text[i:], m.Escape+m.Escape) {
				b.WriteString(text[i : i+2*len(m.Escape)])
				i += 2 * len(m.Escape)
				continue
			}
		}
		if m.Prefix != "" && strings.HasPrefix(text[i:], m.Prefix) {
			start := i + len(m.Prefix)
			if end, raw, ok := findMarkerClose(text, start, m); ok {
				value := decodeContentEscapes(raw, m)
				if value != "" {
					kind := e.detectKindLocked(value)
					b.WriteString(e.tokenFor(value, kind, nil, text, i))
					i = end
					continue
				}
			}
			b.WriteString(m.Prefix)
			i += len(m.Prefix)
			continue
		}
		if m.AsIsPrefix != "" && strings.HasPrefix(text[i:], m.AsIsPrefix) {
			start := i + len(m.AsIsPrefix)
			if end, raw, ok := findMarkerClose(text, start, m); ok {
				value := decodeContentEscapes(raw, m)
				if value != "" {
					b.WriteString(e.keepTokenLocked(value))
					i = end
					continue
				}
			}
			b.WriteString(m.AsIsPrefix)
			i += len(m.AsIsPrefix)
			continue
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}

func findMarkerClose(text string, start int, m markerSettings) (end int, raw string, ok bool) {
	j := start
	for j < len(text) {
		if m.Escape != "" {
			if strings.HasPrefix(text[j:], m.Escape+m.Close) {
				j += len(m.Escape) + len(m.Close)
				continue
			}
			if strings.HasPrefix(text[j:], m.Escape+m.Escape) {
				j += 2 * len(m.Escape)
				continue
			}
		}
		if strings.HasPrefix(text[j:], m.Close) {
			return j + len(m.Close), text[start:j], true
		}
		j++
	}
	return 0, "", false
}

func decodeContentEscapes(raw string, m markerSettings) string {
	if m.Escape == "" || raw == "" {
		return raw
	}
	var b strings.Builder
	for i := 0; i < len(raw); {
		if strings.HasPrefix(raw[i:], m.Escape+m.Close) {
			b.WriteString(m.Close)
			i += len(m.Escape) + len(m.Close)
			continue
		}
		if strings.HasPrefix(raw[i:], m.Escape+m.Escape) {
			b.WriteString(m.Escape)
			i += 2 * len(m.Escape)
			continue
		}
		b.WriteByte(raw[i])
		i++
	}
	return b.String()
}

func (e *Engine) decodeEscapesLocked(text string) string {
	m := e.markers
	if m.Escape == "" || text == "" || !m.Enabled {
		return text
	}
	var b strings.Builder
	for i := 0; i < len(text); {
		if token, ok := e.tokenAtLocked(text, i); ok {
			b.WriteString(token)
			i += len(token)
			continue
		}
		if m.Prefix != "" && strings.HasPrefix(text[i:], m.Escape+m.Prefix) {
			b.WriteString(m.Prefix)
			i += len(m.Escape) + len(m.Prefix)
			continue
		}
		if m.AsIsPrefix != "" && strings.HasPrefix(text[i:], m.Escape+m.AsIsPrefix) {
			b.WriteString(m.AsIsPrefix)
			i += len(m.Escape) + len(m.AsIsPrefix)
			continue
		}
		if m.Close != "" && strings.HasPrefix(text[i:], m.Escape+m.Close) {
			b.WriteString(m.Close)
			i += len(m.Escape) + len(m.Close)
			continue
		}
		if strings.HasPrefix(text[i:], m.Escape+m.Escape) {
			b.WriteString(m.Escape)
			i += 2 * len(m.Escape)
			continue
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}

// tokenTrieNode is one byte node of the vault token prefix index. A node with
// a non-empty token terminates one substitution token.
type tokenTrieNode struct {
	children map[byte]*tokenTrieNode
	token    string
}

// tokenTrieLocked returns the vault token prefix index, building it on first
// use. The index is cleared whenever the vault token map changes.
func (e *Engine) tokenTrieLocked() *tokenTrieNode {
	if len(e.tokenTo) == 0 {
		return nil
	}
	if e.tokenTrie != nil {
		return e.tokenTrie
	}
	root := &tokenTrieNode{}
	for token := range e.tokenTo {
		if token == "" {
			continue
		}
		node := root
		for i := 0; i < len(token); i++ {
			if node.children == nil {
				node.children = make(map[byte]*tokenTrieNode)
			}
			child := node.children[token[i]]
			if child == nil {
				child = &tokenTrieNode{}
				node.children[token[i]] = child
			}
			node = child
		}
		node.token = token
	}
	e.tokenTrie = root
	return root
}

// tokenAtLocked returns the longest known substitution starting at byte i.
func (e *Engine) tokenAtLocked(text string, i int) (string, bool) {
	node := e.tokenTrieLocked()
	if node == nil {
		return "", false
	}
	best := ""
	for j := i; j < len(text); j++ {
		node = node.children[text[j]]
		if node == nil {
			break
		}
		if node.token != "" {
			best = node.token
		}
	}
	if best == "" {
		return "", false
	}
	return best, true
}

// Unmask restores substitutions back to their original values.
func (e *Engine) Unmask(text string) string {
	if e == nil || text == "" {
		return text
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return text
	}
	tokens := make([]string, 0, len(e.tokenTo))
	for token := range e.tokenTo {
		tokens = append(tokens, token)
	}
	sort.Slice(tokens, func(i, j int) bool {
		if len(tokens[i]) != len(tokens[j]) {
			return len(tokens[i]) > len(tokens[j])
		}
		return tokens[i] < tokens[j]
	})
	for _, token := range tokens {
		text = strings.ReplaceAll(text, token, e.tokenTo[token])
	}
	return text
}

// UnmaskValue restores one known substitution to its original value.
func (e *Engine) UnmaskValue(token string) (string, bool) {
	if e == nil || token == "" {
		return "", false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	value, ok := e.tokenTo[token]
	return value, ok
}

// Replacement returns the known substitution for value from the vault. It is
// used by local approval dialogs to show what masking would replace a value
// with without generating a second, different substitution.
func (e *Engine) Replacement(value string) (string, bool) {
	if e == nil || value == "" {
		return "", false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	replacement, ok := e.valueTo[value]
	return replacement, ok
}

// Unresolved returns placeholder-shaped tokens in text that are not present in
// the vault, in order of first appearance. Known tokens are ignored, so callers
// can check for leftovers after Unmask (for example placeholders from a resumed
// session whose in-memory vault was not persisted, or invented by the model).
func (e *Engine) Unresolved(text string) []string {
	if e == nil || text == "" {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return nil
	}
	matches := unresolvedPlaceholderRE.FindAllString(text, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(matches))
	var out []string
	for _, token := range matches {
		if _, known := e.tokenTo[token]; known || seen[token] {
			continue
		}
		seen[token] = true
		out = append(out, token)
	}
	return out
}

// Entities returns the masked values seen so far (type + token, no raw values).
func (e *Engine) Entities() []Entity {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	byKind := map[string][]string{}
	for token := range e.tokenTo {
		kind := e.kindFor[token]
		if kind == "" {
			kind = "MARKED"
		}
		byKind[kind] = append(byKind[kind], token)
	}
	var out []Entity
	for kind, tokens := range byKind {
		sort.Strings(tokens)
		for _, t := range tokens {
			out = append(out, Entity{Type: kind, Token: t})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Token < out[j].Token
	})
	return out
}

func (e *Engine) detectKindLocked(value string) string {
	if e.compiled == nil || value == "" {
		return "MARKED"
	}
	sample := " " + value + " "
	matches := e.compiled.Scan(sample, detect.ScanOptions{})
	for _, m := range matches {
		if m.Start == 1 && m.End == 1+len(value) {
			return m.Kind
		}
	}
	return "MARKED"
}

// defaultRuleLocked returns the compiled default rule for an entity kind.
func (e *Engine) defaultRuleLocked(kind string) *transform.Compiled {
	if e.ruleCache == nil {
		e.ruleCache = map[string]*transform.Compiled{}
	}
	if rule, ok := e.ruleCache[kind]; ok {
		return rule
	}
	compiled, err := transform.Compile(transform.DefaultRule(kind), kind)
	if err != nil {
		e.ruleCache[kind] = nil
		return nil
	}
	e.ruleCache[kind] = compiled
	return compiled
}

func (e *Engine) tokenFor(value, kind string, rule *transform.Compiled, srcText string, srcStart int) string {
	if tok, ok := e.valueTo[value]; ok {
		return tok
	}
	kind = strings.ToUpper(strings.TrimSpace(kind))
	if kind == "" {
		kind = "MARKED"
	}
	if e.nonce == "" {
		e.nonceRaw, e.nonce = randomNonce()
	}
	for attempt := 0; attempt < maxTokenAttempts; attempt++ {
		e.counter[kind]++
		seq := e.counter[kind]
		token := ""
		if e.style == SurrogateStyle {
			r := rule
			if r == nil {
				r = e.defaultRuleLocked(kind)
			}
			if r != nil {
				ctx := transform.Context{
					Kind:  kind,
					Seq:   seq,
					Nonce: e.nonceRaw,
					Dict:  e.dicts,
					Text:  srcText,
					Start: srcStart,
				}
				candidate := r.Apply(value, ctx)
				if candidate != "" && candidate != value &&
					(len(value) < 2 || !strings.Contains(candidate, value)) {
					token = candidate
				}
			}
		}
		if token != "" && e.usableTokenLocked(token, value) {
			e.registerLocked(value, token, kind)
			return token
		}
	}
	// Emergency fallback: an opaque placeholder token always works (for
	// example a custom template with the "keep" rule cannot produce a
	// surrogate that differs from the source value).
	for {
		e.counter[kind]++
		seq := e.counter[kind]
		token := "__WE_" + e.nonce + "_" + kind + "_" + itoa(seq) + "__"
		if !e.usableTokenLocked(token, value) {
			continue
		}
		e.registerLocked(value, token, kind)
		return token
	}
}

// usableTokenLocked reports whether token is free, differs from the source
// value, is not contained in it and does not occur in the active text.
func (e *Engine) usableTokenLocked(token, value string) bool {
	if token == "" || token == value || strings.Contains(value, token) {
		return false
	}
	if _, exists := e.tokenTo[token]; exists {
		return false
	}
	if e.active != "" && strings.Contains(e.active, token) {
		return false
	}
	return true
}

func (e *Engine) registerLocked(value, token, kind string) {
	e.valueTo[value] = token
	e.tokenTo[token] = value
	e.kindFor[token] = kind
	e.tokenTrie = nil
}

func randomNonce() ([]byte, string) {
	raw := make([]byte, nonceBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, nonceFallback
	}
	return raw, hex.EncodeToString(raw)
}

// keepTokenLocked stores an #as-is[...] literal value behind an internal
// placeholder so later masking stages cannot select it. restoreAsIsLocked
// replaces the placeholder with the literal value before provider output.
func (e *Engine) keepTokenLocked(value string) string {
	if e.keepTo == nil {
		e.keepTo = map[string]string{}
	}
	if e.nonce == "" {
		e.nonceRaw, e.nonce = randomNonce()
	}
	for {
		e.keepSeq++
		token := "\x1eWEASIS" + e.nonce + ":" + itoa(e.keepSeq) + "\x1f"
		if _, exists := e.keepTo[token]; exists {
			continue
		}
		e.keepTo[token] = value
		return token
	}
}

func (e *Engine) restoreAsIsLocked(text string) string {
	if len(e.keepTo) == 0 || text == "" {
		return text
	}
	tokens := make([]string, 0, len(e.keepTo))
	for token := range e.keepTo {
		tokens = append(tokens, token)
	}
	sort.Slice(tokens, func(i, x int) bool {
		if len(tokens[i]) != len(tokens[x]) {
			return len(tokens[i]) > len(tokens[x])
		}
		return tokens[i] < tokens[x]
	})
	for _, token := range tokens {
		if !strings.Contains(text, token) {
			continue
		}
		text = strings.ReplaceAll(text, token, e.keepTo[token])
		delete(e.keepTo, token)
	}
	return text
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [maxDecimalDigits]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// StreamDecoder restores substitutions incrementally across split chunks while
// never emitting partial substitutions. One decoder should be used per
// streamed text or thinking channel.
type StreamDecoder struct {
	engine  *Engine
	pending string
}

// StreamDecoder returns a decoder bound to this engine's substitution vault.
func (e *Engine) StreamDecoder() *StreamDecoder {
	return &StreamDecoder{engine: e}
}

// Write consumes an incremental chunk and returns safe restored text. A
// trailing prefix of any known substitution is buffered until the next Write
// or Flush.
func (d *StreamDecoder) Write(chunk string) string {
	if d == nil || d.engine == nil {
		return chunk
	}
	e := d.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return chunk
	}
	s := d.pending + chunk
	d.pending = ""
	var out strings.Builder
	for {
		bestIdx := -1
		bestTok := ""
		for token := range e.tokenTo {
			idx := strings.Index(s, token)
			if idx < 0 {
				continue
			}
			if bestIdx < 0 || idx < bestIdx || (idx == bestIdx && len(token) > len(bestTok)) {
				bestIdx = idx
				bestTok = token
			}
		}
		if bestIdx < 0 {
			break
		}
		out.WriteString(s[:bestIdx])
		out.WriteString(e.tokenTo[bestTok])
		s = s[bestIdx+len(bestTok):]
	}
	// Buffer a trailing prefix of any token across chunks.
	maxLen := 0
	for token := range e.tokenTo {
		if len(token) > maxLen {
			maxLen = len(token)
		}
	}
	if maxLen > maxStreamTokenLen {
		maxLen = maxStreamTokenLen
	}
	keep := 0
	for l := 1; l <= len(s) && l <= maxLen; l++ {
		suffix := s[len(s)-l:]
		for token := range e.tokenTo {
			if len(token) >= l && strings.HasPrefix(token, suffix) {
				keep = l
				break
			}
		}
	}
	if keep > 0 {
		d.pending = s[len(s)-keep:]
		s = s[:len(s)-keep]
	}
	out.WriteString(s)
	return out.String()
}

// Flush returns any buffered remainder and resets the decoder.
func (d *StreamDecoder) Flush() string {
	if d == nil {
		return ""
	}
	out := d.pending
	d.pending = ""
	return out
}

// EOF: "engine.go"
