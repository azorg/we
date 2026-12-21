// File: "engine.go"

package redact

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// unresolvedPlaceholderRE matches the default placeholder token shape
// __WE_<nonce>_<KIND>_<seq>__ produced by tokenFor.
var unresolvedPlaceholderRE = regexp.MustCompile(`__WE_[0-9a-fA-F]+_[A-Za-z0-9_.-]+_[0-9]+__`)

// markerSettings is the resolved marker configuration.
type markerSettings struct {
	Enabled bool
	Prefix  string
	Close   string
	Escape  string
}

// Engine performs reversible masking of sensitive data at the model boundary.
// The vault mapping never leaves the process unless explicitly exported by the
// caller; masked text contains only format-safe reversible substitutions.
type Engine struct {
	mu            sync.Mutex
	enabled       bool
	style         string
	markers       markerSettings
	nonce         string
	valueTo       map[string]string
	tokenTo       map[string]string
	kindFor       map[string]string
	counter       map[string]int
	allowlist     map[string]bool
	tags          map[string]string
	entities      map[string]bool
	active        string
	policy        Policy
	sessionPolicy Policy
	workspace     string
	decisions     map[string]string
}

// New creates an Engine with options.
func New(opts Options) *Engine {
	e := &Engine{
		enabled:   opts.Enabled,
		style:     normalizeStyle(opts.Style),
		markers:   resolveMarkers(opts.Markers),
		nonce:     randomNonce(),
		valueTo:   map[string]string{},
		tokenTo:   map[string]string{},
		kindFor:   map[string]string{},
		counter:   map[string]int{},
		allowlist: map[string]bool{},
		tags:      map[string]string{},
		entities:  map[string]bool{},
		policy:    NormalizePolicy(string(opts.Policy)),
		workspace: strings.TrimSpace(opts.Workspace),
		decisions: map[string]string{},
	}
	e.setOptionsLocked(opts)
	return e
}

// NewDefault returns a default enabled redaction engine.
func NewDefault() *Engine {
	return New(Options{Enabled: DefaultEnabled})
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
// the in-memory token vault.
func (e *Engine) SetOptions(opts Options) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.enabled = opts.Enabled
	e.style = normalizeStyle(opts.Style)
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
}

func resolveMarkers(m *Markers) markerSettings {
	out := markerSettings{Enabled: DefaultEnabled, Prefix: DefaultMarkerPrefix, Close: DefaultMarkerClose, Escape: DefaultMarkerEscape}
	if m == nil {
		return out
	}
	out.Enabled = m.Enabled
	if m.Prefix != "" {
		out.Prefix = m.Prefix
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
	case "surrogate", "format":
		return "surrogate"
	default:
		return "placeholder"
	}
}

// DefaultMarkers returns the default marker settings.
func DefaultMarkers() Markers {
	return Markers{Enabled: DefaultEnabled, Prefix: DefaultMarkerPrefix, Close: DefaultMarkerClose, Escape: DefaultMarkerEscape}
}

// Mask replaces sensitive values with stable reversible substitutions. It
// preserves escape syntax so repeated masking is idempotent. Use
// MaskForProvider for the outbound representation sent to an LLM.
func (e *Engine) Mask(text string) string {
	if e == nil || text == "" {
		return text
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return text
	}
	return e.maskLocked(text)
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
	masked := e.maskLocked(text)
	return decodeEscapes(masked, e.markers)
}

