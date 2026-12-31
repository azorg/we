// File: "registry.go"

package idxsvc

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

// Registry holds the registered index providers and explicit selection
// configuration (priority, enable/disable, revocation, workspace root).
type Registry struct {
	mu       sync.RWMutex
	opts     Options
	explicit Options
	entries  map[string]*entry
	priority []string
	root     string
}

// entry is one registered provider with its validated declaration.
type entry struct {
	provider Provider
	decl     Decl
	enabled  bool
	revoked  bool
}

// NewRegistry creates an empty registry with defaulted options.
func NewRegistry(opts Options) *Registry {
	return &Registry{
		opts:     opts.withDefaults(),
		explicit: opts.explicit(),
		entries:  make(map[string]*entry),
	}
}

// options returns the effective options of the registry.
func (r *Registry) options() Options {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.opts
}

// budgets returns the per-provider and total call budgets of one action. The
// build action uses only explicitly configured budgets so a long build never
// inherits the short default fan-out timeouts of interactive actions; zero
// means no facade-imposed deadline.
func (r *Registry) budgets(action string) (provider, total time.Duration) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if action == "build" {
		provider = r.opts.BuildTimeout
		if provider <= 0 {
			provider = r.explicit.ProviderTimeout
		}
		return provider, r.explicit.TotalTimeout
	}
	return r.opts.ProviderTimeout, r.opts.TotalTimeout
}

// Add validates and registers a provider. Duplicate ids, invalid
// declarations, the provider limit and ambiguous coverage conflicts with an
// enabled provider are rejected without registering anything.
func (r *Registry) Add(p Provider) error {
	return r.add(p, true)
}

// AddDisabled validates and registers a provider that stays disabled until
// explicitly enabled. It applies the same declaration, duplicate id and
// provider limit checks as Add, but coverage overlaps never block it: a
// provider disabled by configuration is the explicit way to resolve a
// conflict, so disabled entries never conflict with enabled or disabled ones.
func (r *Registry) AddDisabled(p Provider) error {
	return r.add(p, false)
}

// add validates and registers one provider with the given initial state.
func (r *Registry) add(p Provider, enabled bool) error {
	if p == nil {
		return fmt.Errorf("%w: nil provider", ErrInvalidArgument)
	}
	decl := p.Decl()
	if err := validateDecl(decl); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidArgument, err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.entries[decl.ID]; ok {
		return fmt.Errorf("%w: provider %q already registered", ErrInvalidArgument, decl.ID)
	}
	if len(r.entries) >= r.opts.MaxProviders {
		return fmt.Errorf("%w: provider limit %d reached", ErrInvalidArgument, r.opts.MaxProviders)
	}
	if enabled {
		for _, id := range sortedIDs(r.entries) {
			other := r.entries[id]
			if !other.enabled || other.revoked {
				continue
			}
			if conflict := conflictBetween(decl, other.decl); conflict != nil {
				return conflict
			}
		}
	}
	r.entries[decl.ID] = &entry{provider: p, decl: decl, enabled: enabled}
	return nil
}

// conflictBetween reports the first coverage overlap between two declarations.
func conflictBetween(a, b Decl) *ConflictError {
	langsA, extsA := coverageKeys(a)
	for _, lang := range langsA {
		if declaresLanguage(b, lang) {
			return &ConflictError{ID: a.ID, With: b.ID, Key: lang, Kind: "language"}
		}
	}
	for _, ext := range extsA {
		if declaresExtension(b, ext) {
			return &ConflictError{ID: a.ID, With: b.ID, Key: ext, Kind: "extension"}
		}
	}
	return nil
}

// Remove unregisters a provider by id.
func (r *Registry) Remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.entries, id)
	kept := r.priority[:0]
	for _, pid := range r.priority {
		if pid != id {
			kept = append(kept, pid)
		}
	}
	r.priority = kept
}

