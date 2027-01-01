// File: "luaload_test.go"

package luaload

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

// newState returns a Lua state with the safe standard libraries and the
// sandboxed loader installed for dir.
func newState(t *testing.T, dir string, opts Options) *lua.LState {
	t.Helper()
	opts.Dir = dir
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	t.Cleanup(L.Close)
	L.Push(L.NewFunction(lua.OpenBase))
	L.Push(lua.LString("base"))
	L.Call(1, 0)
	// Mirror the host sandbox: the loader globals stay removed.
	for _, name := range []string{"dofile", "loadfile", "load", "loadstring", "module", "collectgarbage", "newproxy"} {
		L.SetGlobal(name, lua.LNil)
	}
	if err := Install(L, opts); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return L
}

// writeModule writes one Lua source file below dir.
func writeModule(t *testing.T, dir, rel, body string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// run executes one Lua chunk and returns its error.
func run(L *lua.LState, source string) error {
	return L.DoString(source)
}

func TestValidateModuleName(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"store", "store"},
		{"store.lua", "store"},
		{"lib/store", "lib/store"},
		{"lib/store_v2-b", "lib/store_v2-b"},
		{"A1/b2_C", "A1/b2_C"},
	} {
		got, err := ValidateModuleName(tc.name)
		if err != nil || got != tc.want {
			t.Errorf("ValidateModuleName(%q) = (%q, %v), want (%q, nil)", tc.name, got, err, tc.want)
		}
	}
	for _, name := range []string{
		"", ".lua", "/abs", "../escape", "a/../b", "a//b", "./a", "a/", "a\\b",
		"c:store", "store@1", "sto re", "st*re", strings.Repeat("a", maxModuleNameBytes+1),
	} {
		if got, err := ValidateModuleName(name); err == nil {
			t.Errorf("ValidateModuleName(%q) = %q, want error", name, got)
		}
	}
	for _, r := range []rune{'!', '#', '$', '%', '+', '=', '~', '?', '[', '{', ' ', '\t'} {
		if _, err := ValidateModuleName("a" + string(r) + "b"); err == nil {
			t.Errorf("ValidateModuleName with %q = nil error, want error", string(r))
		}
	}
}

func TestOptionsNormalize(t *testing.T) {
	if _, err := (Options{}).Normalize(); err == nil {
		t.Fatal("empty directory must be rejected")
	}
	got, err := Options{Dir: "  "}.Normalize()
	if err == nil || got.Dir != "" {
		t.Fatalf("blank directory must be rejected: %+v, %v", got, err)
	}
	got, err = Options{Dir: "/tmp/ext"}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if got.MaxModuleBytes != DefaultMaxModuleBytes || got.MaxTotalBytes != DefaultMaxTotalBytes ||
		got.MaxModules != DefaultMaxModules || got.MaxDepth != DefaultMaxDepth {
		t.Fatalf("defaults not applied: %+v", got)
	}
	explicit := Options{Dir: "/tmp/ext", MaxModuleBytes: 10, MaxTotalBytes: 20, MaxModules: 2, MaxDepth: 1}
	got, err = explicit.Normalize()
	if err != nil || got != explicit {
		t.Fatalf("explicit limits changed: %+v, %v", got, err)
	}
}

func TestInstallRequiresDirectory(t *testing.T) {
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer L.Close()
	if err := Install(L, Options{Dir: filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("missing extension directory must fail")
	}
	if err := Install(L, Options{}); err == nil {
		t.Fatal("empty options must fail")
	}
}

func TestRequireLoadsAndCaches(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, dir, "store.lua", "counter = (counter or 0) + 1\nlocal M = {}\nfunction M.add(a, b) return a + b end\nreturn M\n")
	writeModule(t, dir, "lib/nested.lua", "return { value = 7 }\n")
	writeModule(t, dir, "empty.lua", "calls = (calls or 0) + 1\n")
	L := newState(t, dir, Options{})
	if err := run(L, `
local store = require("store")
local again = require("store.lua")
assert(store == again, "cached module identity")
assert(store.add(2, 3) == 5, "call exported function")
assert(require("lib/nested").value == 7, "nested module")
assert(require("empty") == true, "nil module returns true")
assert(calls == 1, "module body ran once")
assert(counter == 1, "module cached across require forms")
`); err != nil {
		t.Fatal(err)
	}
}

func TestRequireRejectsBadNames(t *testing.T) {
	dir := t.TempDir()
	L := newState(t, dir, Options{})
	for _, name := range []string{"../escape", "/abs", "a b", ""} {
		if err := run(L, `require("`+name+`")`); err == nil {
			t.Errorf("require(%q) must fail", name)
		} else if !strings.Contains(err.Error(), "require:") {
			t.Errorf("require(%q) error = %v, want require prefix", name, err)
		}
	}
}

func TestRequireMissingModule(t *testing.T) {
	L := newState(t, t.TempDir(), Options{})
	err := run(L, `require("absent")`)
	if err == nil || !strings.Contains(err.Error(), "module absent.lua not found") {
		t.Fatalf("missing module error = %v", err)
	}
}

