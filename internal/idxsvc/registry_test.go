// File: "registry_test.go"

package idxsvc

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestNewRegistryDefaults checks zero-option defaulting.
func TestNewRegistryDefaults(t *testing.T) {
	reg := NewRegistry(Options{})
	opts := reg.options()
	if opts.MaxRecordBytes != 4096 || opts.MaxRecordsPerProvider != 200000 ||
		opts.MaxProviders != 64 || opts.ProviderTimeout != 30*time.Second || opts.TotalTimeout != 60*time.Second {
		t.Fatalf("unexpected defaults: %+v", opts)
	}
	custom := NewRegistry(Options{
		MaxRecordBytes: 10, MaxRecordsPerProvider: 11, MaxProviders: 12,
		ProviderTimeout: time.Second, TotalTimeout: 2 * time.Second,
	}).options()
	if custom.MaxRecordBytes != 10 || custom.MaxRecordsPerProvider != 11 || custom.MaxProviders != 12 ||
		custom.ProviderTimeout != time.Second || custom.TotalTimeout != 2*time.Second {
		t.Fatalf("custom options lost: %+v", custom)
	}
	neg := NewRegistry(Options{MaxRecordBytes: -1, ProviderTimeout: -time.Second}).options()
	if neg.MaxRecordBytes != 4096 || neg.ProviderTimeout != 30*time.Second {
		t.Fatalf("negative options not defaulted: %+v", neg)
	}
}

// TestRegistryAddInvalidDecl checks fail-closed declaration validation.
func TestRegistryAddInvalidDecl(t *testing.T) {
	if err := NewRegistry(Options{}).Add(nil); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("nil provider err = %v", err)
	}
	bad := []Decl{
		{ID: "Bad", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		{ID: "good", Contract: 2, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		{ID: "good", Contract: 1, Languages: nil, Kinds: []string{"function"}, Actions: []string{"query"}},
		{ID: "good", Contract: 1, Languages: map[string][]string{"Go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		{ID: "good", Contract: 1, Languages: map[string][]string{"go": {}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		{ID: "good", Contract: 1, Languages: map[string][]string{"go": {"GO"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		{ID: "good", Contract: 1, Languages: map[string][]string{"c": {"h"}, "cpp": {"h"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		{ID: "good", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: nil, Actions: []string{"query"}},
		{ID: "good", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"Function"}, Actions: []string{"query"}},
		{ID: "good", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"function"}, Actions: nil},
		{ID: "good", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"search"}},
		{ID: "good", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"query", "query"}},
	}
	for i, decl := range bad {
		reg := NewRegistry(Options{})
		err := reg.Add(&fakeProvider{decl: decl})
		if !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("case %d: err = %v, want ErrInvalidArgument", i, err)
		}
		if len(reg.IDs()) != 0 {
			t.Fatalf("case %d: invalid provider registered", i)
		}
	}
}

// TestRegistryAddDuplicateAndLimit checks duplicate ids and the provider cap.
func TestRegistryAddDuplicateAndLimit(t *testing.T) {
	reg := NewRegistry(Options{MaxProviders: 2})
	if err := reg.Add(&fakeProvider{decl: goDecl("go-idx")}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := reg.Add(&fakeProvider{decl: goDecl("go-idx")}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("duplicate err = %v", err)
	}
	if err := reg.Add(&fakeProvider{decl: luaDecl("lua-idx")}); err != nil {
		t.Fatalf("Add second: %v", err)
	}
	if err := reg.Add(&fakeProvider{decl: testDecl("py-idx", map[string][]string{"python": {"py"}})}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("limit err = %v", err)
	}
	if got := reg.IDs(); !reflect.DeepEqual(got, []string{"go-idx", "lua-idx"}) {
		t.Fatalf("IDs = %v", got)
	}
}

// TestRegistryConflictLanguage checks language coverage conflicts.
func TestRegistryConflictLanguage(t *testing.T) {
	reg := NewRegistry(Options{})
	if err := reg.Add(&fakeProvider{decl: testDecl("a-idx", map[string][]string{"go": {"go"}})}); err != nil {
		t.Fatalf("Add a: %v", err)
	}
	err := reg.Add(&fakeProvider{decl: testDecl("b-idx", map[string][]string{"go": {"golang"}})})
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("err = %v, want *ConflictError", err)
	}
	if conflict.ID != "b-idx" || conflict.With != "a-idx" || conflict.Key != "go" || conflict.Kind != "language" {
		t.Fatalf("conflict = %+v", conflict)
	}
	if len(reg.IDs()) != 1 {
		t.Fatalf("conflicting provider registered: %v", reg.IDs())
	}
	if !strings.Contains(conflict.Error(), "b-idx") || !strings.Contains(conflict.Error(), "go") {
		t.Fatalf("conflict message = %q", conflict.Error())
	}
}

