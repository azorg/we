// File: "lua_recovery.go"

package ext

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"
)

// LuaRecoveryPermission is the manifest permission required for the recovery
// proposal hook. It is independent from the session timer permission.
const LuaRecoveryPermission = "recovery-proposal"

// LuaRecoveryHook is the provides.hooks name for the recovery proposal hook.
const LuaRecoveryHook = "provider_recovery_proposal"

// LuaRecoveryManifestKey is the manifest key that declares the hook.
const LuaRecoveryManifestKey = "recovery-proposal"

const (
	// maxLuaRecoverySourceBytes bounds the hook body passed to the compiler.
	maxLuaRecoverySourceBytes = 2 << 10

	// maxLuaRecoveryCode bounds the instruction count of the compiled hook.
	maxLuaRecoveryCode = 128

	// maxLuaRecoveryRegisters bounds the Lua register file of the hook.
	maxLuaRecoveryRegisters = 64

	// maxLuaRecoveryConstants and the byte limits bound the constant table.
	maxLuaRecoveryConstants           = 64
	maxLuaRecoveryConstantStringBytes = 64
	maxLuaRecoveryConstantTotalBytes  = 512

	// maxLuaRecoveryTableFields bounds NEWTABLE preallocation hints.
	maxLuaRecoveryTableFields = 64

	// maxLuaRecoveryParticipants bounds a single ordered hook snapshot.
	maxLuaRecoveryParticipants = 8

	// maxLuaRecoveryEvaluations bounds concurrent isolated VM evaluations.
	maxLuaRecoveryEvaluations = 16

	// luaRecoveryCallTimeout includes any wait for an evaluation slot.
	luaRecoveryCallTimeout = 100 * time.Millisecond
)

// Gopher-lua v1.1.1 opcode numbers used by the restricted validator. The
// allowed set is intentionally small and excludes globals, calls, closures,
// upvalues, arithmetic, concatenation, length, and loop instructions.
const (
	luaRecoveryOpMove      = 0
	luaRecoveryOpMoveN     = 1
	luaRecoveryOpLoadK     = 2
	luaRecoveryOpLoadBool  = 3
	luaRecoveryOpLoadNil   = 4
	luaRecoveryOpGetTableK = 8
	luaRecoveryOpSetTableK = 12
	luaRecoveryOpNewTable  = 13
	luaRecoveryOpUnm       = 21
	luaRecoveryOpNot       = 22
	luaRecoveryOpJmp       = 25
	luaRecoveryOpEq        = 26
	luaRecoveryOpLt        = 27
	luaRecoveryOpLe        = 28
	luaRecoveryOpTest      = 29
	luaRecoveryOpTestSet   = 30
	luaRecoveryOpReturn    = 33
	luaRecoveryOpClosure   = 39
)

// Gopher-lua encodes opcodes in the high six bits and sBx uses the same
// 18-bit offset as the LUA 5.1 reference implementation.
const (
	luaRecoveryRKBit     = 1 << 8
	luaRecoveryMaxArgSbx = ((1 << 18) - 1) >> 1
)

var (
	errLuaRecoverySource      = errors.New("extension: invalid recovery hook source")
	errLuaRecoveryProgram     = errors.New("extension: invalid recovery hook program")
	errLuaRecoveryUnavailable = errors.New("extension: recovery proposal host unavailable")
	errLuaRecoveryLimit       = errors.New("extension: recovery proposal limit exceeded")
	errLuaRecoveryDuplicate   = errors.New("extension: recovery proposal already registered")
	luaRecoverySlots          = make(chan struct{}, maxLuaRecoveryEvaluations)
)

// LuaRecoveryProgram is a compiled and validated pure Lua recovery proposal
// hook. It is immutable after compilation and safe for concurrent evaluation.
// Every evaluation uses a fresh restricted Lua state without libraries.
type LuaRecoveryProgram struct {
	proto *lua.FunctionProto
	valid bool
}