func TestRequireRefusesSymlinkAndDirectory(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, dir, "real.lua", "return { ok = true }\n")
	if err := os.Symlink(filepath.Join(dir, "real.lua"), filepath.Join(dir, "link.lua")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.lua"), 0o755); err != nil {
		t.Fatal(err)
	}
	L := newState(t, dir, Options{})
	if err := run(L, `require("link")`); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink module error = %v", err)
	}
	if err := run(L, `require("folder")`); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("directory module error = %v", err)
	}
	if err := run(L, `require("real")`); err != nil {
		t.Fatalf("regular module must load: %v", err)
	}
}

func TestRequireLimits(t *testing.T) {
	t.Run("module bytes", func(t *testing.T) {
		dir := t.TempDir()
		writeModule(t, dir, "big.lua", "return { text = '"+strings.Repeat("x", 512)+"' }\n")
		L := newState(t, dir, Options{MaxModuleBytes: 128})
		err := run(L, `require("big")`)
		if err == nil || !strings.Contains(err.Error(), "exceeds 128 bytes") {
			t.Fatalf("size limit error = %v", err)
		}
	})
	t.Run("total bytes", func(t *testing.T) {
		dir := t.TempDir()
		body := "return { text = '" + strings.Repeat("y", 40) + "' }\n"
		writeModule(t, dir, "a.lua", body)
		writeModule(t, dir, "b.lua", body)
		writeModule(t, dir, "c.lua", body)
		L := newState(t, dir, Options{MaxTotalBytes: 120})
		err := run(L, `require("a"); require("b"); require("c")`)
		if err == nil || !strings.Contains(err.Error(), "required modules exceed 120 bytes") {
			t.Fatalf("total limit error = %v", err)
		}
	})
	t.Run("module count", func(t *testing.T) {
		dir := t.TempDir()
		writeModule(t, dir, "a.lua", "return 1\n")
		writeModule(t, dir, "b.lua", "return 2\n")
		L := newState(t, dir, Options{MaxModules: 1})
		err := run(L, `require("a"); require("b")`)
		if err == nil || !strings.Contains(err.Error(), "too many modules (limit 1)") {
			t.Fatalf("count limit error = %v", err)
		}
	})
	t.Run("depth", func(t *testing.T) {
		dir := t.TempDir()
		writeModule(t, dir, "a.lua", "return require('b')\n")
		writeModule(t, dir, "b.lua", "return require('c')\n")
		writeModule(t, dir, "c.lua", "return 3\n")
		L := newState(t, dir, Options{MaxDepth: 2})
		err := run(L, `require("a")`)
		if err == nil || !strings.Contains(err.Error(), "nesting too deep (limit 2)") {
			t.Fatalf("depth limit error = %v", err)
		}
	})
}

func TestRequireDetectsCycles(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, dir, "a.lua", "return require('b')\n")
	writeModule(t, dir, "b.lua", "return require('a')\n")
	L := newState(t, dir, Options{})
	err := run(L, `require("a")`)
	if err == nil || !strings.Contains(err.Error(), "circular dependency") {
		t.Fatalf("cycle error = %v", err)
	}
	// A failed load is not cached, so a repaired module can load afterwards.
	writeModule(t, dir, "b.lua", "return 'fixed'\n")
	if err := run(L, `assert(require("a") == "fixed")`); err != nil {
		t.Fatalf("retry after failed load: %v", err)
	}
}

func TestRequirePropagatesModuleErrors(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, dir, "broken.lua", "return (\n")
	writeModule(t, dir, "throws.lua", "error('module failed')\n")
	L := newState(t, dir, Options{})
	if err := run(L, `require("broken")`); err == nil {
		t.Fatal("syntax error must fail")
	}
	if err := run(L, `require("throws")`); err == nil || !strings.Contains(err.Error(), "module failed") {
		t.Fatalf("runtime error = %v", err)
	}
}

func TestRequireDoesNotExposeFilesystem(t *testing.T) {
	dir := t.TempDir()
	L := newState(t, dir, Options{})
	if err := run(L, `
assert(os == nil and io == nil and debug == nil and package == nil, "no host libraries")
assert(dofile == nil and loadfile == nil and load == nil and loadstring == nil, "no loader globals")
assert(type(require) == "function", "require installed")
`); err != nil {
		t.Fatal(err)
	}
	// A nested require keeps the same sandbox.
	writeModule(t, dir, "store.lua", "return require('missing')\n")
	if err := run(L, `require("store")`); err == nil {
		t.Fatal("nested missing module must fail")
	}
}

func TestRequireIsolationBetweenStates(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, dir, "store.lua", "count = (count or 0) + 1 return {}\n")
	first := newState(t, dir, Options{})
	if err := run(first, `require("store"); require("store")`); err != nil {
		t.Fatal(err)
	}
	if err := run(first, `assert(count == 1, "one load per state")`); err != nil {
		t.Fatal(err)
	}
	second := newState(t, dir, Options{})
	if err := run(second, `require("store"); assert(count == 1, "fresh state fresh cache")`); err != nil {
		t.Fatal(err)
	}
}

// EOF: "luaload_test.go"
