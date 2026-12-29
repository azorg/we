// File: "analyze.go"

// Package idxlua runs embedded and user language analyzers without extension capabilities.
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

//go:embed idx-bash.lua
var bashSource string

//go:embed idx-lua.lua
var luaSource string

//go:embed idx-rust.lua
var rustSource string

//go:embed idx-c-family.lua
var cFamilySource string

//go:embed idx-csharp.lua
var csharpSource string

//go:embed idx-js-ts.lua
var jsTSSource string

var errReply = errors.New("idxlua: invalid analyzer response")

// Script is a compiled, immutable analyzer. Each call uses its own Lua state.
type Script struct {
	proto           *lua.FunctionProto
	desc            *descriptor
	defaultLanguage string
}

// NewBash compiles the embedded Bash analyzer without reading the workspace.
func NewBash() (*Script, error) {
	return loadEmbedded(bashSource, "idx-bash.lua", "bash")
}

// NewLua compiles the embedded Lua source analyzer without reading the workspace.
func NewLua() (*Script, error) {
	return loadEmbedded(luaSource, "idx-lua.lua", "lua")
}

// NewRust compiles the embedded Rust analyzer without reading the workspace.
func NewRust() (*Script, error) {
	return loadEmbedded(rustSource, "idx-rust.lua", "rust")
}

// NewCFamily compiles the C-family analyzer for a host-classified language.
// Headers use the same parser as C++, with support for C declarations.
func NewCFamily(language string) (*Script, error) {
	script, err := loadEmbedded(cFamilySource, "idx-c-family.lua", language)
	if err != nil {
		return nil, err
	}
	if _, ok := script.desc.languages[language]; !ok {
		return nil, errors.New("idxlua: invalid C-family language")
	}
	return script, nil
}

// NewCSharp compiles the embedded C# source analyzer without reading the workspace.
func NewCSharp() (*Script, error) {
	return loadEmbedded(csharpSource, "idx-csharp.lua", "csharp")
}

// NewJavaScript compiles the embedded JavaScript source analyzer.
func NewJavaScript() (*Script, error) {
	return loadEmbedded(jsTSSource, "idx-js-ts.lua", "js")
}

// NewTypeScript compiles the embedded TypeScript source analyzer.
func NewTypeScript() (*Script, error) {
	return loadEmbedded(jsTSSource, "idx-js-ts.lua", "ts")
}

// compile compiles a legacy test analyzer chunk that returns an analyze function.
func compile(source, name string) (*Script, error) {
	proto, err := compileProto(source, name)
	if err != nil {
		return nil, err
	}
	return &Script{proto: proto}, nil
}

func compileProto(source, name string) (*lua.FunctionProto, error) {
	chunk, err := parse.Parse(strings.NewReader(source), name)
	if err != nil {
		return nil, err
	}
	proto, err := lua.Compile(chunk, name)
	if err != nil {
		return nil, err
	}
	return proto, nil
}

func loadEmbedded(source, fileName, defaultLanguage string) (*Script, error) {
	proto, err := compileProto(source, strings.TrimSuffix(fileName, ".lua"))
	if err != nil {
		return nil, err
	}
	desc, err := inspectDescriptor(proto, fileName, sourceFingerprint(source))
	if err != nil {
		return nil, err
	}
	return &Script{proto: proto, desc: desc, defaultLanguage: defaultLanguage}, nil
}

// Analyze runs the analyzer on source text and returns the internal reply envelope.
func (s *Script) Analyze(ctx context.Context, source string) ([]byte, error) {
	if s == nil {
		return nil, errors.New("idxlua: nil analyzer")
	}
	if s.desc == nil {
		return s.analyzeLegacy(ctx, source)
	}
	return s.AnalyzeLanguage(ctx, s.defaultLanguage, source)
}

// AnalyzeLanguage runs the analyzer for a language declared by its descriptor.
func (s *Script) AnalyzeLanguage(ctx context.Context, language, source string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil || s.desc == nil {
		return nil, errors.New("idxlua: analyzer is not configured")
	}
	spec, ok := s.desc.languages[language]
	if !ok {
		return nil, errors.New("idxlua: unsupported language")
	}
	if len(source) > maxSourceBytes || !utf8.ValidString(source) || strings.ContainsRune(source, 0) {
		return nil, errors.New("idxlua: invalid source text or size")
	}
	ctx, cancel := context.WithTimeout(ctx, analysisTimeout)
	defer cancel()
	vm := newAnalyzerVM(ctx)
	defer vm.Close()
	if err := vm.CallByParam(lua.P{Fn: vm.NewFunctionFromProto(s.proto), NRet: 1, Protect: true}); err != nil {
		return nil, runError(ctx)
	}
	state, ok := vm.Get(-1).(*lua.LTable)
	if !ok {
		return nil, errReply
	}
	vm.Pop(1)
	fn, ok := state.RawGetString("analyze").(*lua.LFunction)
	if !ok {
		return nil, errReply
	}
	if err := vm.CallByParam(lua.P{Fn: fn, NRet: 2, Protect: true},
		lua.LString(language), lua.LString(source), lua.LNumber(MaxRows)); err != nil {
		return nil, runError(ctx)
	}
	return marshalAnalyzerReply(ctx, vm.Get(-2), vm.Get(-1), spec.kindSet, countLines(source))
}

func (s *Script) analyzeLegacy(ctx context.Context, source string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxSourceBytes || !utf8.ValidString(source) || strings.ContainsRune(source, 0) {
		return nil, errors.New("idxlua: invalid source text or size")
	}
	ctx, cancel := context.WithTimeout(ctx, analysisTimeout)
	defer cancel()
	vm := newAnalyzerVM(ctx)
	defer vm.Close()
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

func newAnalyzerVM(ctx context.Context) *lua.LState {
	vm := lua.NewState(lua.Options{SkipOpenLibs: true, CallStackSize: 128, RegistrySize: 2048, RegistryMaxSize: 8192, RegistryGrowStep: 512})
	// These libraries cannot open files or execute source as Lua code.
	lua.OpenString(vm)
	lua.OpenTable(vm)
	vm.SetTop(0)
	vm.SetGlobal("error", vm.NewFunction(func(l *lua.LState) int {
		l.RaiseError("analyzer limit reached")
		return 0
	}))
	vm.SetContext(ctx)
	return vm
}

func runError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New("idxlua: analyzer failed or exceeded a limit")
}

func countLines(source string) int {
	if len(source) == 0 {
		return 0
	}
	n := strings.Count(source, "\n")
	if source[len(source)-1] != '\n' {
		n++
	}
	return n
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

func marshalAnalyzerReply(ctx context.Context, state, result lua.LValue, kinds string, lines int) ([]byte, error) {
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
		kind := row[0].(string)
		name := row[1].(string)
		start := row[3].(int)
		end := row[4].(int)
		if strings.TrimSpace(name) == "" || !strings.Contains(kinds, " "+kind+" ") ||
			end < start || end > lines {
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
