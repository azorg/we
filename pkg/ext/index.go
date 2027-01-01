// File: "index.go"

package ext

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const indexContractVersion = 1

var (
	indexIDRe        = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	indexExtensionRe = regexp.MustCompile(`^[a-z0-9+]{1,16}$`)
)

// indexActions lists the index provider contract operations in stable order.
var indexActions = []string{"build", "query", "status"}

// IndexDecl is the validated index provider declaration from provides.index.
type IndexDecl struct {
	ID        string
	Contract  int
	Languages map[string][]string
	Kinds     []string
	Actions   []string
}

// ValidIndexID reports whether id is a valid index provider identifier.
func ValidIndexID(id string) bool {
	return indexIDRe.MatchString(id)
}

// ManifestIndexDecl parses and validates the provides.index declaration.
// It returns (decl, true, nil) when present and declared, (zero, false, nil)
// when absent, and an error with a safe English message when invalid.
func ManifestIndexDecl(m Manifest) (IndexDecl, bool, error) {
	raw, ok := m.Provides["index"]
	if !ok || raw == nil {
		return IndexDecl{}, false, nil
	}
	entry, ok := raw.(map[string]any)
	if !ok {
		return IndexDecl{}, true, errors.New("declaration must be a map")
	}
	decl := IndexDecl{Contract: indexContractVersion}
	id, _ := entry["id"].(string)
	id = strings.TrimSpace(id)
	if !ValidIndexID(id) {
		return IndexDecl{}, true, errors.New("id must match ^[a-z][a-z0-9-]{0,63}$")
	}
	decl.ID = id
	contractRaw, hasContract := entry["contract"]
	if !hasContract || contractRaw == nil {
		return IndexDecl{}, true, errors.New("contract is required (want 1)")
	}
	contract, ok := wholeNumber(contractRaw)
	if !ok || contract != indexContractVersion {
		return IndexDecl{}, true, fmt.Errorf("contract must be %d", indexContractVersion)
	}
	decl.Contract = contract
	languages, err := indexLanguages(entry["languages"])
	if err != nil {
		return IndexDecl{}, true, err
	}
	decl.Languages = languages
	kinds, err := indexStringList(entry["kinds"], "kinds")
	if err != nil {
		return IndexDecl{}, true, err
	}
	decl.Kinds = kinds
	actions, err := indexActionList(entry["actions"])
	if err != nil {
		return IndexDecl{}, true, err
	}
	decl.Actions = actions
	return decl, true, nil
}

// wholeNumber converts a decoded YAML/JSON numeric value to an int when it is
// a whole number within the int range.
func wholeNumber(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int8:
		return int(x), true
	case int16:
		return int(x), true
	case int32:
		return int(x), true
	case int64:
		if int64(int(x)) != x {
			return 0, false
		}
		return int(x), true
	case uint:
		// #nosec G115 -- round-trip check ensures the value fits in int
		return int(x), uint(int(x)) == x
	case uint8:
		return int(x), true
	case uint16:
		return int(x), true
	case uint32:
		// #nosec G115 -- 32-bit value always fits in int
		return int(x), int64(int(x)) == int64(x)
	case uint64:
		// #nosec G115 -- round-trip check ensures the value fits in int
		if uint64(int(x)) != x {
			return 0, false
		}
		// #nosec G115 -- round-trip check ensures the value fits in int
		return int(x), true
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f > math.MaxInt32 || f < math.MinInt32 {
			return 0, false
		}
		return int(f), true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || x != math.Trunc(x) || x > math.MaxInt32 || x < math.MinInt32 {
			return 0, false
		}
		return int(x), true
	case json.Number:
		n, err := strconv.ParseInt(string(x), 10, 64)
		if err != nil {
			return 0, false
		}
		return int(n), int64(int(n)) == n
	default:
		return 0, false
	}
}

// indexStringValue extracts one trimmed string from a list item.
func indexStringValue(v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(s), true
}