// CompileLuaRecoveryProgram compiles a hook body and strongly validates the
// resulting gopher-lua prototypes before accepting it. The body is wrapped as
// return function(input) ... end and must be at most 2 KiB. Only pure
// conditionals, local tables, and primitive constants are allowed.
func CompileLuaRecoveryProgram(source []byte) (program *LuaRecoveryProgram, err error) {
	defer func() {
		if r := recover(); r != nil {
			program = nil
			err = fmt.Errorf("%w: compile panic", errLuaRecoverySource)
		}
	}()
	if len(source) > maxLuaRecoverySourceBytes {
		return nil, fmt.Errorf("%w: source exceeds %d bytes", errLuaRecoverySource, maxLuaRecoverySourceBytes)
	}
	wrapped := make([]byte, 0, len(source)+len("return function(input)\n")+len("\nend"))
	wrapped = append(wrapped, "return function(input)\n"...)
	wrapped = append(wrapped, source...)
	wrapped = append(wrapped, "\nend"...)
	stmts, err := parse.Parse(bytes.NewReader(wrapped), "recovery-hook")
	if err != nil {
		return nil, fmt.Errorf("%w: parse failed", errLuaRecoverySource)
	}
	top, err := lua.Compile(stmts, "recovery-hook")
	if err != nil {
		return nil, fmt.Errorf("%w: compile failed", errLuaRecoverySource)
	}
	inner, err := validateLuaRecoveryWrapper(top)
	if err != nil {
		return nil, err
	}
	return &LuaRecoveryProgram{proto: inner, valid: true}, nil
}

func validateLuaRecoveryWrapper(top *lua.FunctionProto) (*lua.FunctionProto, error) {
	if top == nil || top.NumParameters != 0 || top.NumUpvalues != 0 || len(top.Constants) != 0 ||
		len(top.FunctionPrototypes) != 1 || top.FunctionPrototypes[0] == nil ||
		len(top.Code) < 2 || len(top.Code) > 8 || int(top.NumUsedRegisters) > 8 {
		return nil, fmt.Errorf("%w: unexpected wrapper prototype", errLuaRecoveryProgram)
	}
	closures := 0
	for _, inst := range top.Code {
		switch luaRecoveryOpcode(inst) {
		case luaRecoveryOpClosure:
			closures++
			if closures != 1 || luaRecoveryArgBx(inst) != 0 {
				return nil, fmt.Errorf("%w: wrapper closure shape", errLuaRecoveryProgram)
			}
		case luaRecoveryOpReturn:
		default:
			return nil, fmt.Errorf("%w: wrapper opcode", errLuaRecoveryProgram)
		}
	}
	if closures != 1 {
		return nil, fmt.Errorf("%w: wrapper closure count", errLuaRecoveryProgram)
	}
	inner := top.FunctionPrototypes[0]
	if err := validateLuaRecoveryInner(inner); err != nil {
		return nil, err
	}
	return inner, nil
}

