// File: "ext_index.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/azorg/we/internal/idxstore"
	"github.com/azorg/we/internal/idxsvc"
	"github.com/azorg/we/pkg/ext"
)

// extIndexProvider adapts one index provider registered by a Lua extension to
// the idxsvc.Provider contract. It is created only after the manifest
// declaration and the runtime registration agree, so Call never reaches an
// undeclared operation.
type extIndexProvider struct {
	decl idxsvc.Decl
	rt   extToolRuntime
	ops  map[string]bool
}

// Decl returns a copy of the validated provider declaration.
func (p *extIndexProvider) Decl() idxsvc.Decl {
	if p == nil {
		return idxsvc.Decl{}
	}
	return cloneIndexDecl(p.decl)
}

// Call runs one index contract operation through the extension runtime and
// returns the raw JSON reply. An operation outside the validated set is
// rejected before reaching the runtime.
func (p *extIndexProvider) Call(ctx context.Context, op string, params map[string]any) (json.RawMessage, error) {
	if p == nil || p.rt == nil {
		return nil, fmt.Errorf("%w: index provider is not available", idxsvc.ErrNoProvider)
	}
	op = strings.TrimSpace(op)
	if !p.ops[op] {
		return nil, fmt.Errorf("%w: operation %q is not declared", idxsvc.ErrInvalidAction, idxsvc.RedactText(op))
	}
	if op == "status" {
		ctx = idxstore.WithStatusProbe(ctx)
	}
	return p.rt.Invoke(ctx, "index:"+op, params)
}

// cloneIndexDecl returns a deep copy of one provider declaration.
func cloneIndexDecl(d idxsvc.Decl) idxsvc.Decl {
	out := d
	out.Languages = make(map[string][]string, len(d.Languages))
	for lang, exts := range d.Languages {
		out.Languages[lang] = append([]string(nil), exts...)
	}
	out.Kinds = append([]string(nil), d.Kinds...)
	out.Actions = append([]string(nil), d.Actions...)
	return out
}

// appendIndexWarning appends one safe index provider warning when the caller
// passed a warning sink.
func appendIndexWarning(warnings *[]string, message string) {
	if warnings == nil {
		return
	}
	*warnings = append(*warnings, message)
}

// indexProviderFromLua validates the manifest provides.index declaration
// against the index registration of one running Lua extension and returns the
// provider adapter. Every missing or mismatched piece fails closed: a safe
// warning naming the extension is appended and nil is returned, so a partial
// provider is never registered. An extension without provides.index yields
// nil without a warning.
func indexProviderFromLua(extName string, m ext.Manifest, lr *ext.LuaRuntime, rt extToolRuntime, warnings *[]string) *extIndexProvider {
	if lr == nil || rt == nil {
		return nil
	}
	decl, present, err := ext.ManifestIndexDecl(m)
	if err != nil {
		appendIndexWarning(warnings, fmt.Sprintf("extension %q index provider skipped: %v", extName, err))
		return nil
	}
	if !present {
		return nil
	}
	if granted, _ := m.Permissions["index"].(bool); !granted {
		appendIndexWarning(warnings, fmt.Sprintf("extension %q index provider skipped: permission index is required", extName))
		return nil
	}
	id, contract, registered := lr.IndexRegistration()
	if id == "" {
		appendIndexWarning(warnings, fmt.Sprintf("extension %q index provider %q skipped: runtime did not register an index provider", extName, decl.ID))
		return nil
	}
	if id != decl.ID {
		appendIndexWarning(warnings, fmt.Sprintf("extension %q index provider skipped: runtime id %q does not match declared id %q", extName, id, decl.ID))
		return nil
	}
	if contract != decl.Contract {
		appendIndexWarning(warnings, fmt.Sprintf("extension %q index provider %q skipped: runtime contract %d does not match declared contract %d", extName, decl.ID, contract, decl.Contract))
		return nil
	}
	ops := make(map[string]bool, len(registered))
	for _, op := range registered {
		ops[strings.TrimSpace(op)] = true
	}
	declared := make(map[string]bool, len(decl.Actions))
	for _, action := range decl.Actions {
		action = strings.TrimSpace(action)
		declared[action] = true
		if !ops[action] {
			appendIndexWarning(warnings, fmt.Sprintf("extension %q index provider %q skipped: declared action %q is not registered by the runtime", extName, decl.ID, action))
			return nil
		}
	}
	for op := range ops {
		if !declared[op] {
			appendIndexWarning(warnings, fmt.Sprintf("extension %q index provider %q skipped: runtime registers undeclared action %q", extName, decl.ID, op))
			return nil
		}
	}
	return &extIndexProvider{
		decl: cloneIndexDecl(idxsvc.Decl{
			ID:        decl.ID,
			Contract:  decl.Contract,
			Languages: decl.Languages,
			Kinds:     decl.Kinds,
			Actions:   decl.Actions,
		}),
		rt:  rt,
		ops: ops,
	}
}

// registerIndexProvider adds one provider to the facade registry. A provider
// disabled by configuration is registered disabled (never selected) and does
// not conflict with enabled providers. A rejected provider (duplicate id,
// coverage conflict, invalid declaration) is reported as a safe warning
// naming the extension; the facade error text is safe.
func registerIndexProvider(reg *idxsvc.Registry, p idxsvc.Provider, extName string, disabled bool, warnings *[]string) {
	if reg == nil || p == nil {
		return
	}
	var err error
	if disabled {
		err = reg.AddDisabled(p)
	} else {
		err = reg.Add(p)
	}
	if err != nil {
		appendIndexWarning(warnings, fmt.Sprintf("extension %q index provider %q skipped: %v", extName, p.Decl().ID, err))
	}
}

// IndexRegistry returns the index provider registry attached to the host, or
// nil when no extension load created one.
func (h *extHost) IndexRegistry() *idxsvc.Registry {
	if h == nil {
		return nil
	}
	h.indexMu.Lock()
	defer h.indexMu.Unlock()
	return h.indexRegistry
}

// setIndexRegistry attaches one index provider registry to the host.
func (h *extHost) setIndexRegistry(reg *idxsvc.Registry) {
	if h == nil {
		return
	}
	h.indexMu.Lock()
	h.indexRegistry = reg
	h.indexMu.Unlock()
}

// EOF: "ext_index.go"