// indexLanguages validates the languages map name to lowercase extensions.
func indexLanguages(raw any) (map[string][]string, error) {
	if raw == nil {
		return nil, errors.New("languages is required")
	}
	entries, ok := raw.(map[string]any)
	if !ok || len(entries) == 0 {
		return nil, errors.New("languages must be a non-empty map")
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make(map[string][]string, len(entries))
	for _, name := range names {
		if !indexIDRe.MatchString(name) {
			return nil, errors.New("language name must match ^[a-z][a-z0-9-]{0,63}$")
		}
		exts, err := indexExtensionList(entries[name])
		if err != nil {
			return nil, err
		}
		out[name] = exts
	}
	return out, nil
}

// indexExtensionList validates a non-empty extension list.
func indexExtensionList(raw any) ([]string, error) {
	var items []any
	switch x := raw.(type) {
	case []string:
		items = make([]any, 0, len(x))
		for _, s := range x {
			items = append(items, s)
		}
	case []any:
		items = x
	default:
		return nil, errors.New("language extensions must be a non-empty list")
	}
	if len(items) == 0 {
		return nil, errors.New("language extensions must be a non-empty list")
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		ext, ok := indexStringValue(item)
		if !ok || !indexExtensionRe.MatchString(ext) {
			return nil, errors.New("extension must match ^[a-z0-9+]{1,16}$")
		}
		out = append(out, ext)
	}
	return out, nil
}

// indexStringList validates an optional list of non-empty strings.
func indexStringList(raw any, field string) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	var items []any
	switch x := raw.(type) {
	case []string:
		items = make([]any, 0, len(x))
		for _, s := range x {
			items = append(items, s)
		}
	case []any:
		items = x
	default:
		return nil, fmt.Errorf("%s must be a list", field)
	}
	out := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		s, ok := indexStringValue(item)
		if !ok || s == "" {
			return nil, fmt.Errorf("%s entries must be non-empty strings", field)
		}
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, nil
}

// indexActionList validates the supported actions subset build|query|status.
func indexActionList(raw any) ([]string, error) {
	list, err := indexStringList(raw, "actions")
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errors.New("actions must be a non-empty list of build, query or status")
	}
	for _, action := range list {
		if action != "build" && action != "query" && action != "status" {
			return nil, errors.New("actions must be a subset of build, query, status")
		}
	}
	return list, nil
}

// luaIndexRegister implements we.index.register(decl).
func (r *LuaRuntime) luaIndexRegister(L *lua.LState) int {
	if r.man.Permissions["index"] != true {
		L.RaiseError("index.register: permission index is required")
		return 0
	}
	value := L.Get(1)
	tbl, ok := value.(*lua.LTable)
	if !ok || value == lua.LNil {
		L.RaiseError("index.register: declaration table is required")
		return 0
	}
	id := strings.TrimSpace(lua.LVAsString(tbl.RawGetString("id")))
	if !ValidIndexID(id) {
		L.RaiseError("index.register: invalid provider id")
		return 0
	}
	if r.indexID != "" {
		L.RaiseError("index.register: index provider already registered")
		return 0
	}
	contract := indexContractVersion
	if cv := tbl.RawGetString("contract"); cv != nil && cv != lua.LNil {
		num, ok := cv.(lua.LNumber)
		f := float64(num)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || int(f) != indexContractVersion {
			L.RaiseError("index.register: contract must be 1")
			return 0
		}
		contract = int(f)
	}
	handlers := map[string]lua.LValue{}
	for _, op := range indexActions {
		hv := tbl.RawGetString(op)
		if hv == nil || hv == lua.LNil {
			continue
		}
		fn, ok := hv.(*lua.LFunction)
		if !ok {
			L.RaiseError("index.register: %s handler must be a function", op)
			return 0
		}
		handlers[op] = fn
	}
	if len(handlers) == 0 {
		L.RaiseError("index.register: at least one of build, query, status handler is required")
		return 0
	}
	r.indexID = id
	r.indexContract = contract
	r.indexHandlers = handlers
	L.Push(lua.LTrue)
	return 1
}

// indexTimeout returns the budget of one index provider operation.
func (r *LuaRuntime) indexTimeout() time.Duration {
	if r.opts.IndexTimeout > 0 {
		return r.opts.IndexTimeout
	}
	return DefaultIndexTimeout
}

// luaIndexInvoke calls a registered index operation with the argument table.
func (r *LuaRuntime) luaIndexInvoke(ctx context.Context, op string, args map[string]any) (json.RawMessage, error) {
	if r.man.Permissions["index"] != true {
		return nil, errors.New("index: permission index is required")
	}
	if r.opts.IndexGrant == nil || !r.opts.IndexGrant() {
		return nil, errors.New("index: permission denied")
	}
	fn, ok := r.indexHandlers[op]
	if !ok || fn == nil {
		return nil, fmt.Errorf("lua: index operation %q is not registered", op)
	}
	v, err := r.callFunctionWithTimeout(ctx, r.indexTimeout(), fn, []lua.LValue{goToLua(r.L, args, 0)}, 1)
	if err != nil {
		return nil, err
	}
	return r.marshalResult(v)
}

// IndexRegistration returns the registered index provider id, contract version
// and sorted operation names; id is empty when nothing is registered.
func (r *LuaRuntime) IndexRegistration() (string, int, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.indexID == "" {
		return "", 0, nil
	}
	actions := make([]string, 0, len(r.indexHandlers))
	for op := range r.indexHandlers {
		actions = append(actions, op)
	}
	sort.Strings(actions)
	return r.indexID, r.indexContract, actions
}

// EOF: "index.go"
