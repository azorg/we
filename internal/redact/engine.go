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

// Engine performs reversible masking of sensitive data at the model boundary.
// The vault mapping never leaves the process unless explicitly exported by the
// caller; masked text contains only format-safe placeholder tokens.
type Engine struct {
	mu        sync.Mutex
	enabled   bool
	nonce     string
	valueTo   map[string]string
	tokenTo   map[string]string
	counter   map[string]int
	allowlist map[string]bool
	tags      map[string]string
	entities  map[string]bool
}

type pattern struct {
	kind  string
	re    *regexp.Regexp
	group int
	check func(string) bool
}

var defaultPatterns = []pattern{
	{kind: "PRIVATE_KEY", re: regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`), group: 0},
	{kind: "SECRET", re: regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{16,}|sk-ant-[A-Za-z0-9_-]{16,}|ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{35}|xox[baprs]-[A-Za-z0-9-]{10,})\b`), group: 0},
	{kind: "SECRET", re: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`), group: 0},
	{kind: "SECRET", re: regexp.MustCompile(`(?i)\b(?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key)\s*[:=]\s*["']?([^\s"',;]{4,})`), group: 1},
	{kind: "EMAIL", re: regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`), group: 0},
	{kind: "URL", re: regexp.MustCompile(`\bhttps?://[^\s"'<>)\]]+`), group: 0},
	{kind: "SNILS", re: regexp.MustCompile(`\b\d{3}-\d{3}-\d{3}[ -]?\d{2}\b`), group: 0},
	{kind: "INN", re: regexp.MustCompile(`\b\d{10}\b|\b\d{12}\b`), group: 0, check: validINN},
	{kind: "FIO", re: regexp.MustCompile(`(?:^|[^А-Яа-яЁё])([А-ЯЁ][а-яё]+\s+[А-ЯЁ][а-яё]+\s+[А-ЯЁ][а-яё]+)`), group: 1},
	{kind: "USER", re: regexp.MustCompile(`(?m)(?:^|\s)@[A-Za-z0-9_]{3,}\b`), group: 0},
	{kind: "PATH", re: regexp.MustCompile(`(?:^|[\s"'(\[=,:;])(/(?:[A-Za-z0-9._-]+/)+[A-Za-z0-9._-]*)`), group: 1},
	{kind: "PATH", re: regexp.MustCompile(`(?:^|[\s"'(\[=,:;])(~/[A-Za-z0-9._/-]+)`), group: 1},
	{kind: "PATH", re: regexp.MustCompile(`\b[A-Za-z]:\\(?:[A-Za-z0-9._-]+\\)+[A-Za-z0-9._-]+\b`), group: 0},
}

// New creates an Engine with options.
func New(opts Options) *Engine {
	e := &Engine{
		enabled:   opts.Enabled,
		nonce:     randomNonce(),
		valueTo:   map[string]string{},
		tokenTo:   map[string]string{},
		counter:   map[string]int{},
		allowlist: map[string]bool{},
		tags:      map[string]string{},
		entities:  map[string]bool{},
	}
	for _, a := range opts.Allowlist {
		if a != "" {
			e.allowlist[a] = true
		}
	}
	for value, tag := range opts.Tags {
		if value != "" {
			if tag == "" {
				tag = "CUSTOM"
			}
			e.tags[value] = strings.ToUpper(tag)
		}
	}
	for _, ent := range opts.Entities {
		if ent != "" {
			e.entities[strings.ToUpper(ent)] = true
		}
	}
	return e
}

// NewDefault returns a default enabled redaction engine.
func NewDefault() *Engine {
	return New(Options{Enabled: true})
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

// Mask replaces sensitive values with stable, format-safe placeholders.
func (e *Engine) Mask(text string) string {
	if e == nil || text == "" {
		return text
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return text
	}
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
	for token, value := range e.tokenTo {
		text = strings.ReplaceAll(text, token, value)
	}
	return text
}

// Entities returns the masked values seen so far (type + token, no raw values).
func (e *Engine) Entities() []Entity {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	byKind := map[string][]string{}
	for value, token := range e.valueTo {
		kind := "CUSTOM"
		parts := strings.Split(token, "_")
		if len(parts) >= 4 {
			kind = parts[2]
		}
		_ = value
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
	kind = strings.ToUpper(kind)
	if kind == "" {
		kind = "CUSTOM"
	}
	if e.nonce == "" {
		e.nonce = randomNonce()
	}
	for {
		e.counter[kind]++
		token := "__WE_" + e.nonce + "_" + kind + "_" + itoa(e.counter[kind]) + "__"
		if _, exists := e.tokenTo[token]; exists || strings.Contains(value, token) {
			continue
		}
		e.valueTo[value] = token
		e.tokenTo[token] = value
		return token
	}
}

func randomNonce() string {
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "000000"
	}
	return hex.EncodeToString(b[:])
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// validINN verifies the Russian INN checksum for 10- and 12-digit numbers.
func validINN(s string) bool {
	if len(s) != 10 && len(s) != 12 {
		return false
	}
	d := make([]int, len(s))
	for i := range s {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
		d[i] = int(s[i] - '0')
	}
	if len(d) == 10 {
		c11 := []int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
		sum := 0
		for i := 0; i < 9; i++ {
			sum += d[i] * c11[i]
		}
		return sum%11%10 == d[9]
	}
	c11 := []int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
	c12 := []int{3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
	s1, s2 := 0, 0
	for i := 0; i < 10; i++ {
		s1 += d[i] * c11[i]
	}
	for i := 0; i < 11; i++ {
		s2 += d[i] * c12[i]
	}
	return s1%11%10 == d[10] && s2%11%10 == d[11]
}

// StreamDecoder restores placeholders incrementally across split chunks while
// never emitting partial "__WE_" marker prefixes. One decoder should be used
// per streamed text or thinking channel.
type StreamDecoder struct {
	engine  *Engine
	pending string
}

// StreamDecoder returns a decoder bound to this engine's placeholder vault.
func (e *Engine) StreamDecoder() *StreamDecoder {
	return &StreamDecoder{engine: e}
}

// Write consumes an incremental chunk and returns safe restored text. Any
// trailing potential placeholder prefix is buffered until the next Write or
// Flush.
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
	for token, value := range e.tokenTo {
		if strings.Contains(s, token) {
			s = strings.ReplaceAll(s, token, value)
		}
	}
	const marker = "__WE_"
	if idx := strings.LastIndex(s, marker); idx >= 0 {
		tail := s[idx:]
		if potentialTokenPrefix(tail) {
			d.pending = tail
			s = s[:idx]
		}
		return s
	}
	// Buffer a trailing prefix of the marker ("_", "__", "__W", "__WE") so a
	// token split at the marker boundary is never emitted partially.
	for i := len(marker) - 1; i >= 1; i-- {
		if strings.HasSuffix(s, marker[:i]) {
			d.pending = s[len(s)-i:]
			s = s[:len(s)-i]
			break
		}
	}
	return s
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

func potentialTokenPrefix(s string) bool {
	if !strings.HasPrefix(s, "__WE_") || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	if len(s) > len("__WE_") && strings.HasSuffix(s, "__") {
		return false
	}
	return true
}

// EOF: "engine.go"
