// File: "policy.go"

package redact

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
)

// Policy returns the configured base redaction policy.
func (e *Engine) Policy() Policy {
	if e == nil {
		return PolicyAsk
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return NormalizePolicy(string(e.policy))
}

// SetPolicy updates the configured base redaction policy.
func (e *Engine) SetPolicy(p Policy) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.policy = NormalizePolicy(string(p))
}

// EffectivePolicy returns the active session override or the base policy.
func (e *Engine) EffectivePolicy() Policy {
	if e == nil {
		return PolicyAsk
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.sessionPolicy != "" {
		return NormalizePolicy(string(e.sessionPolicy))
	}
	return NormalizePolicy(string(e.policy))
}

// SessionPolicy returns the active session override policy or "".
func (e *Engine) SessionPolicy() Policy {
	if e == nil {
		return ""
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if strings.TrimSpace(string(e.sessionPolicy)) == "" {
		return ""
	}
	return NormalizePolicy(string(e.sessionPolicy))
}

// SetSessionPolicy overrides the effective policy for the current session.
// An empty value clears the override and restores the base policy.
func (e *Engine) SetSessionPolicy(p Policy) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if strings.TrimSpace(string(p)) == "" {
		e.sessionPolicy = ""
		return
	}
	e.sessionPolicy = NormalizePolicy(string(p))
}

// RememberDecision records a per-value mask/send decision for the session so
// the same value is not asked about repeatedly. Only a digest is stored.
func (e *Engine) RememberDecision(value, decision string) {
	if e == nil || value == "" || decision == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.decisions == nil {
		e.decisions = map[string]string{}
	}
	e.decisions[decisionKey(value)] = decision
}

// Decision returns the remembered session decision for value or "".
func (e *Engine) Decision(value string) string {
	if e == nil || value == "" {
		return ""
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.decisions == nil {
		return ""
	}
	return e.decisions[decisionKey(value)]
}

func decisionKey(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:16])
}

// MaskExplicitForProvider masks only explicit inline markers and configured
// tags, decodes escaped markers, and leaves automatic candidates untouched.
func (e *Engine) MaskExplicitForProvider(text string) string {
	if e == nil || text == "" {
		return text
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return text
	}
	masked := e.maskExplicitLocked(text)
	return decodeEscapes(masked, e.markers)
}

func (e *Engine) maskExplicitLocked(text string) string {
	if text == "" {
		return text
	}
	e.active = text
	text = e.applyMarkers(text)
	custom := make([]string, 0, len(e.tags))
	for value := range e.tags {
		custom = append(custom, value)
	}
	sort.Slice(custom, func(i, j int) bool { return len(custom[i]) > len(custom[j]) })
	for _, value := range custom {
		if value == "" {
			continue
		}
		text = strings.ReplaceAll(text, value, e.tokenFor(value, e.tags[value]))
	}
	return text
}

// ScanCandidates returns automatic redaction candidates found in text using
// the safe candidate policy (workspace paths, public URLs/domains and code
// identifiers are not candidates). Explicit markers/tags are expected to have
// been processed separately.
func (e *Engine) ScanCandidates(text string) []Candidate {
	if e == nil || text == "" {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return nil
	}
	spans := e.candidateSpansLocked(text)
	out := make([]Candidate, 0, len(spans))
	for _, sp := range spans {
		out = append(out, Candidate{Kind: sp.kind, Value: sp.value, Start: sp.start, End: sp.end})
	}
	return out
}

// MaskCandidates masks all automatic candidates in text, leaving explicit
// markers untouched (they are handled by MaskExplicitForProvider).
func (e *Engine) MaskCandidates(text string) string {
	return e.MaskCandidatesWhere(text, nil)
}

// MaskCandidatesWhere masks automatic candidates for which include returns
// true (nil include masks all candidates). Explicit markers are untouched.
func (e *Engine) MaskCandidatesWhere(text string, include func(Candidate) bool) string {
	if e == nil || text == "" {
		return text
	}
	e.mu.Lock()
	if !e.enabled {
		e.mu.Unlock()
		return text
	}
	spans := e.candidateSpansLocked(text)
	e.mu.Unlock()
	if len(spans) == 0 {
		return text
	}
	// Evaluate the caller predicate without holding the engine lock so it may
	// safely query engine state (for example session decisions).
	selected := make([]bool, len(spans))
	for i, sp := range spans {
		if include == nil {
			selected[i] = true
			continue
		}
		selected[i] = include(Candidate{Kind: sp.kind, Value: sp.value, Start: sp.start, End: sp.end})
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return text
	}
	var b strings.Builder
	pos := 0
	for i, sp := range spans {
		if sp.start < pos || !selected[i] {
			continue
		}
		b.WriteString(text[pos:sp.start])
		b.WriteString(e.tokenFor(sp.value, sp.kind))
		pos = sp.end
	}
	b.WriteString(text[pos:])
	return b.String()
}

