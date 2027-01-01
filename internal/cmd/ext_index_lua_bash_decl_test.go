// File: "ext_index_lua_bash_decl_test.go"

package cmd

import (
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// indexDeclRecords builds one fixture and returns its indexed declarations.
func indexDeclRecords(t *testing.T, provider, path, source string) []idxsvc.Record {
	t.Helper()
	home, ws := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	indexLangWriteFile(t, ws, path, source)
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-"+provider)
	res := indexLangLoad(t, ws, dir, provider)
	indexLangRun(t, res, idxsvc.Request{Action: "build"})
	return indexLangRun(t, res, idxsvc.Request{Action: "file", Path: path}).Records
}

// assertIndexDecl checks the identity and exact range of a declaration.
func assertIndexDecl(t *testing.T, records []idxsvc.Record, path, name, kind string, start, end int) {
	t.Helper()
	for _, rec := range records {
		if rec.Path == path && rec.Name == name && rec.Kind == kind &&
			rec.Start == start && rec.End == end {
			return
		}
	}
	t.Errorf("missing %s %s (lines %d-%d) in %s: %+v", kind, name, start, end, path, records)
}

// TestExtIndexLuaAssignmentFunctions covers BUG-0199 through the index facade.
func TestExtIndexLuaAssignmentFunctions(t *testing.T) {
	const path = "lua_assign.lua"
	records := indexDeclRecords(t, "lua", path, `local M = {}
M.fn = function() end
M.sub.deep = function() end
local t = { field = function() end }
function M.plain() end
return M
`)
	assertIndexDecl(t, records, path, "fn", "func", 2, 2)
	assertIndexDecl(t, records, path, "deep", "func", 3, 3)
	assertIndexDecl(t, records, path, "field", "func", 4, 4)
	assertIndexDecl(t, records, path, "plain", "func", 5, 5)
}

// TestExtIndexBashPrefixedAssignments covers BUG-0200 through the index facade.
func TestExtIndexBashPrefixedAssignments(t *testing.T) {
	const path = "bash_prefix.sh"
	records := indexDeclRecords(t, "bash", path, `export PATH="/bin:$PATH"
readonly LIMIT=3
plain_var=1
f() {
  local inner=2
  readonly r=3
  export E=4
}
`)
	for i, name := range []string{"PATH", "LIMIT", "plain_var", "", "inner", "r", "E"} {
		if name != "" {
			assertIndexDecl(t, records, path, name, "var", i+1, i+1)
		}
	}
	assertIndexDecl(t, records, path, "f", "func", 4, 8)
}

// EOF: "ext_index_lua_bash_decl_test.go"
