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

func TestMarshalReplyBudgets(t *testing.T) {
	vm := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer vm.Close()
	row := vm.NewTable()
	for _, value := range []lua.LValue{lua.LString("func"), lua.LString("example"), lua.LString(""), lua.LNumber(1), lua.LNumber(1)} {
		row.Append(value)
	}
	rows := vm.NewTable()
	rows.Append(row)
	rows.Append(row)
	const want = `{"version":1,"status":"complete","rows":[["func","example","",1,1],["func","example","",1,1]]}`
	status := lua.LString("complete")
	const maxRows = 2
	if raw, err := marshalAnalysis(t.Context(), status, rows, " func ", 1, len(want), maxRows); err != nil || string(raw) != want {
		t.Fatalf("reply at byte and row limits = %s, %v", raw, err)
	}
	if raw, err := marshalAnalysis(t.Context(), status, rows, " func ", 1, len(want)-1, maxRows); raw != nil || err == nil || !strings.Contains(err.Error(), "reply size limit") {
		t.Fatalf("reply over byte limit = %d bytes, %v", len(raw), err)
	}
	rows.Append(row)
	if raw, err := marshalAnalysis(t.Context(), status, rows, " func ", 1, MaxReplyBytes, maxRows); raw != nil || err == nil || !strings.Contains(err.Error(), "row count limit exceeded (2 rows)") {
		t.Fatalf("reply over row limit = %d bytes, %v", len(raw), err)
	}
}

func TestMarshalReplyMaxBytes(t *testing.T) {
	vm := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer vm.Close()
	row := vm.NewTable()
	for _, value := range []lua.LValue{lua.LString("func"), lua.LString(strings.Repeat("x", maxFieldBytes)), lua.LString(""), lua.LNumber(1), lua.LNumber(1)} {
		row.Append(value)
	}
	rows := vm.NewTable()
	// Share one row to exercise the actual byte budget without allocating
	// large inputs or reaching the independent row count limit.
	for range MaxReplyBytes/maxFieldBytes + 1 {
		rows.Append(row)
	}
	if raw, err := marshalAnalysis(t.Context(), lua.LString("complete"), rows, " func ", 1, MaxReplyBytes, MaxRows); raw != nil || err == nil ||
		!strings.Contains(err.Error(), "reply size limit") {
		t.Fatalf("reply over production byte limit = %d bytes, %v", len(raw), err)
	}
}

func TestEmbeddedAnalyzerRowLimits(t *testing.T) {
	const limit = 2
	for _, tc := range []struct {
		language, line string
		create         func() (*Script, error)
	}{
		{"c-family", "#define X 0\n", func() (*Script, error) { return NewCFamily("c-family") }},
		{"bash", "f() { :; }\n", NewBash},
		{"csharp", "class C {}\n", NewCSharp},
		{"js", "function f() {}\n", NewJavaScript},
		{"ts", "function f() {}\n", NewTypeScript},
		{"lua", "function f() end\n", NewLua},
		{"python", "def f(): pass\n", NewPython},
		{"rust", "fn f() {}\n", NewRust},
	} {
		t.Run(tc.language, func(t *testing.T) {
			script, err := tc.create()
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range []int{limit - 1, limit} {
				raw, err := script.analyzeLanguage(t.Context(), tc.language, strings.Repeat(tc.line, n), limit)
				var reply struct {
					Status string            `json:"status"`
					Rows   []json.RawMessage `json:"rows"`
				}
				if err != nil || json.Unmarshal(raw, &reply) != nil || reply.Status != "complete" || len(reply.Rows) != n {
					t.Fatalf("%d rows: got %s, %v", n, raw, err)
				}
			}
			raw, err := script.analyzeLanguage(t.Context(), tc.language, strings.Repeat(tc.line, limit+1), limit)
			if raw != nil || err == nil || !strings.Contains(err.Error(), "row count limit exceeded (2 rows)") {
				t.Fatalf("over row limit: got %d bytes, %v", len(raw), err)
			}
		})
	}
}

func TestCFamilyTokenLimit(t *testing.T) {
	// Run the same lexer with a smaller token budget to exercise the exact
	// boundary without building a table of two million token records.
	const budget = "local max_tokens, max_stack = 2000000, 4096"
	if !strings.Contains(cFamilySource, budget) {
		t.Fatal("unexpected C-family lexer budgets")
	}
	script, err := loadEmbedded(strings.Replace(cFamilySource, budget, "local max_tokens, max_stack = 8, 4096", 1), "idx-c-family.lua", "c")
	if err != nil {
		t.Fatal(err)
	}
	const empty = `{"version":1,"status":"complete","rows":[]}`
	if raw, err := script.Analyze(t.Context(), strings.Repeat(";", 8)); err != nil || string(raw) != empty {
		t.Fatalf("input at token limit = %s, %v", raw, err)
	}
	if raw, err := script.Analyze(t.Context(), strings.Repeat(";", 9)); raw != nil || err == nil || !strings.Contains(err.Error(), "token count limit") {
		t.Fatalf("input over token limit = %d bytes, %v", len(raw), err)
	}
}

func TestAnalyzerOwnedTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeoutCause(t.Context(), 0, errAnalysisTimeout)
	defer cancel()
	err := analysisError(ctx, nil, MaxRows)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "analysis time limit") {
		t.Fatalf("expected analyzer time limit, got %v", err)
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
		{"arithmetic expansion", "value=$(printf x $((~0 << 02)))\nreal() { :; }",
			`{"version":1,"status":"complete","rows":[["var","value","",1,1],["func","real","",2,2]]}`},
		{"nested arithmetic expansion", "real() { n=$(((val & (0xff << bit)) >> bit)); }",
			`{"version":1,"status":"complete","rows":[["func","real","",1,1]]}`},
		{"partial arithmetic expansion", "value=$((1 << 2\n",
			`{"version":1,"status":"partial","rows":[["var","value","",1,1]]}`},
		{"nested command substitution quotes", "value=\"$(printf '%s' \"$(printf '%s' ')')\")\"\nreal() { :; }",
			`{"version":1,"status":"complete","rows":[["var","value","",1,1],["func","real","",2,2]]}`},
		{"partial quoted command substitution", "value=\"$(printf '%s' \"unterminated\n",
			`{"version":1,"status":"partial","rows":[["var","value","",1,1]]}`},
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

func TestAnalyzerConstructorRejectsInvalidInput(t *testing.T) {
	if script, err := NewCFamily(".cpp"); script != nil || err == nil {
		t.Fatalf("expected an unsupported language error, got %v, %v", script, err)
	}
	for _, tc := range []struct {
		name, source string
	}{
		{"syntax error", "return function("},
		{"compiler error", "break"}, // A break outside a loop parses but cannot compile.
	} {
		t.Run(tc.name, func(t *testing.T) {
			if script, err := compile(tc.source, "invalid-test-analyzer"); script != nil || err == nil {
				t.Fatalf("expected compilation to fail, got %v, %v", script, err)
			}
		})
	}
}

func TestAnalyzeVMFailureBoundaries(t *testing.T) {
	const runFailure = "idxlua: analyzer failed"
	for _, tc := range []struct {
		name, chunk  string
		invalidReply bool
	}{
		{"initializer fails", `error("private initializer detail")`, false},
		{"initializer returns nonfunction", `return {}`, true},
		{"analyzer fails", `return function(src) error(src) end`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script, err := compile(tc.chunk, "test-analyzer")
			if err != nil {
				t.Fatal(err)
			}
			raw, err := script.Analyze(t.Context(), strings.Repeat("x", maxFieldBytes))
			if raw != nil {
				t.Fatalf("failure returned %d bytes", len(raw))
			}
			if tc.invalidReply {
				if !errors.Is(err, errReply) {
					t.Fatalf("expected invalid reply, got %v", err)
				}
			} else if err == nil || err.Error() != runFailure {
				t.Fatalf("expected sanitized VM failure, got %v", err)
			}
		})
	}
}

func TestAnalyzeEmbeddedLanguageModes(t *testing.T) {
	const cFamily = "int lookup(void);\nnamespace api {\nint lookup(void);\n}"
	const jsTS = "const load = x => x;\nconst enum Level { Low, High }"
	for _, tc := range []struct {
		name         string
		newScript    func() (*Script, error)
		source, want string
	}{
		{"C preserves only the prefix before C++ namespace", func() (*Script, error) { return NewCFamily("c") }, cFamily,
			`{"version":1,"status":"partial","rows":[["prototype","lookup","",1,1]]}`},
		{"header retains C and C++ declarations", func() (*Script, error) { return NewCFamily("c-family") }, cFamily,
			`{"version":1,"status":"complete","rows":[["prototype","lookup","",1,1],["namespace","api","",2,4],["prototype","lookup","api",3,3]]}`},
		{"JavaScript ignores const enum", NewJavaScript, jsTS,
			`{"version":1,"status":"complete","rows":[["arrow","load","",1,1]]}`},
		{"TypeScript retains const enum", NewTypeScript, jsTS,
			`{"version":1,"status":"complete","rows":[["arrow","load","",1,1],["enum","Level","",2,2]]}`},
		{"C# abstract member", NewCSharp, "abstract class Port {\n    public abstract void Send();\n}",
			`{"version":1,"status":"complete","rows":[["class","Port","",1,3],["method","Send","Port",2,2]]}`},
		{"Lua colon method", NewLua, "function Adapter:load()\n    return self.data\nend",
			`{"version":1,"status":"complete","rows":[["method","load","Adapter",1,3]]}`},
		{"Rust raw identifier", NewRust, "pub fn r#type() {}",
			`{"version":1,"status":"complete","rows":[["func","type","",1,1]]}`},
		{"Python async method", NewPython, "class Port:\n    async def send(self):\n        pass\n",
			`{"version":1,"status":"complete","rows":[["class","Port","",1,3],["method","send","Port",2,3]]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script, err := tc.newScript()
			if err != nil {
				t.Fatal(err)
			}
			raw, err := script.Analyze(t.Context(), tc.source)
			if err != nil || string(raw) != tc.want {
				t.Fatalf("got %s, %v; want %s", raw, err, tc.want)
			}
		})
	}
}

// EOF: "analyze_test.go"