// SetWorkspace updates the canonical session workspace used to exempt
// operational paths from redaction candidates.
func (e *Engine) SetWorkspace(workspace string) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.workspace = strings.TrimSpace(workspace)
}

type candidateSpan struct {
	start int
	end   int
	value string
	kind  string
}

func (e *Engine) maskCandidatesLocked(text string) string {
	spans := e.candidateSpansLocked(text)
	if len(spans) == 0 {
		return text
	}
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

func (e *Engine) candidateSpansLocked(text string) []candidateSpan {
	if text == "" {
		return nil
	}
	protected := e.protectedIntervals(text)
	protected = append(protected, workspaceIntervals(text, e.workspace)...)
	var spans []candidateSpan
	for _, p := range defaultPatterns {
		if len(e.entities) > 0 && !e.entities[p.kind] {
			continue
		}
		// Public domains are operational context by default; only URLs with
		// sensitive components are automatic candidates.
		if p.kind == "DOMAIN" {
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
			if p.kind == "URL" && !sensitiveURL(value) {
				continue
			}
			if p.kind == "USER" && end < len(text) {
				switch text[end] {
				case '.', '/', '\\', '-', ':':
					continue
				}
			}
			if p.kind == "PATH" && pathInsideWorkspace(value, e.workspace) {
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
			spans = append(spans, candidateSpan{start: start, end: end, value: value, kind: p.kind})
		}
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].start != spans[j].start {
			return spans[i].start < spans[j].start
		}
		return spans[i].end > spans[j].end
	})
	// Drop overlaps: prefer longer span, then earlier start.
	out := spans[:0]
	pos := 0
	for _, sp := range spans {
		if sp.start < pos {
			continue
		}
		out = append(out, sp)
		pos = sp.end
	}
	return out
}

func sensitiveURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.User != nil {
		return true
	}
	if u.RawQuery != "" {
		for _, part := range strings.Split(u.RawQuery, "&") {
			key, _, _ := strings.Cut(part, "=")
			if secretQueryKey(key) {
				return true
			}
		}
	}
	if u.Fragment != "" {
		lower := strings.ToLower(u.Fragment)
		if strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "key=") || strings.Contains(lower, "signature=") {
			return true
		}
	}
	return false
}

func secretQueryKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return false
	}
	for _, word := range []string{"token", "secret", "password", "passwd", "pass", "apikey", "api_key", "api-key", "access_key", "accesskey", "private_key", "signature", "sig", "session", "credential", "auth"} {
		if strings.Contains(key, word) {
			return true
		}
	}
	return false
}

func workspaceIntervals(text, workspace string) []interval {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" || text == "" {
		return nil
	}
	values := []string{workspace}
	if abs, err := filepath.Abs(workspace); err == nil {
		if abs != workspace {
			values = append(values, abs)
		}
	}
	var out []interval
	for _, value := range values {
		value = filepath.Clean(value)
		if value == "" || value == "." || value == string(filepath.Separator) {
			continue
		}
		offset := 0
		for {
			idx := strings.Index(text[offset:], value)
			if idx < 0 {
				break
			}
			start := offset + idx
			out = append(out, interval{start: start, end: start + len(value)})
			offset = start + len(value)
		}
	}
	return out
}

func pathInsideWorkspace(value, workspace string) bool {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" || value == "" {
		return false
	}
	wsAbs, err := filepath.Abs(workspace)
	if err != nil {
		return false
	}
	wsAbs = filepath.Clean(wsAbs)
	value = strings.TrimPrefix(value, "~/")
	if strings.HasPrefix(value, "/") {
		if !filepath.IsAbs(value) {
			return false
		}
		val := filepath.Clean(value)
		if val == wsAbs {
			return true
		}
		rel, err := filepath.Rel(wsAbs, val)
		if err != nil {
			return false
		}
		return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	if len(value) >= 3 && value[1] == ':' && (value[2] == '\\' || value[2] == '/') {
		val := filepath.Clean(value)
		if len(wsAbs) == len(val) {
			return strings.EqualFold(wsAbs, val)
		}
		return strings.HasPrefix(strings.ToLower(val), strings.ToLower(wsAbs)+string(filepath.Separator))
	}
	return false
}

// EOF: "policy.go"
