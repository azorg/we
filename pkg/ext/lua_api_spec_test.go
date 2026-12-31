// File: "lua_api_spec_test.go"

package ext

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

func specBlock(t *testing.T, text, name string) string {
	t.Helper()
	begin, end := "<!-- "+name+":begin -->", "<!-- "+name+":end -->"
	_, rest, ok := strings.Cut(text, begin)
	block, _, found := strings.Cut(rest, end)
	if !ok || !found || strings.Count(text, begin) != 1 || strings.Count(text, end) != 1 || strings.TrimSpace(block) == "" {
		t.Fatalf("invalid %s inventory", name)
	}
	return block
}

func specNames(text string) []string {
	var names []string
	for _, m := range regexp.MustCompile("`([^`\\n]+)`").FindAllStringSubmatch(text, -1) {
		names = append(names, m[1])
	}
	return names
}

func compareSpecNames(t *testing.T, label string, want, got []string) {
	t.Helper()
	for _, list := range [][]string{want, got} {
		slices.Sort(list)
		for i := 1; i < len(list); i++ {
			if list[i] == list[i-1] {
				t.Errorf("%s: duplicate %s", label, list[i])
			}
		}
	}
	for _, name := range want {
		if !slices.Contains(got, name) {
			t.Errorf("%s: missing %s", label, name)
		}
	}
	for _, name := range got {
		if !slices.Contains(want, name) {
			t.Errorf("%s: unexpected %s", label, name)
		}
	}
}

func TestLuaAPISpec(t *testing.T) {
	read := func(path string) string {
		// #nosec G304 -- fixed repository documentation paths from this test.
		b, err := os.ReadFile(filepath.Join("../..", path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	spec := read("doc/SPEC/SPEC-X-lua-api.md")
	functions := specNames(specBlock(t, spec, "lua-functions"))
	tables := specNames(specBlock(t, spec, "lua-tables"))
	all := slices.Concat(functions, tables)
	compareSpecNames(t, "skill", all, specNames(specBlock(t, read(".agents/skills/we-ext-lua/SKILL.md"), "lua-api")))
	for _, lang := range []string{"ru", "en"} {
		var entries []string
		ref := read("doc/handbook/" + lang + "/95-reference-api.md")
		for _, line := range strings.Split(specBlock(t, ref, "lua-symbols"), "\n") {
			if names := specNames(line); len(names) > 0 {
				entries = append(entries, names[0])
			}
		}
		compareSpecNames(t, lang, all, entries)
	}
	// Use a bare state to include new globals, even aliases generated in loops.
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer L.Close()
	r := &LuaRuntime{L: L, man: Manifest{Permissions: map[string]any{"storage": true}}}
	r.installAPI()
	var liveFuncs, liveTables, methods, fields []string
	var visit func(string, *lua.LTable)
	visit = func(prefix string, table *lua.LTable) {
		table.ForEach(func(k, v lua.LValue) {
			name := prefix + k.String()
			switch x := v.(type) {
			case *lua.LFunction:
				liveFuncs = append(liveFuncs, name)
			case *lua.LTable:
				if strings.Count(name, ".") > 8 {
					t.Fatal("recursive API table")
				}
				liveTables = append(liveTables, name)
				visit(name+".", x)
			default:
				if prefix == "ctx." {
					fields = append(fields, name)
				} else {
					t.Errorf("unexpected value %s", name)
				}
			}
		})
	}
	visit("", L.G.Global)
	compareSpecNames(t, "functions", functions, liveFuncs)
	compareSpecNames(t, "tables", tables, liveTables)
	compareSpecNames(t, "context", specNames(specBlock(t, spec, "lua-context")), fields)
	collect := func(prefix string, table *lua.LTable) {
		table.ForEach(func(k, v lua.LValue) {
			if v.Type() == lua.LTFunction {
				methods = append(methods, prefix+k.String())
			}
		})
	}
	collect("db:", r.luaDBHandleTable(nil, "test", true))
	collect("tx:", r.luaDBHandleTable(nil, "test", false))
	ws := &luaWSSession{rt: r}
	collect("client:", ws.table(true))
	collect("conn:", ws.table(false))
	if err := L.DoString("ns = we.storage.namespace('test')"); err != nil {
		t.Fatal(err)
	}
	collect("ns.", L.GetGlobal("ns").(*lua.LTable))
	collect("srv:", r.httpServerTable(&luaHTTPServer{}))
	compareSpecNames(t, "methods", specNames(specBlock(t, spec, "lua-methods")), methods)
	t.Logf("%d functions, %d tables, %d methods", len(functions), len(tables), len(methods))
}

// manualTokens extracts backticked tokens from a manual, splitting signatures
// into bare API names.
func manualTokens(text string) map[string]bool {
	set := map[string]bool{}
	split := regexp.MustCompile(`[\s,()/;|<>\[\]{}]+`)
	for _, span := range specNames(text) {
		for _, token := range split.Split(span, -1) {
			if token != "" {
				set[token] = true
			}
		}
	}
	return set
}

// specInventory collects all public names declared in the SPEC-X inventories.
func specInventory(t *testing.T, spec string) []string {
	t.Helper()
	var names []string
	for _, block := range []string{"lua-functions", "lua-tables", "lua-context", "lua-methods"} {
		names = append(names, specNames(specBlock(t, spec, block))...)
	}
	return names
}

// missingManualNames returns required names absent from the manual tokens.
func missingManualNames(required []string, text string) []string {
	tokens := manualTokens(text)
	var missing []string
	for _, name := range required {
		if !tokens[name] {
			missing = append(missing, name)
		}
	}
	return missing
}

// TestLuaAPISpecManualCompleteness verifies REQ-EXT-074: every public name
// from SPEC-X appears in both extension author guides. It also proves the
// detector fails when a name is removed from a guide.
func TestLuaAPISpecManualCompleteness(t *testing.T) {
	read := func(path string) string {
		// #nosec G304 -- fixed repository documentation paths from this test.
		b, err := os.ReadFile(filepath.Join("../..", path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	spec := read("doc/SPEC/SPEC-X-lua-api.md")
	required := specInventory(t, spec)
	if len(required) < 100 {
		t.Fatalf("unexpected SPEC-X inventory size: %d", len(required))
	}
	for _, lang := range []string{"ru", "en"} {
		path := "doc/manual/extensions." + lang + ".md"
		if missing := missingManualNames(required, read(path)); len(missing) > 0 {
			t.Errorf("%s: missing Lua API symbols (%d): %s", path, len(missing), strings.Join(missing, ", "))
		}
	}
	// Negative control: a guide with a removed symbol must be reported in both languages.
	for _, lang := range []string{"ru", "en"} {
		text := read("doc/manual/extensions." + lang + ".md")
		stripped := strings.ReplaceAll(text, "we.ui.confirm", "we.ui.other")
		if stripped == text {
			t.Fatalf("negative control failed: %s has no we.ui.confirm to remove", lang)
		}
		if missing := missingManualNames(required, stripped); !slices.Contains(missing, "we.ui.confirm") {
			t.Fatalf("negative control failed (%s): removed symbol not reported (%v)", lang, missing)
		}
	}
}

// EOF: "lua_api_spec_test.go"
