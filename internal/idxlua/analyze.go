// File: "analyze.go"

// Package idxlua runs embedded source analyzers without extension capabilities.
package idxlua

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"
)

const (
	maxSourceBytes  = 4 << 20
	maxFieldBytes   = 4096
	analysisTimeout = 5 * time.Second

	// MaxRows bounds the number of declarations in one reply.
	MaxRows = 1000

	// MaxReplyBytes bounds the encoded reply sent to the index host.
	MaxReplyBytes = 1 << 20
)

//go:embed bash.lua
var bashSource string

//go:embed lua.lua
var luaSource string

//go:embed rust.lua
var rustSource string

//go:embed cfamily.lua
var cFamilySource string

//go:embed csharp.lua
var csharpSource string

//go:embed js_ts.lua
var jsTSSource string

var errReply = errors.New("idxlua: invalid analyzer response")

// Script is a compiled, immutable analyzer. Each call uses its own Lua state.
type Script struct {
	proto *lua.FunctionProto
}

// NewBash compiles the embedded Bash analyzer without reading the workspace.
func NewBash() (*Script, error) {
	return compile(bashSource, "idx-bash")
}

// NewLua compiles the embedded Lua source analyzer without reading the workspace.
func NewLua() (*Script, error) {
	return compile(luaSource, "idx-lua")
}

// NewRust compiles the embedded Rust analyzer without reading the workspace.
func NewRust() (*Script, error) {
	return compile(rustSource, "idx-rust")
}

// NewCFamily compiles the C-family analyzer for a host-classified language.
// Headers use the same parser as C++, with support for C declarations.
func NewCFamily(language string) (*Script, error) {
	switch language {
	case "c":
		return compile("local cpp = false\n"+cFamilySource, "idx-c-family")
	case "cpp", "c-family":
		return compile("local cpp = true\n"+cFamilySource, "idx-c-family")
	default:
		return nil, errors.New("idxlua: invalid C-family language")
	}
}

// NewCSharp compiles the embedded C# source analyzer without reading the workspace.
func NewCSharp() (*Script, error) {
	return compile(csharpSource, "idx-csharp")
}

// NewJavaScript compiles the embedded JavaScript source analyzer.
func NewJavaScript() (*Script, error) {
	return compile("local ts = false\n"+jsTSSource, "idx-js")
}

// NewTypeScript compiles the embedded TypeScript source analyzer.
func NewTypeScript() (*Script, error) {
	return compile("local ts = true\n"+jsTSSource, "idx-ts")
}

func compile(source, name string) (*Script, error) {
	chunk, err := parse.Parse(strings.NewReader(source), name)
	if err != nil {
		return nil, err
	}
	proto, err := lua.Compile(chunk, name)
	if err != nil {
		return nil, err
	}
	return &Script{proto: proto}, nil
}

// Analyze runs the analyzer on source text and returns the internal reply envelope.
func (s *Script) Analyze(ctx context.Context, source string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxSourceBytes || !utf8.ValidString(source) || strings.ContainsRune(source, 0) {
		return nil, errors.New("idxlua: invalid source text or size")
	}
	ctx, cancel := context.WithTimeout(ctx, analysisTimeout)
	defer cancel()
	vm := lua.NewState(lua.Options{SkipOpenLibs: true, CallStackSize: 128, RegistrySize: 2048, RegistryMaxSize: 8192, RegistryGrowStep: 512})
	defer vm.Close()
	// These libraries cannot open files or execute source as Lua code.
	lua.OpenString(vm)
	lua.OpenTable(vm)
	vm.SetTop(0)
	vm.SetGlobal("error", vm.NewFunction(func(l *lua.LState) int {
		l.RaiseError("analyzer limit reached")
		return 0
	}))
	vm.SetContext(ctx)
	if err := vm.CallByParam(lua.P{Fn: vm.NewFunctionFromProto(s.proto), NRet: 1, Protect: true}); err != nil {
		return nil, runError(ctx)
	}
	fn, ok := vm.Get(-1).(*lua.LFunction)
	if !ok {
		return nil, errReply
	}
	vm.Pop(1)
	if err := vm.CallByParam(lua.P{Fn: fn, NRet: 2, Protect: true}, lua.LString(source), lua.LNumber(MaxRows)); err != nil {
		return nil, runError(ctx)
	}
	return marshalReply(ctx, vm.Get(-2), vm.Get(-1))
}

func runError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New("idxlua: analyzer failed or exceeded a limit")
}

func marshalReply(ctx context.Context, state, result lua.LValue) ([]byte, error) {
	status, ok := state.(lua.LString)
	table, isTable := result.(*lua.LTable)
	if !ok || !isTable || (status != "complete" && status != "partial") || table.Len() > MaxRows {
		return nil, errReply
	}
	rows := make([][5]any, 0, table.Len())
	for i := 1; i <= table.Len(); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row, ok := marshalRow(table.RawGetInt(i))
		if !ok {
			return nil, errReply
		}
		rows = append(rows, row)
	}
	raw, err := json.Marshal(struct {
		Version int      `json:"version"`
		Status  string   `json:"status"`
		Rows    [][5]any `json:"rows"`
	}{Version: 1, Status: string(status), Rows: rows})
	if err != nil || len(raw) > MaxReplyBytes {
		return nil, errReply
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return raw, nil
}

func marshalRow(value lua.LValue) ([5]any, bool) {
	var row [5]any
	table, ok := value.(*lua.LTable)
	if !ok || table.Len() != len(row) {
		return row, false
	}
	for i := range row {
		if i < 3 {
			text, ok := table.RawGetInt(i + 1).(lua.LString)
			if !ok || len(text) > maxFieldBytes || !utf8.ValidString(string(text)) {
				return row, false
			}
			row[i] = string(text)
			continue
		}
		number, ok := table.RawGetInt(i + 1).(lua.LNumber)
		if !ok || number < 1 || number > maxSourceBytes || math.Trunc(float64(number)) != float64(number) {
			return row, false
		}
		row[i] = int(number)
	}
	return row, true
}

// EOF: "analyze.go"