func (e *Engine) maskLocked(text string) string {
	if text == "" {
		return text
	}
	e.active = text
	text = e.applyMarkers(text)
	// Custom literal tags first (longest values first).
	custom := make([]string, 0, len(e.tags))
	for value := range e.tags {
		custom = append(custom, value)
	}
	sort.Slice(custom, func(i, j int) bool { return len(custom[i]) > len(custom[j]) })
	for _, value := range custom {
		if e.allowlist[value] {
			continue
		}
		text = strings.ReplaceAll(text, value, e.tokenFor(value, e.tags[value]))
	}
	protected := e.protectedIntervals(text)
	type span struct {
		start, end int
		value      string
		kind       string
	}
	var spans []span
	for _, p := range defaultPatterns {
		if len(e.entities) > 0 && !e.entities[p.kind] {
			continue
		}
		for _, loc := range p.re.FindAllStringSubmatchIndex(text, -1) {
			if p.group*2+1 >= len(loc) || loc[p.group*2] < 0 || loc[p.group*2+1] < 0 {
				continue
			}
			start, end := loc[p.group*2], loc[p.group*2+1]
			value := text[start:end]
			if value == "" || e.allowlist[value] || strings.Contains(value, "__WE_") {
				continue
			}
			if p.check != nil && !p.check(value) {
				continue
			}
			if p.ctxCheck != nil && !p.ctxCheck(text, start, end) {
				continue
			}
			if overlapsAny(start, end, protected) {
				continue
			}
			spans = append(spans, span{start: start, end: end, value: value, kind: p.kind})
		}
	}
	if len(spans) == 0 {
		return text
	}
	// Resolve overlaps: prefer longer span, then earlier start.
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].start != spans[j].start {
			return spans[i].start < spans[j].start
		}
		return spans[i].end > spans[j].end
	})
	var b strings.Builder
	pos := 0
	for _, sp := range spans {
		if sp.start < pos {
			continue
		}
		b.WriteString(text[pos:sp.start])
		b.WriteString(e.tokenFor(sp.value, sp.kind))
		pos = sp.end
	}
	b.WriteString(text[pos:])
	return b.String()
}

type interval struct{ start, end int }

func (e *Engine) protectedIntervals(text string) []interval {
	if len(e.tokenTo) == 0 || text == "" {
		return nil
	}
	var out []interval
	for token := range e.tokenTo {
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
// the internal (storage) representation.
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
		if strings.HasPrefix(text[i:], m.Prefix) {
			start := i + len(m.Prefix)
			if end, raw, ok := findMarkerClose(text, start, m); ok {
				value := decodeContentEscapes(raw, m)
				if value != "" {
					b.WriteString(e.tokenFor(value, detectKind(value)))
					i = end
					continue
				}
			}
			b.WriteString(m.Prefix)
			i += len(m.Prefix)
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

func decodeEscapes(text string, m markerSettings) string {
	if m.Escape == "" || text == "" || !m.Enabled {
		return text
	}
	var b strings.Builder
	for i := 0; i < len(text); {
		if m.Prefix != "" && strings.HasPrefix(text[i:], m.Escape+m.Prefix) {
			b.WriteString(m.Prefix)
			i += len(m.Escape) + len(m.Prefix)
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

// Unmask restores placeholders back to their original values.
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

func (e *Engine) tokenFor(value, kind string) string {
	if tok, ok := e.valueTo[value]; ok {
		return tok
	}
	kind = strings.ToUpper(strings.TrimSpace(kind))
	if kind == "" {
		kind = "MARKED"
	}
	if e.nonce == "" {
		e.nonce = randomNonce()
	}
	for {
		e.counter[kind]++
		seq := e.counter[kind]
		token := ""
		if e.style == "surrogate" {
			token = surrogateFor(value, kind, seq)
		}
		if token == "" {
			token = "__WE_" + e.nonce + "_" + kind + "_" + itoa(seq) + "__"
		}
		if _, exists := e.tokenTo[token]; exists || strings.Contains(value, token) {
			continue
		}
		if e.active != "" && strings.Contains(e.active, token) {
			continue
		}
		e.valueTo[value] = token
		e.tokenTo[token] = value
		e.kindFor[token] = kind
		return token
	}
}

func randomNonce() string {
	var b [nonceBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nonceFallback
	}
	return hex.EncodeToString(b[:])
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

// StreamDecoder restores placeholders incrementally across split chunks while
// never emitting partial substitutions. One decoder should be used per
// streamed text or thinking channel.
type StreamDecoder struct {
	engine  *Engine
	pending string
}

// StreamDecoder returns a decoder bound to this engine's placeholder vault.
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