// TestRegistryConflictExtension checks extension coverage conflicts.
func TestRegistryConflictExtension(t *testing.T) {
	reg := NewRegistry(Options{})
	if err := reg.Add(&fakeProvider{decl: testDecl("a-idx", map[string][]string{"c": {"c", "h"}})}); err != nil {
		t.Fatalf("Add a: %v", err)
	}
	err := reg.Add(&fakeProvider{decl: testDecl("b-idx", map[string][]string{"cpp": {"h", "cpp"}})})
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("err = %v, want *ConflictError", err)
	}
	if conflict.ID != "b-idx" || conflict.With != "a-idx" || conflict.Key != "h" || conflict.Kind != "extension" {
		t.Fatalf("conflict = %+v", conflict)
	}
	if len(reg.Decls()) != 1 {
		t.Fatalf("conflicting provider registered: %v", reg.IDs())
	}
}

// TestRegistryConflictAllowsDisabledOverlap checks that disabled providers do
// not block registration and that a later overlap becomes a diagnostic.
func TestRegistryConflictAllowsDisabledOverlap(t *testing.T) {
	reg := NewRegistry(Options{})
	a := &fakeProvider{decl: goDecl("a-idx")}
	b := &fakeProvider{decl: goDecl("b-idx")}
	if err := reg.Add(a); err != nil {
		t.Fatalf("Add a: %v", err)
	}
	reg.SetEnabled("a-idx", false)
	if err := reg.Add(b); err != nil {
		t.Fatalf("Add b: %v", err)
	}
	if providers, _ := reg.Select("query", Filters{}); len(providers) != 1 || providers[0].Decl().ID != "b-idx" {
		t.Fatalf("disabled provider selected: %v", providerIDs(providers))
	}
	reg.SetEnabled("a-idx", true)
	providers, diags := reg.Select("query", Filters{})
	if len(providers) != 0 {
		t.Fatalf("conflicting providers selected: %v", providerIDs(providers))
	}
	assertDiag(t, diags, "coverage-conflict", "a-idx")
	assertDiag(t, diags, "coverage-conflict", "b-idx")
}

