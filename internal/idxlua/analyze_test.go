// File: "analyze_test.go"

package idxlua

import (
	"encoding/json"
	"strings"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

func TestMarshalReply(t *testing.T) {
	vm := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer vm.Close()
	row := func() *lua.LTable {
		r := vm.NewTable()
		for _, v := range []lua.LValue{lua.LString("func"), lua.LString("example"), lua.LString(""), lua.LNumber(1), lua.LNumber(2)} {
			r.Append(v)
		}
		return r
	}
	reply := func(row lua.LValue) *lua.LTable {
		t := vm.NewTable()
		t.Append(row)
		return t
	}
	for _, tc := range []struct {
		name   string
		result lua.LValue
	}{
		{"scalar", lua.LString("no")}, {"row scalar", reply(lua.LString("no"))},
		{"short row", reply(vm.NewTable())},
	} {
		if raw, err := marshalReply(t.Context(), lua.LString("complete"), tc.result); err == nil || len(raw) != 0 {
			t.Fatalf("%s: accepted invalid response", tc.name)
		}
	}
	for _, value := range []lua.LValue{lua.LNumber(1), lua.LString("\xff"), lua.LString(strings.Repeat("x", maxFieldBytes+1))} {
		r := row()
		r.RawSetInt(2, value)
		if raw, err := marshalReply(t.Context(), lua.LString("complete"), reply(r)); err == nil || len(raw) != 0 {
			t.Fatal("accepted invalid symbol name")
		}
	}
	for _, value := range []lua.LValue{lua.LString("1"), lua.LNumber(0), lua.LNumber(1.5), lua.LNumber(maxSourceBytes + 1)} {
		r := row()
		r.RawSetInt(4, value)
		if raw, err := marshalReply(t.Context(), lua.LString("complete"), reply(r)); err == nil || len(raw) != 0 {
			t.Fatal("accepted invalid line number")
		}
	}
	if raw, err := marshalReply(t.Context(), lua.LString("unknown"), vm.NewTable()); err == nil || len(raw) != 0 {
		t.Fatal("accepted unknown status")
	}
	raw, err := marshalReply(t.Context(), lua.LString("complete"), reply(row()))
	if err != nil || !json.Valid(raw) || string(raw) != `{"version":1,"status":"complete","rows":[["func","example","",1,2]]}` {
		t.Fatalf("unexpected response: %q, %v", raw, err)
	}
}

func TestAnalyzeBash(t *testing.T) {
	script, err := NewBash()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := script.Analyze(t.Context(), "example() { :; }\nunfinished() {")
	if err != nil || string(raw) != `{"version":1,"status":"partial","rows":[["func","example","",1,1]]}` {
		t.Fatalf("unexpected response: %q, %v", raw, err)
	}
	if raw, err := script.Analyze(t.Context(), "bad\x00text"); err == nil || len(raw) != 0 {
		t.Fatal("accepted binary input")
	}
	if raw, err := script.Analyze(t.Context(), strings.Repeat("f() { :; }\n", MaxRows+1)); err == nil || len(raw) != 0 {
		t.Fatal("accepted over-limit input")
	}
}

// EOF: "analyze_test.go"
