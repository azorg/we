// File: "analyze_test.go"

package idxlua

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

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

func TestAnalyzeBashQuotedHeredocQueue(t *testing.T) {
	script, err := NewBash()
	if err != nil {
		t.Fatal(err)
	}
	source := "cat <<-'FIRST-END' <<\"SECOND END\"\n" +
		"FIRST\n" +
		"fake_first() { :; }\n" +
		"\tFIRST-END\n" +
		"SECOND\n" +
		"fake_second() { :; }\n" +
		"SECOND END\n" +
		"source './lib.sh'\n" +
		"real() {\n  :\n}"
	want := `{"version":1,"status":"complete","rows":[["source","./lib.sh","",8,8],["func","real","",9,11]]}`
	raw, err := script.Analyze(t.Context(), source)
	if err != nil || string(raw) != want {
		t.Fatalf("got %s, %v; want %s", raw, err, want)
	}
}

func TestAnalyzeBashArithmeticShift(t *testing.T) {
	script, err := NewBash()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, source, want string
	}{
		{"standalone shift", "((x << 2))\nreal() { :; }",
			`{"version":1,"status":"complete","rows":[["func","real","",2,2]]}`},
		{"real heredoc after shift", "((x << 2)) <<2\nfake() { :; }\n2\nreal() { :; }",
			`{"version":1,"status":"complete","rows":[["func","real","",4,4]]}`},
		{"nested subshell heredoc", "((cat <<2\nfake() { :; }\n2\n))\nreal() { :; }",
			`{"version":1,"status":"complete","rows":[["func","real","",5,5]]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := script.Analyze(t.Context(), tc.source)
			if err != nil || string(raw) != tc.want {
				t.Fatalf("got %s, %v; want %s", raw, err, tc.want)
			}
		})
	}
}

func TestAnalyzeBashHeredocQuoteRemoval(t *testing.T) {
	script, err := NewBash()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, delimiter, decoy, terminator string
	}{
		{"mixed quotes", `E'OF'`, "E", "EOF"},
		{"unquoted colon", `END:TAG`, "END", "END:TAG"},
		{"double-quoted escaped dollar", `"\$tag"`, `\$tag`, "$tag"},
		{"double-quoted literal backslash", `"\q"`, "q", `\q`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "cat <<" + tc.delimiter + "\n" + tc.decoy + "\n" +
				"fake() { :; }\n" + tc.terminator + "\nreal() { :; }"
			want := `{"version":1,"status":"complete","rows":[["func","real","",5,5]]}`
			raw, err := script.Analyze(t.Context(), source)
			if err != nil || string(raw) != want {
				t.Fatalf("got %s, %v; want %s", raw, err, want)
			}
		})
	}
}

func TestAnalyzeBashCancelDuringWork(t *testing.T) {
	script, err := NewBash()
	if err != nil {
		t.Fatal(err)
	}
	prefix := "before() { :; }\n"
	line := ": " + strings.Repeat("x", 125) + "\n"
	source := prefix + strings.Repeat(line, (maxSourceBytes-len(prefix))/len(line))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	timer := time.AfterFunc(25*time.Millisecond, cancel)
	defer timer.Stop()
	if raw, err := script.Analyze(ctx, source); !errors.Is(err, context.Canceled) || raw != nil {
		t.Fatalf("interrupted analysis returned %d bytes, error %v", len(raw), err)
	}
	raw, err := script.Analyze(t.Context(), "after() { :; }")
	want := `{"version":1,"status":"complete","rows":[["func","after","",1,1]]}`
	if err != nil || string(raw) != want {
		t.Fatalf("analysis after cancellation: got %s, %v; want %s", raw, err, want)
	}
}

// EOF: "analyze_test.go"