// TestRegistryRemoveEnableRevoke checks lifecycle mutations.
func TestRegistryRemoveEnableRevoke(t *testing.T) {
	reg := NewRegistry(Options{})
	a := &fakeProvider{decl: goDecl("go-idx")}
	b := &fakeProvider{decl: luaDecl("lua-idx")}
	if err := reg.Add(a); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := reg.Add(b); err != nil {
		t.Fatalf("Add: %v", err)
	}
	reg.SetPriority([]string{"lua-idx", "go-idx"})
	if providers, _ := reg.Select("query", Filters{}); !reflect.DeepEqual(providerIDs(providers), []string{"lua-idx", "go-idx"}) {
		t.Fatalf("priority order = %v", providerIDs(providers))
	}

	reg.SetEnabled("lua-idx", false)
	if providers, _ := reg.Select("query", Filters{}); !reflect.DeepEqual(providerIDs(providers), []string{"go-idx"}) {
		t.Fatalf("disabled filter = %v", providerIDs(providers))
	}
	if providers, diags := reg.Select("query", Filters{Provider: "lua-idx"}); len(providers) != 0 {
		t.Fatalf("disabled provider selected: %v", providerIDs(providers))
	} else {
		assertDiag(t, diags, "provider-disabled", "lua-idx")
	}
	reg.SetEnabled("lua-idx", true)

	reg.SetRevoked("lua-idx", true)
	if providers, _ := reg.Select("query", Filters{}); !reflect.DeepEqual(providerIDs(providers), []string{"go-idx"}) {
		t.Fatalf("revoked filter = %v", providerIDs(providers))
	}
	if providers, diags := reg.Select("query", Filters{Provider: "lua-idx"}); len(providers) != 0 {
		t.Fatalf("revoked provider selected: %v", providerIDs(providers))
	} else {
		assertDiag(t, diags, "provider-revoked", "lua-idx")
	}
	reg.SetRevoked("lua-idx", false)

	reg.Remove("lua-idx")
	if got := reg.IDs(); !reflect.DeepEqual(got, []string{"go-idx"}) {
		t.Fatalf("IDs after remove = %v", got)
	}
	reg.SetEnabled("missing", false)
	reg.SetRevoked("missing", true)
	reg.SetEnabled("go-idx", true)
	if _, diags := reg.Select("query", Filters{Provider: "lua-idx"}); len(diags) != 1 || diags[0].Code != "unknown-provider" {
		t.Fatalf("unknown provider diags = %+v", diags)
	}
}

