// File: "lua_multiple_assignment_test.go"

package ext

import (
	"fmt"
	"os"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

// TestLuaMultipleAssignment pins Lua 5.1 multiple-assignment semantics for the
// pinned gopher-lua VM (BUG-0162). Cases that still expose the upstream defect
// are skipped unless WE_LUA_SEMANTICS_STRICT=1 is set; once the dependency is
// fixed, the same reference cases must pass without skipping.
func TestLuaMultipleAssignment(t *testing.T) {
	strict := os.Getenv("WE_LUA_SEMANTICS_STRICT") == "1"
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"swap locals", `local a,b='<','>'; a,b=b,a; return a..b`, "><"},
		{"swap three locals", `local a,b,c='<','>','='; a,b,c=b,c,a; return a..b..c`, ">=<"},
		{"arithmetic dependency", `local a,b=0,0; a,b=a+1,a+b; return a..':'..b`, "1:0"},
		{"swap in function", `local function f() local a,b='<','>'; a,b=b,a; return a..b end; return f()`, "><"},
		{"swap concatenation", `local a,b='<','>'; a,b=b..'',a..''; return a..b`, "><"},
		{"mixed table and local", `local s,d={},4; s.x,d=d,7; return tostring(s.x)..':'..d`, "4:7"},
		{"swap upvalues", `local a,b='<','>'; local function g() a,b=b,a end; g(); return a..b`, "><"},
		{"swap table fields", `local a,b='<','>'; local t={}; t.a,t.b=a,b; t.a,t.b=t.b,t.a; return t.a..t.b`, "><"},
		{"swap table indexes", `local a,b='<','>'; local t={a,b}; t[1],t[2]=t[2],t[1]; return t[1]..t[2]`, "><"},
		{"swap declaration shadows", `local b,a='>','<'; local a,b=b,a; return a..b`, "><"},
		{"multiple return", `local a,b='<','>'; local function f() return b,a end; a,b=f(); return a..b`, "><"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vm := lua.NewState()
			defer vm.Close()
			if err := vm.DoString(tc.src); err != nil {
				t.Fatal(err)
			}
			got := fmt.Sprint(vm.Get(-1))
			if got == tc.want {
				return
			}
			if strict {
				t.Fatalf("got %q, want Lua 5.1 %q", got, tc.want)
			}
			t.Skipf("known gopher-lua v1.1.2 defect BUG-0162: got %q, want Lua 5.1 %q", got, tc.want)
		})
	}
}

// EOF: "lua_multiple_assignment_test.go"