// SetEnabled enables or disables a provider; unknown ids are ignored.
func (r *Registry) SetEnabled(id string, enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.entries[id]; ok {
		e.enabled = enabled
	}
}

// SetEnabledChecked enables or disables a provider and reports a coverage
// conflict instead of enabling a provider that overlaps an enabled sibling.
// Unknown ids are ignored. On conflict the provider stays disabled and the
// conflict error names both providers.
func (r *Registry) SetEnabledChecked(id string, enabled bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entries[id]
	if !ok {
		return nil
	}
	if !enabled {
		e.enabled = false
		return nil
	}
	if e.enabled {
		return nil
	}
	for _, otherID := range sortedIDs(r.entries) {
		if otherID == id {
			continue
		}
		other := r.entries[otherID]
		if !other.enabled || other.revoked {
			continue
		}
		if conflict := conflictBetween(e.decl, other.decl); conflict != nil {
			return conflict
		}
	}
	e.enabled = true
	return nil
}

// SetRevoked revokes or restores a provider grant; unknown ids are ignored.
func (r *Registry) SetRevoked(id string, revoked bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.entries[id]; ok {
		e.revoked = revoked
	}
}

// SetPriority sets the explicit provider preference order. The order never
// depends on provider registration or extension load order.
func (r *Registry) SetPriority(ids []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.priority = append([]string(nil), ids...)
}

// SetRoot sets the workspace root passed to provider calls.
func (r *Registry) SetRoot(root string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.root = root
}

// IDs returns the registered provider ids in ascending order.
func (r *Registry) IDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return sortedIDs(r.entries)
}

// Decls returns the registered provider declarations ordered by id.
func (r *Registry) Decls() []Decl {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Decl, 0, len(r.entries))
	for _, id := range sortedIDs(r.entries) {
		out = append(out, r.entries[id].decl)
	}
	return out
}

// HasActive reports whether at least one enabled, non-revoked provider exists.
func (r *Registry) HasActive() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, e := range r.entries {
		if e.enabled && !e.revoked {
			return true
		}
	}
	return false
}