// TestRegistryHasActive checks active-provider detection combinations.
func TestRegistryHasActive(t *testing.T) {
	reg := NewRegistry(Options{})
	if reg.HasActive() {
		t.Fatalf("empty registry reports active")
	}
	if err := reg.Add(&fakeProvider{decl: goDecl("go-idx")}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if !reg.HasActive() {
		t.Fatalf("registered provider not active")
	}
	reg.SetEnabled("go-idx", false)
	if reg.HasActive() {
		t.Fatalf("disabled provider active")
	}
	reg.SetEnabled("go-idx", true)
	reg.SetRevoked("go-idx", true)
	if reg.HasActive() {
		t.Fatalf("revoked provider active")
	}
	reg.SetRevoked("go-idx", false)
	if !reg.HasActive() {
		t.Fatalf("restored provider not active")
	}
	reg.Remove("go-idx")
	if reg.HasActive() {
		t.Fatalf("removed provider active")
	}
}

// TestRegistrySelectFilters checks operation and filter selection rules.
func TestRegistrySelectFilters(t *testing.T) {
	goP := &fakeProvider{decl: goDecl("go-idx")}
	queryOnly := &fakeProvider{decl: Decl{
		ID: "lua-idx", Contract: 1, Languages: map[string][]string{"lua": {"lua"}},
		Kinds: []string{"function"}, Actions: []string{"query"},
	}}
	reg := NewRegistry(Options{})
	if err := reg.Add(goP); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := reg.Add(queryOnly); err != nil {
		t.Fatalf("Add: %v", err)
	}

	if providers, _ := reg.Select("query", Filters{}); !reflect.DeepEqual(providerIDs(providers), []string{"go-idx", "lua-idx"}) {
		t.Fatalf("query selection = %v", providerIDs(providers))
	}
	if providers, _ := reg.Select("build", Filters{}); !reflect.DeepEqual(providerIDs(providers), []string{"go-idx"}) {
		t.Fatalf("build selection = %v", providerIDs(providers))
	}
	if providers, diags := reg.Select("build", Filters{Provider: "lua-idx"}); len(providers) != 0 {
		t.Fatalf("unsupported op selected: %v", providerIDs(providers))
	} else {
		assertDiag(t, diags, "unsupported-action", "lua-idx")
	}
	if providers, _ := reg.Select("query", Filters{Language: "lua"}); !reflect.DeepEqual(providerIDs(providers), []string{"lua-idx"}) {
		t.Fatalf("language selection = %v", providerIDs(providers))
	}
	if providers, _ := reg.Select("query", Filters{Path: "src/x.go"}); !reflect.DeepEqual(providerIDs(providers), []string{"go-idx"}) {
		t.Fatalf("path selection = %v", providerIDs(providers))
	}
	if providers, _ := reg.Select("query", Filters{Path: "Makefile"}); len(providers) != 2 {
		t.Fatalf("extensionless path selection = %v", providerIDs(providers))
	}
	if providers, diags := reg.Select("query", Filters{Language: "rust"}); len(providers) != 0 {
		t.Fatalf("unsupported language selected: %v", providerIDs(providers))
	} else {
		assertDiag(t, diags, "unsupported-language", "")
	}
	if providers, diags := reg.Select("query", Filters{Path: "x.rs"}); len(providers) != 0 {
		t.Fatalf("unsupported extension selected: %v", providerIDs(providers))
	} else {
		assertDiag(t, diags, "unsupported-language", "")
	}
	if providers, diags := reg.Select("query", Filters{Provider: "go-idx", Language: "lua"}); len(providers) != 0 {
		t.Fatalf("language mismatch selected: %v", providerIDs(providers))
	} else {
		assertDiag(t, diags, "unsupported-language", "go-idx")
	}
	if providers, diags := reg.Select("query", Filters{Provider: "go-idx", Path: "a.lua"}); len(providers) != 0 {
		t.Fatalf("extension mismatch selected: %v", providerIDs(providers))
	} else {
		assertDiag(t, diags, "unsupported-language", "go-idx")
	}
	if providers, diags := reg.Select("bogus", Filters{}); len(providers) != 0 {
		t.Fatalf("invalid op selected: %v", providerIDs(providers))
	} else {
		assertDiag(t, diags, "invalid-op", "")
	}
	if providers, _ := reg.Select("query", Filters{Provider: "lua-idx"}); !reflect.DeepEqual(providerIDs(providers), []string{"lua-idx"}) {
		t.Fatalf("explicit provider selection = %v", providerIDs(providers))
	}
}

// TestRegistryPriorityUnknownID checks that unknown priority ids are ignored.
func TestRegistryPriorityUnknownID(t *testing.T) {
	reg := NewRegistry(Options{})
	if err := reg.Add(&fakeProvider{decl: goDecl("go-idx")}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := reg.Add(&fakeProvider{decl: luaDecl("lua-idx")}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	reg.SetPriority([]string{"unknown", "lua-idx", "lua-idx"})
	if providers, _ := reg.Select("query", Filters{}); !reflect.DeepEqual(providerIDs(providers), []string{"lua-idx", "go-idx"}) {
		t.Fatalf("priority selection = %v", providerIDs(providers))
	}
	reg.SetRoot("/tmp/root")
	if reg.root != "/tmp/root" {
		t.Fatalf("root = %q", reg.root)
	}
	if decls := reg.Decls(); len(decls) != 2 || decls[0].ID != "go-idx" || decls[1].ID != "lua-idx" {
		t.Fatalf("decls = %+v", decls)
	}
}

// TestRegistryAddDisabled checks disabled registration, validation and the
// absence of coverage conflicts for disabled providers.
func TestRegistryAddDisabled(t *testing.T) {
	if err := NewRegistry(Options{}).AddDisabled(nil); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("AddDisabled(nil) = %v", err)
	}
	bad := goDecl("go-idx")
	bad.Contract = 2
	if err := NewRegistry(Options{}).AddDisabled(&fakeProvider{decl: bad}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("AddDisabled invalid decl = %v", err)
	}
	reg := NewRegistry(Options{})
	a := &fakeProvider{decl: goDecl("a-idx")}
	b := &fakeProvider{decl: goDecl("b-idx")}
	if err := reg.AddDisabled(a); err != nil {
		t.Fatalf("AddDisabled a: %v", err)
	}
	if reg.HasActive() {
		t.Fatal("disabled provider reported active")
	}
	if err := reg.AddDisabled(&fakeProvider{decl: goDecl("a-idx")}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("duplicate disabled err = %v", err)
	}
	// A disabled conflicting provider does not block an enabled one.
	if err := reg.Add(b); err != nil {
		t.Fatalf("Add b over disabled conflict: %v", err)
	}
	if providers, _ := reg.Select("query", Filters{}); !reflect.DeepEqual(providerIDs(providers), []string{"b-idx"}) {
		t.Fatalf("selection = %v", providerIDs(providers))
	}
	// A disabled provider conflicting with an enabled one is still accepted.
	c := &fakeProvider{decl: goDecl("c-idx")}
	if err := reg.AddDisabled(c); err != nil {
		t.Fatalf("AddDisabled c over enabled conflict: %v", err)
	}
	if providers, _ := reg.Select("query", Filters{}); !reflect.DeepEqual(providerIDs(providers), []string{"b-idx"}) {
		t.Fatalf("selection after disabled add = %v", providerIDs(providers))
	}
	if providers, diags := reg.Select("query", Filters{Provider: "a-idx"}); len(providers) != 0 {
		t.Fatalf("disabled provider selected: %v", providerIDs(providers))
	} else {
		assertDiag(t, diags, "provider-disabled", "a-idx")
	}
	limited := NewRegistry(Options{MaxProviders: 1})
	if err := limited.AddDisabled(a); err != nil {
		t.Fatalf("AddDisabled limit first: %v", err)
	}
	if err := limited.AddDisabled(b); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("AddDisabled limit err = %v", err)
	}
}

// TestRegistrySetEnabledCheckedConflict checks that enabling a disabled
// provider that overlaps an enabled one is refused and stays disabled.
func TestRegistrySetEnabledCheckedConflict(t *testing.T) {
	reg := NewRegistry(Options{})
	if err := reg.Add(&fakeProvider{decl: goDecl("b-idx")}); err != nil {
		t.Fatalf("Add b: %v", err)
	}
	if err := reg.AddDisabled(&fakeProvider{decl: goDecl("a-idx")}); err != nil {
		t.Fatalf("AddDisabled a: %v", err)
	}
	err := reg.SetEnabledChecked("a-idx", true)
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("SetEnabledChecked conflict = %v, want *ConflictError", err)
	}
	if conflict.ID != "a-idx" || conflict.With != "b-idx" || conflict.Kind != "language" {
		t.Fatalf("conflict = %+v", conflict)
	}
	if providers, _ := reg.Select("query", Filters{}); !reflect.DeepEqual(providerIDs(providers), []string{"b-idx"}) {
		t.Fatalf("conflicting provider enabled: %v", providerIDs(providers))
	}
	if providers, diags := reg.Select("query", Filters{Provider: "a-idx"}); len(providers) != 0 {
		t.Fatalf("refused provider selected: %v", providerIDs(providers))
	} else {
		assertDiag(t, diags, "provider-disabled", "a-idx")
	}
	if err := reg.SetEnabledChecked("missing", true); err != nil {
		t.Fatalf("SetEnabledChecked unknown id = %v", err)
	}
	if err := reg.SetEnabledChecked("b-idx", false); err != nil {
		t.Fatalf("SetEnabledChecked disable = %v", err)
	}
	if err := reg.SetEnabledChecked("a-idx", true); err != nil {
		t.Fatalf("SetEnabledChecked after conflict cleared = %v", err)
	}
	if providers, _ := reg.Select("query", Filters{}); !reflect.DeepEqual(providerIDs(providers), []string{"a-idx"}) {
		t.Fatalf("enabled provider selection = %v", providerIDs(providers))
	}
	if err := reg.SetEnabledChecked("a-idx", true); err != nil {
		t.Fatalf("SetEnabledChecked already enabled = %v", err)
	}
}

// providerIDs returns the ids of selected providers.
func providerIDs(providers []Provider) []string {
	out := make([]string, 0, len(providers))
	for _, p := range providers {
		out = append(out, p.Decl().ID)
	}
	return out
}

// EOF: "registry_test.go"
