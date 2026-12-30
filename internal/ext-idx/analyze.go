// File: "analyze.go"

// Package idxlua runs embedded and user language analyzers without extension capabilities.
package idxlua

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"
)

const (
	maxSourceBytes  = 32 << 20
	maxFieldBytes   = 4096
	analysisTimeout = time.Minute

	// MaxRows bounds the number of declarations in one reply.
	MaxRows = 220_000

	// MaxReplyBytes bounds the encoded reply sent to the index host.
	MaxReplyBytes = 64 << 20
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

// Script is a compiled analyzer. Embedded analyzers reuse an initialized Lua
// state when the previous call completed normally; a call that fails, is
// cancelled or exceeds a limit discards its state. User analyzers and legacy
// chunks use a fresh Lua state for every call.
type Script struct {
	proto           *lua.FunctionProto
	desc            *descriptor
	defaultLanguage string
	embedded        bool

	mu   sync.Mutex
	free []*analyzerRun
}

// analyzerRun is one initialized Lua state and its analyzer function.
type analyzerRun struct {
	vm *lua.LState
	fn *lua.LFunction
}

// maxIdleAnalyzerRuns bounds the states kept for reuse per embedded analyzer.
const maxIdleAnalyzerRuns = 4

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
	return &Script{proto: proto, desc: desc, defaultLanguage: defaultLanguage, embedded: true}, nil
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
	return s.analyzeLanguage(ctx, language, source, MaxRows)
}

func (s *Script) analyzeLanguage(ctx context.Context, language, source string, maxRows int) ([]byte, error) {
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
	if err := validateSource(source); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeoutCause(ctx, analysisTimeout, errAnalysisTimeout)
	defer cancel()
	run := s.acquire(ctx)
	reuse := false
	defer func() { s.release(run, reuse) }()
	if run.fn == nil {
		if err := run.vm.CallByParam(lua.P{Fn: run.vm.NewFunctionFromProto(s.proto), NRet: 1, Protect: true}); err != nil {
			return nil, analysisError(ctx, err, maxRows)
		}
		state, ok := run.vm.Get(-1).(*lua.LTable)
		if !ok {
			return nil, errReply
		}
		run.vm.Pop(1)
		fn, ok := state.RawGetString("analyze").(*lua.LFunction)
		if !ok {
			return nil, errReply
		}
		run.fn = fn
	}
	if err := run.vm.CallByParam(lua.P{Fn: run.fn, NRet: 2, Protect: true},
		lua.LString(language), lua.LString(source), lua.LNumber(maxRows)); err != nil {
		return nil, analysisError(ctx, err, maxRows)
	}
	status, _ := run.vm.Get(-2).(lua.LString)
	raw, err := marshalAnalysis(ctx, run.vm.Get(-2), run.vm.Get(-1), spec.kindSet, countLines(source), MaxReplyBytes, maxRows)
	if err != nil {
		return nil, err
	}
	run.vm.Pop(2)
	// An interrupted call (partial reply) must not carry state into the next file.
	reuse = status == "complete"
	return raw, nil
}

// acquire returns an initialized state for s: an idle one, or a new one.
func (s *Script) acquire(ctx context.Context) *analyzerRun {
	if s.embedded {
		s.mu.Lock()
		if n := len(s.free); n > 0 {
			run := s.free[n-1]
			s.free = s.free[:n-1]
			s.mu.Unlock()
			run.vm.SetContext(ctx)
			return run
		}
		s.mu.Unlock()
	}
	return &analyzerRun{vm: newAnalyzerVM(ctx)}
}

// release returns an embedded state after a clean call or discards it after
// a failure, cancellation or limit, so no state carries into the next file.
func (s *Script) release(run *analyzerRun, reuse bool) {
	run.vm.RemoveContext()
	if !reuse || !s.embedded {
		run.vm.Close()
		return
	}
	s.mu.Lock()
	if len(s.free) < maxIdleAnalyzerRuns {
		s.free = append(s.free, run)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	run.vm.Close()
}

func (s *Script) analyzeLegacy(ctx context.Context, source string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateSource(source); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeoutCause(ctx, analysisTimeout, errAnalysisTimeout)
	defer cancel()
	vm := newAnalyzerVM(ctx)
	defer vm.Close()
	if err := vm.CallByParam(lua.P{Fn: vm.NewFunctionFromProto(s.proto), NRet: 1, Protect: true}); err != nil {
		return nil, analysisError(ctx, err, MaxRows)
	}
	fn, ok := vm.Get(-1).(*lua.LFunction)
	if !ok {
		return nil, errReply
	}
	vm.Pop(1)
	if err := vm.CallByParam(lua.P{Fn: fn, NRet: 2, Protect: true}, lua.LString(source), lua.LNumber(MaxRows)); err != nil {
		return nil, analysisError(ctx, err, MaxRows)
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
		code, _ := l.Get(1).(lua.LString)
		// Pass only bounded, recognized reasons; never echo script or source text.
		if limitReason(code, MaxRows) == "" {
			code = "analyzer failed"
		}
		l.Error(code, 0)
		return 0
	}))
	vm.SetContext(ctx)
	return vm
}

var errAnalysisTimeout = errors.New("idxlua: analysis time limit")