func validateLuaRecoveryInner(p *lua.FunctionProto) error {
	if p == nil || p.NumParameters != 1 || p.NumUpvalues != 0 || p.IsVarArg != 0 ||
		len(p.FunctionPrototypes) != 0 || len(p.Code) == 0 || len(p.Code) > maxLuaRecoveryCode ||
		p.NumUsedRegisters == 0 || int(p.NumUsedRegisters) > maxLuaRecoveryRegisters {
		return fmt.Errorf("%w: unexpected hook prototype", errLuaRecoveryProgram)
	}
	if len(p.Constants) > maxLuaRecoveryConstants {
		return fmt.Errorf("%w: constant count", errLuaRecoveryProgram)
	}
	totalBytes := 0
	for _, value := range p.Constants {
		switch v := value.(type) {
		case *lua.LNilType:
		case lua.LBool:
		case lua.LNumber:
			n := float64(v)
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return fmt.Errorf("%w: non-finite constant", errLuaRecoveryProgram)
			}
		case lua.LString:
			if len(v) > maxLuaRecoveryConstantStringBytes {
				return fmt.Errorf("%w: long string constant", errLuaRecoveryProgram)
			}
			totalBytes += len(v)
			if totalBytes > maxLuaRecoveryConstantTotalBytes {
				return fmt.Errorf("%w: constant bytes", errLuaRecoveryProgram)
			}
		default:
			return fmt.Errorf("%w: unsupported constant type", errLuaRecoveryProgram)
		}
	}
	regs := int(p.NumUsedRegisters)
	consts := len(p.Constants)
	code := p.Code
	for pc, inst := range code {
		op := luaRecoveryOpcode(inst)
		a := luaRecoveryArgA(inst)
		b := luaRecoveryArgB(inst)
		c := luaRecoveryArgC(inst)
		switch op {
		case luaRecoveryOpMove:
			if a >= regs || b >= regs {
				return fmt.Errorf("%w: move operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpMoveN:
			if a >= regs || b >= regs || c > len(code)-pc-1 {
				return fmt.Errorf("%w: moven operands", errLuaRecoveryProgram)
			}
			for i := 1; i <= c; i++ {
				next := code[pc+i]
				if luaRecoveryOpcode(next) != luaRecoveryOpMove {
					return fmt.Errorf("%w: moven payload", errLuaRecoveryProgram)
				}
				if luaRecoveryArgA(next) >= regs || luaRecoveryArgB(next) >= regs {
					return fmt.Errorf("%w: moven payload operands", errLuaRecoveryProgram)
				}
			}
		case luaRecoveryOpLoadK:
			if a >= regs || luaRecoveryArgBx(inst) >= consts {
				return fmt.Errorf("%w: loadk operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpLoadBool:
			if a >= regs || b > 1 || c != 0 && pc+2 >= len(code) {
				return fmt.Errorf("%w: loadbool operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpLoadNil:
			if a >= regs || b >= regs || a > b {
				return fmt.Errorf("%w: loadnil operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpGetTableK:
			if a >= regs || b >= regs || !luaRecoveryRKConstString(c, p.Constants) {
				return fmt.Errorf("%w: gettable operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpSetTableK:
			if a >= regs || !luaRecoveryRKKey(b, regs, p.Constants) || !luaRecoveryRKValue(c, regs, consts) {
				return fmt.Errorf("%w: settable operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpNewTable:
			if a >= regs || b+c > maxLuaRecoveryTableFields {
				return fmt.Errorf("%w: newtable operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpUnm, luaRecoveryOpNot:
			if a >= regs || b >= regs {
				return fmt.Errorf("%w: unary operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpJmp:
			offset := luaRecoveryArgSbx(inst)
			target := pc + 1 + offset
			if offset <= 0 || target >= len(code) {
				return fmt.Errorf("%w: jump target", errLuaRecoveryProgram)
			}
		case luaRecoveryOpEq, luaRecoveryOpLt, luaRecoveryOpLe:
			if a > 1 || !luaRecoveryRKValue(b, regs, consts) || !luaRecoveryRKValue(c, regs, consts) || pc+2 >= len(code) {
				return fmt.Errorf("%w: compare operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpTest:
			if a >= regs || c > 1 || pc+2 >= len(code) {
				return fmt.Errorf("%w: test operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpTestSet:
			if a >= regs || b >= regs || c > 1 || pc+2 >= len(code) {
				return fmt.Errorf("%w: testset operands", errLuaRecoveryProgram)
			}
		case luaRecoveryOpReturn:
			if a >= regs || b == 0 || b >= 2 && a+b-2 >= regs {
				return fmt.Errorf("%w: return operands", errLuaRecoveryProgram)
			}
		default:
			return fmt.Errorf("%w: opcode %d", errLuaRecoveryProgram, op)
		}
	}
	if luaRecoveryOpcode(code[len(code)-1]) != luaRecoveryOpReturn {
		return fmt.Errorf("%w: missing final return", errLuaRecoveryProgram)
	}
	return nil
}

func luaRecoveryRKValue(raw, regs, consts int) bool {
	if raw&luaRecoveryRKBit != 0 {
		return raw&(luaRecoveryRKBit-1) < consts
	}
	return raw < regs
}

func luaRecoveryRKConstString(raw int, constants []lua.LValue) bool {
	if raw&luaRecoveryRKBit == 0 {
		return false
	}
	index := raw & (luaRecoveryRKBit - 1)
	if index >= len(constants) {
		return false
	}
	_, ok := constants[index].(lua.LString)
	return ok
}

func luaRecoveryRKKey(raw, regs int, constants []lua.LValue) bool {
	if raw&luaRecoveryRKBit != 0 {
		return luaRecoveryRKConstString(raw, constants)
	}
	return raw < regs
}

func luaRecoveryOpcode(inst uint32) int {
	return int(inst >> 26)
}

func luaRecoveryArgA(inst uint32) int {
	return int(inst>>18) & 0xff
}

func luaRecoveryArgB(inst uint32) int {
	return int(inst & 0x1ff)
}

func luaRecoveryArgC(inst uint32) int {
	return int(inst>>9) & 0x1ff
}

func luaRecoveryArgBx(inst uint32) int {
	return int(inst & 0x3ffff)
}

func luaRecoveryArgSbx(inst uint32) int {
	return luaRecoveryArgBx(inst) - luaRecoveryMaxArgSbx
}

// LuaRecoverySnapshot is an immutable ordered snapshot of granted hook
// participants. Current revalidates the captured scope, trust, lifecycle,
// epoch, and grants. Calls return a proposal kind ("delay" or "deny"), or an
// empty kind for abstention, with the delay in milliseconds. Errors fail
// closed; callers must not interpret them as abstention.
type LuaRecoverySnapshot struct {
	// Current reports whether the captured scope and participants are still
	// valid for this call.
	Current func(context.Context) bool

	// Calls are ordered by registration order and bounded by eight entries.
	Calls []func(context.Context, string, int) (string, int64, error)
}

// LuaRecoveryHost is the explicit host-side authority for the recovery
// proposal hook. Its zero value has no live scope and grants. One instance is
// used per host, not per Lua VM. Before changing live scope, update it with
// SetScope; publish it only when the session, branch, and workspace are ready.
// Active failures (bad compile or grant registration) must fail closed through
// FailClosed and cannot be cleared on the same host instance.
type LuaRecoveryHost struct {
	mu      sync.Mutex
	closed  bool
	failed  bool
	scope   *luaRecoveryScope
	trusted bool
	epoch   uint64
	order   []string
	entries map[string]*luaRecoveryEntry
}

type luaRecoveryScope struct {
	sessionID string
	branch    string
	workdir   string
}

type luaRecoveryEntry struct {
	program *LuaRecoveryProgram
	grantID string
	grant   func(workdir string) string
}

type luaRecoveryParticipant struct {
	name    string
	program *LuaRecoveryProgram
	grantID string
	grant   func(workdir string) string
}

type luaRecoverySnapshotState struct {
	invalid atomic.Bool
}

// SetScope replaces the live scope and invalidates all previous snapshots,
// even when reopening the same session or branch. Empty session, branch, or
// workdir clears the scope. The trusted flag is stored with the scope.
func (h *LuaRecoveryHost) SetScope(sessionID, branch, workdir string, trusted bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	if sessionID == "" || branch == "" || workdir == "" {
		h.scope = nil
	} else {
		h.scope = &luaRecoveryScope{sessionID: sessionID, branch: branch, workdir: workdir}
	}
	h.trusted = trusted
	h.epoch++
}

// Register adds one hook participant at the next stable order position. The
// grant callback must be safe for concurrent calls and return the current
// explicit grant identity for the captured workspace, or empty on denial.
// Invalid compile or grant inputs call FailClosed; duplicate names and the
// eight participant limit are rejected without changing existing entries.
func (h *LuaRecoveryHost) Register(name string, program *LuaRecoveryProgram, grantID string, grant func(workdir string) string) error {
	if program == nil || !program.valid || program.proto == nil || grantID == "" || len(grantID) > 256 || grant == nil {
		h.FailClosed()
		return fmt.Errorf("%w: invalid recovery hook registration", errLuaRecoveryProgram)
	}
	if name == "" || len(name) > 256 {
		return fmt.Errorf("%w: invalid recovery hook name", errLuaRecoveryProgram)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return errLuaRecoveryUnavailable
	}
	if h.entries == nil {
		h.entries = make(map[string]*luaRecoveryEntry)
	}
	if _, exists := h.entries[name]; exists {
		return fmt.Errorf("%w: %s", errLuaRecoveryDuplicate, name)
	}
	if len(h.order) >= maxLuaRecoveryParticipants {
		return fmt.Errorf("%w: participants", errLuaRecoveryLimit)
	}
	h.entries[name] = &luaRecoveryEntry{program: program, grantID: grantID, grant: grant}
	h.order = append(h.order, name)
	h.epoch++
	return nil
}

// Remove deletes one participant and invalidates snapshots by advancing the
// host epoch. Removing an unknown name still invalidates old snapshots.
func (h *LuaRecoveryHost) Remove(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	if _, exists := h.entries[name]; exists {
		delete(h.entries, name)
		for i, entry := range h.order {
			if entry == name {
				h.order = append(h.order[:i], h.order[i+1:]...)
				break
			}
		}
	}
	h.epoch++
}

// FailClosed permanently marks this host as unsafe for automatic recovery.
// A failure from an active subscriber (including compile or grant failure)
// must call FailClosed rather than disappear as an empty subscriber set.
func (h *LuaRecoveryHost) FailClosed() {
	h.mu.Lock()
	h.failed = true
	h.epoch++
	h.mu.Unlock()
}

// Close permanently closes the host and invalidates all snapshots. It clears
// entries and scope and cannot be undone.
func (h *LuaRecoveryHost) Close() {
	h.mu.Lock()
	if !h.closed {
		h.closed = true
		h.scope = nil
		h.trusted = false
		h.order = nil
		h.entries = nil
	}
	h.epoch++
	h.mu.Unlock()
}

// Snapshot returns a stable ordered snapshot of at most eight registered
// participants. Missing scope, missing trust, closed or failed hosts, more
// than eight participants, a canceled context, or a stale grant fail closed
// with an error. Authoritative emptiness returns an empty Calls slice.
func (h *LuaRecoveryHost) Snapshot(ctx context.Context) (LuaRecoverySnapshot, error) {
	var empty LuaRecoverySnapshot
	if ctx == nil || ctx.Err() != nil {
		return empty, errLuaRecoveryUnavailable
	}
	h.mu.Lock()
	if h.closed || h.failed || len(h.order) > maxLuaRecoveryParticipants || len(h.order) != len(h.entries) {
		h.mu.Unlock()
		return empty, errLuaRecoveryUnavailable
	}
	if len(h.order) == 0 {
		epoch := h.epoch
		h.mu.Unlock()
		// An authoritative empty participant set preserves the Go-only path,
		// independent of session scope and workspace trust.
		return LuaRecoverySnapshot{Current: func(c context.Context) bool {
			if c == nil || c.Err() != nil {
				return false
			}
			h.mu.Lock()
			defer h.mu.Unlock()
			return !h.closed && !h.failed && h.epoch == epoch
		}}, nil
	}
	if h.scope == nil || !h.trusted {
		h.mu.Unlock()
		return empty, errLuaRecoveryUnavailable
	}
	epoch := h.epoch
	scope := *h.scope
	parts := make([]luaRecoveryParticipant, 0, len(h.order))
	for _, name := range h.order {
		entry := h.entries[name]
		if entry == nil || entry.program == nil || !entry.program.valid || entry.program.proto == nil ||
			entry.grantID == "" || entry.grant == nil {
			h.mu.Unlock()
			return empty, errLuaRecoveryUnavailable
		}
		parts = append(parts, luaRecoveryParticipant{
			name: name, program: entry.program, grantID: entry.grantID, grant: entry.grant,
		})
	}
	h.mu.Unlock()
	state := &luaRecoverySnapshotState{}
	if !h.validCaptured(ctx, state, epoch, scope, parts) {
		return empty, errLuaRecoveryUnavailable
	}
	current := func(c context.Context) bool {
		return h.validCaptured(c, state, epoch, scope, parts)
	}
	calls := make([]func(context.Context, string, int) (string, int64, error), len(parts))
	for i := range parts {
		participant := parts[i]
		calls[i] = func(c context.Context, reason string, attempt int) (string, int64, error) {
			return h.callParticipant(c, current, participant, reason, attempt)
		}
	}
	return LuaRecoverySnapshot{Current: current, Calls: calls}, nil
}

func (h *LuaRecoveryHost) validCaptured(ctx context.Context, state *luaRecoverySnapshotState, epoch uint64, scope luaRecoveryScope, parts []luaRecoveryParticipant) bool {
	if ctx == nil || ctx.Err() != nil || state.invalid.Load() {
		return false
	}
	if !h.stateMatches(epoch, scope, parts) {
		state.invalid.Store(true)
		return false
	}
	for _, part := range parts {
		if ctx.Err() != nil {
			return false
		}
		if luaRecoveryGrant(part.grant, scope.workdir) != part.grantID {
			state.invalid.Store(true)
			return false
		}
	}
	if ctx.Err() != nil {
		return false
	}
	if !h.stateMatches(epoch, scope, parts) {
		state.invalid.Store(true)
		return false
	}
	return true
}

func (h *LuaRecoveryHost) stateMatches(epoch uint64, scope luaRecoveryScope, parts []luaRecoveryParticipant) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.failed || !h.trusted || h.scope == nil || h.epoch != epoch || *h.scope != scope {
		return false
	}
	if len(h.order) != len(parts) {
		return false
	}
	for i, name := range h.order {
		entry := h.entries[name]
		if entry == nil || name != parts[i].name || entry.program != parts[i].program || entry.grantID != parts[i].grantID {
			return false
		}
	}
	return true
}

func luaRecoveryGrant(grant func(string) string, workdir string) (id string) {
	if grant == nil {
		return ""
	}
	defer func() {
		if r := recover(); r != nil {
			id = ""
		}
	}()
	return grant(workdir)
}

func (h *LuaRecoveryHost) callParticipant(ctx context.Context, current func(context.Context) bool, part luaRecoveryParticipant, reason string, attempt int) (string, int64, error) {
	if ctx == nil || ctx.Err() != nil || !current(ctx) {
		return "", 0, errLuaRecoveryUnavailable
	}
	callCtx, cancel := context.WithTimeout(ctx, luaRecoveryCallTimeout)
	defer cancel()
	if callCtx.Err() != nil || !current(callCtx) {
		return "", 0, errLuaRecoveryUnavailable
	}
	select {
	case luaRecoverySlots <- struct{}{}:
		defer func() { <-luaRecoverySlots }()
	case <-callCtx.Done():
		return "", 0, errLuaRecoveryUnavailable
	}
	if callCtx.Err() != nil || !current(callCtx) {
		return "", 0, errLuaRecoveryUnavailable
	}
	kind, delay, err := evaluateLuaRecoveryProgram(callCtx, part.program, reason, attempt)
	if err != nil || callCtx.Err() != nil || !current(callCtx) {
		return "", 0, errLuaRecoveryUnavailable
	}
	return kind, delay, nil
}

func evaluateLuaRecoveryProgram(ctx context.Context, program *LuaRecoveryProgram, reason string, attempt int) (kind string, delay int64, err error) {
	defer func() {
		if r := recover(); r != nil {
			kind, delay, err = "", 0, errLuaRecoveryUnavailable
		}
	}()
	if ctx == nil || ctx.Err() != nil || program == nil || !program.valid || program.proto == nil {
		return "", 0, errLuaRecoveryUnavailable
	}
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer L.Close()
	L.SetContext(ctx)
	defer L.RemoveContext()
	fn := L.NewFunctionFromProto(program.proto)
	input := L.NewTable()
	input.RawSetString("reason", lua.LString(reason))
	input.RawSetString("attempt", lua.LNumber(float64(attempt)))
	L.SetTop(0)
	L.Push(fn)
	L.Push(input)
	if err := L.PCall(1, lua.MultRet, nil); err != nil {
		return "", 0, errLuaRecoveryUnavailable
	}
	if ctx.Err() != nil {
		return "", 0, errLuaRecoveryUnavailable
	}
	reply, err := decodeLuaRecoveryReply(ctx, L, 0)
	if err != nil || ctx.Err() != nil {
		return "", 0, errLuaRecoveryUnavailable
	}
	switch {
	case reply.deny:
		return "deny", 0, nil
	case reply.delayMS > 0:
		return "delay", reply.delayMS, nil
	default:
		return "", 0, nil
	}
}

// EOF: "lua_recovery.go"