// Select returns the providers matching a contract operation and filters in
// deterministic order (explicit priority first, then id ascending), together
// with selection diagnostics. Disabled and revoked providers are excluded;
// they are reported when explicitly requested by the Provider filter.
func (r *Registry) Select(op string, f Filters) ([]Provider, []Diagnostic) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !contractOps[op] {
		return nil, []Diagnostic{{Code: "invalid-op", Message: fmt.Sprintf("unknown contract operation %q", op)}}
	}
	f.Provider = strings.TrimSpace(f.Provider)
	f.Language = strings.TrimSpace(f.Language)
	f.Path = strings.TrimSpace(f.Path)

	var explicit *entry
	if f.Provider != "" {
		e, ok := r.entries[f.Provider]
		if !ok {
			return nil, []Diagnostic{{Provider: f.Provider, Code: "unknown-provider", Message: "provider is not registered"}}
		}
		if e.revoked {
			return nil, []Diagnostic{{Provider: f.Provider, Code: "provider-revoked", Message: "provider grant is revoked"}}
		}
		if !e.enabled {
			return nil, []Diagnostic{{Provider: f.Provider, Code: "provider-disabled", Message: "provider is disabled"}}
		}
		explicit = e
	}

	active := make([]*entry, 0, len(r.entries))
	for _, id := range sortedIDs(r.entries) {
		e := r.entries[id]
		if e.enabled && !e.revoked {
			active = append(active, e)
		}
	}

	if f.Language != "" && !anyDecl(active, func(d Decl) bool { return declaresLanguage(d, f.Language) }) {
		return nil, []Diagnostic{{Code: "unsupported-language",
			Message: fmt.Sprintf("language %q is not provided by any index provider", RedactText(f.Language))}}
	}
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(f.Path), "."))
	if ext != "" && !anyDecl(active, func(d Decl) bool { return declaresExtension(d, ext) }) {
		return nil, []Diagnostic{{Code: "unsupported-language",
			Message: fmt.Sprintf("file extension %q is not provided by any index provider", ext)}}
	}

	conflicts := conflictIDs(active)
	candidates := active
	if explicit != nil {
		candidates = []*entry{explicit}
	}
	var diags []Diagnostic
	selected := make(map[string]*entry)
	for _, e := range candidates {
		id := e.decl.ID
		if f.Language != "" && !declaresLanguage(e.decl, f.Language) {
			if explicit != nil {
				diags = append(diags, Diagnostic{Provider: id, Code: "unsupported-language",
					Message: fmt.Sprintf("language %q is not declared by provider", RedactText(f.Language))})
			}
			continue
		}
		if ext != "" && !declaresExtension(e.decl, ext) {
			if explicit != nil {
				diags = append(diags, Diagnostic{Provider: id, Code: "unsupported-language",
					Message: fmt.Sprintf("file extension %q is not declared by provider", ext)})
			}
			continue
		}
		if !supportsOp(e.decl, op) {
			if explicit != nil {
				diags = append(diags, Diagnostic{Provider: id, Code: "unsupported-action",
					Message: fmt.Sprintf("provider does not support operation %q", op)})
			}
			continue
		}
		if with, ok := conflicts[id]; ok {
			diags = append(diags, Diagnostic{Provider: id, Code: "coverage-conflict",
				Message: fmt.Sprintf("coverage overlaps with provider %q", with)})
			continue
		}
		selected[id] = e
	}

	out := make([]Provider, 0, len(selected))
	appended := make(map[string]bool, len(selected))
	for _, pid := range r.priority {
		if e, ok := selected[pid]; ok && !appended[pid] {
			out = append(out, e.provider)
			appended[pid] = true
		}
	}
	for _, id := range sortedIDs(selected) {
		if !appended[id] {
			out = append(out, selected[id].provider)
			appended[id] = true
		}
	}
	return out, diags
}

// anyDecl reports whether any entry declaration satisfies pred.
func anyDecl(entries []*entry, pred func(Decl) bool) bool {
	for _, e := range entries {
		if pred(e.decl) {
			return true
		}
	}
	return false
}

// conflictIDs maps each provider id whose coverage overlaps another active
// provider to the id of the first overlapping sibling.
func conflictIDs(entries []*entry) map[string]string {
	out := make(map[string]string)
	for i := 0; i < len(entries); i++ {
		for j := i + 1; j < len(entries); j++ {
			a, b := entries[i].decl, entries[j].decl
			if lang, ok := overlapLang(a, b); ok {
				recordConflict(out, a.ID, b.ID, lang)
				continue
			}
			if ext, ok := overlapExt(a, b); ok {
				recordConflict(out, a.ID, b.ID, ext)
			}
		}
	}
	return out
}

// recordConflict stores the overlap for both providers if not yet recorded.
func recordConflict(out map[string]string, a, b, key string) {
	if _, ok := out[a]; !ok {
		out[a] = b + " (" + key + ")"
	}
	if _, ok := out[b]; !ok {
		out[b] = a + " (" + key + ")"
	}
}

// overlapLang returns the first shared language name of two declarations.
func overlapLang(a, b Decl) (string, bool) {
	langs, _ := coverageKeys(a)
	for _, lang := range langs {
		if declaresLanguage(b, lang) {
			return lang, true
		}
	}
	return "", false
}

// overlapExt returns the first shared file extension of two declarations.
func overlapExt(a, b Decl) (string, bool) {
	_, exts := coverageKeys(a)
	for _, ext := range exts {
		if declaresExtension(b, ext) {
			return ext, true
		}
	}
	return "", false
}

// sortedIDs returns the sorted keys of the entry map.
func sortedIDs(m map[string]*entry) []string {
	out := make([]string, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// sortedKeys returns the sorted language names of a declaration mapping.
func sortedKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// EOF: "registry.go"