func validateSource(source string) error {
	if len(source) > maxSourceBytes {
		return fmt.Errorf("idxlua: source size limit exceeded (%d bytes)", maxSourceBytes)
	}
	if !utf8.ValidString(source) || strings.ContainsRune(source, 0) {
		return errors.New("idxlua: invalid source text")
	}
	return nil
}

func limitReason(code lua.LString, maxRows int) string {
	switch code {
	case "limit:rows", "row limit":
		return fmt.Sprintf("row count limit exceeded (%d rows)", maxRows)
	case "limit:tokens":
		return "token count limit exceeded"
	case "limit:stack":
		return "delimiter nesting limit exceeded"
	case "limit:scope":
		return "scope nesting limit exceeded"
	case "limit:field", "field limit":
		return fmt.Sprintf("field size limit exceeded (%d bytes)", maxFieldBytes)
	case "limit:interpolation":
		return "interpolation nesting limit exceeded"
	case "limit:type":
		return "type nesting limit exceeded"
	case "limit:header":
		return "header token count limit exceeded"
	case "heredoc limit", "nesting limit", "name depth limit", "comment depth limit", "raw delimiter limit":
		return string(code) + " exceeded"
	default:
		return ""
	}
}

func analysisError(ctx context.Context, vmErr error, maxRows int) error {
	if err := ctx.Err(); err != nil {
		if context.Cause(ctx) == errAnalysisTimeout {
			return fmt.Errorf("%v exceeded (%s): %w", errAnalysisTimeout, analysisTimeout, err)
		}
		return err
	}
	if vmErr == nil {
		return nil
	}
	var apiErr *lua.ApiError
	if errors.As(vmErr, &apiErr) {
		if code, ok := apiErr.Object.(lua.LString); ok {
			if reason := limitReason(code, maxRows); reason != "" {
				return fmt.Errorf("idxlua: %s", reason)
			}
			// VM-generated errors can prefix an internal location. Do not return it.
			_, detail, located := strings.Cut(string(code), ": ")
			if !located {
				detail = string(code)
			}
			switch detail {
			case "stack overflow", "lua callstack overflow":
				return errors.New("idxlua: Lua VM call stack limit exceeded")
			case "registry overflow":
				return errors.New("idxlua: Lua VM registry limit exceeded")
			}
		}
	}
	return errors.New("idxlua: analyzer failed")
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
	return marshalAnalysis(ctx, state, result, "", 0, MaxReplyBytes, MaxRows)
}

func marshalAnalysis(ctx context.Context, state, result lua.LValue, kinds string, lines, maxBytes, maxRows int) ([]byte, error) {
	status, ok := state.(lua.LString)
	table, isTable := result.(*lua.LTable)
	if !ok || !isTable || (status != "complete" && status != "partial") {
		return nil, errReply
	}
	n := table.Len()
	if n > maxRows {
		return nil, fmt.Errorf("idxlua: %s", limitReason("limit:rows", maxRows))
	}
	// Encode each bounded row separately so a rejected reply cannot allocate
	// an encoded buffer proportional to MaxRows times the field size limit.
	const suffix = `]}`
	var raw bytes.Buffer
	raw.WriteString(`{"version":1,"status":` + strconv.Quote(string(status)) + `,"rows":[`)
	for i := 1; i <= n; i++ {
		if err := analysisError(ctx, nil, maxRows); err != nil {
			return nil, err
		}
		row, err := marshalRow(table.RawGetInt(i))
		if err != nil {
			return nil, err
		}
		if kinds != "" {
			kind, name := row[0].(string), row[1].(string)
			start, end := row[len(row)-2].(int), row[len(row)-1].(int)
			if strings.TrimSpace(name) == "" || !strings.Contains(kinds, " "+kind+" ") || end < start || end > lines {
				return nil, errReply
			}
		}
		entry, err := json.Marshal(row)
		if err != nil {
			return nil, errReply
		}
		separator := 0
		if i > 1 {
			separator = 1
		}
		if raw.Len()+separator+len(entry)+len(suffix) > maxBytes {
			return nil, fmt.Errorf("idxlua: analyzer reply size limit exceeded (%d bytes)", maxBytes)
		}
		if separator != 0 {
			raw.WriteByte(',')
		}
		raw.Write(entry)
	}
	if raw.Len()+len(suffix) > maxBytes {
		return nil, fmt.Errorf("idxlua: analyzer reply size limit exceeded (%d bytes)", maxBytes)
	}
	if err := analysisError(ctx, nil, maxRows); err != nil {
		return nil, err
	}
	raw.WriteString(suffix)
	return raw.Bytes(), nil
}

func marshalRow(value lua.LValue) ([5]any, error) {
	var row [5]any
	table, ok := value.(*lua.LTable)
	if !ok || table.Len() != len(row) {
		return row, errReply
	}
	for i := range row {
		if i < 3 {
			text, ok := table.RawGetInt(i + 1).(lua.LString)
			if !ok || !utf8.ValidString(string(text)) {
				return row, errReply
			}
			if len(text) > maxFieldBytes {
				return row, fmt.Errorf("idxlua: %s", limitReason("limit:field", MaxRows))
			}
			row[i] = string(text)
			continue
		}
		number, ok := table.RawGetInt(i + 1).(lua.LNumber)
		if !ok || number < 1 || number > maxSourceBytes || math.Trunc(float64(number)) != float64(number) {
			return row, errReply
		}
		row[i] = int(number)
	}
	return row, nil
}

// EOF: "analyze.go"
