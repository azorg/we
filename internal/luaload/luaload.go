// File: "luaload.go"

// Package luaload installs the sandboxed require loader for in-process Lua
// extensions. Modules resolve only inside the extension directory through an
// os.Root handle, regular files only (symlinks are refused), with per-module,
// total size, module count and nesting limits and cycle detection.
package luaload

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// Limits applied when Options leaves a field unset.
const (
	// DefaultMaxModuleBytes bounds one required Lua module file.
	DefaultMaxModuleBytes = 1 << 20

	// DefaultMaxTotalBytes bounds the sum of all required modules per runtime.
	DefaultMaxTotalBytes = 4 << 20

	// DefaultMaxModules bounds the number of distinct required modules.
	DefaultMaxModules = 64

	// DefaultMaxDepth bounds nested require calls.
	DefaultMaxDepth = 8

	// maxModuleNameBytes bounds one require name.
	maxModuleNameBytes = 128
)

// Options configures one sandboxed module loader.
type Options struct {
	// Dir is the extension directory; modules never resolve outside it.
	Dir string

	// MaxModuleBytes bounds one module file; zero selects DefaultMaxModuleBytes.
	MaxModuleBytes int

	// MaxTotalBytes bounds the loaded modules per runtime; zero selects
	// DefaultMaxTotalBytes.
	MaxTotalBytes int

	// MaxModules bounds the number of loaded modules; zero selects
	// DefaultMaxModules.
	MaxModules int

	// MaxDepth bounds require nesting; zero selects DefaultMaxDepth.
	MaxDepth int
}

// Normalize fills unset limits with their defaults and validates the directory.
func (o Options) Normalize() (Options, error) {
	if strings.TrimSpace(o.Dir) == "" {
		return Options{}, errors.New("luaload: extension directory is required")
	}
	if o.MaxModuleBytes <= 0 {
		o.MaxModuleBytes = DefaultMaxModuleBytes
	}
	if o.MaxTotalBytes <= 0 {
		o.MaxTotalBytes = DefaultMaxTotalBytes
	}
	if o.MaxModules <= 0 {
		o.MaxModules = DefaultMaxModules
	}
	if o.MaxDepth <= 0 {
		o.MaxDepth = DefaultMaxDepth
	}
	return o, nil
}

// ValidateModuleName validates one require name and returns its normalized
// form without the optional .lua suffix. Only relative slash-separated names
// of [A-Za-z0-9_-] segments are accepted.
func ValidateModuleName(name string) (string, error) {
	if name == "" {
		return "", errors.New("module name is empty")
	}
	if len(name) > maxModuleNameBytes {
		return "", fmt.Errorf("module name exceeds %d bytes", maxModuleNameBytes)
	}
	trimmed := strings.TrimSuffix(name, ".lua")
	if trimmed == "" {
		return "", errors.New("module name is empty")
	}
	if strings.HasPrefix(trimmed, "/") || strings.ContainsAny(trimmed, `\:@`) {
		return "", fmt.Errorf("module name must be relative: %q", name)
	}
	for _, segment := range strings.Split(trimmed, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", fmt.Errorf("module name has invalid segment: %q", name)
		}
		for _, r := range segment {
			ok := r == '_' || r == '-' ||
				(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
			if !ok {
				return "", fmt.Errorf("module name has invalid character: %q", name)
			}
		}
	}
	return trimmed, nil
}

// loader holds the per-runtime module cache and accounting.
type loader struct {
	opts    Options
	invalid error
	cache   map[string]lua.LValue
	loading map[string]bool
	total   int
	depth   int
}

// Install registers the sandboxed require global in L. It fails closed when
// the extension directory is unusable, so a misconfigured runtime never gets a
// loader that could resolve paths elsewhere.
func Install(L *lua.LState, opts Options) error {
	norm, err := opts.Normalize()
	if err != nil {
		return err
	}
	if _, err := os.Stat(norm.Dir); err != nil {
		return fmt.Errorf("luaload: extension directory: %w", err)
	}
	L.SetGlobal("require", L.NewFunction(lua.LGFunction(New(norm.Dir, norm))))
	return nil
}

// New returns the sandboxed require entry point for one extension directory.
// A loader with an empty directory fails closed on the first require call with
// a structured Lua error instead of reading anywhere.
func New(dir string, opts Options) func(*lua.LState) int {
	opts.Dir = dir
	norm, normErr := opts.Normalize()
	l := &loader{opts: norm, invalid: normErr, cache: map[string]lua.LValue{}, loading: map[string]bool{}}
	return l.require
}

// require implements the Lua require(name) entry point.
func (l *loader) require(L *lua.LState) int {
	if l.invalid != nil {
		L.RaiseError("require: %v", l.invalid)
		return 0
	}
	name := L.CheckString(1)
	clean, err := ValidateModuleName(name)
	if err != nil {
		L.RaiseError("require: %v", err)
		return 0
	}
	if cached, ok := l.cache[clean]; ok {
		L.Push(cached)
		return 1
	}
	if l.loading[clean] {
		L.RaiseError("require: circular dependency on %q", clean)
		return 0
	}
	if len(l.cache) >= l.opts.MaxModules {
		L.RaiseError("require: too many modules (limit %d)", l.opts.MaxModules)
		return 0
	}
	if l.depth >= l.opts.MaxDepth {
		L.RaiseError("require: nesting too deep (limit %d)", l.opts.MaxDepth)
		return 0
	}
	file := clean + ".lua"
	source, err := l.read(file)
	if err != nil {
		L.RaiseError("require: %v", err)
		return 0
	}
	chunk, err := L.Load(bytes.NewReader(source), file)
	if err != nil {
		L.RaiseError("require: %v", err)
		return 0
	}
	l.loading[clean] = true
	l.depth++
	L.Push(chunk)
	callErr := L.PCall(0, 1, nil)
	l.depth--
	delete(l.loading, clean)
	if callErr != nil {
		L.RaiseError("%v", callErr)
		return 0
	}
	value := L.Get(-1)
	L.Pop(1)
	if value == lua.LNil {
		value = lua.LTrue
	}
	l.cache[clean] = value
	L.Push(value)
	return 1
}

// read returns the source of one module file inside the extension directory.
func (l *loader) read(file string) ([]byte, error) {
	root, err := os.OpenRoot(l.opts.Dir)
	if err != nil {
		return nil, fmt.Errorf("open extension directory: %w", err)
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(file)
	if err != nil {
		return nil, fmt.Errorf("module %s not found", file)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("module %s is a symlink", file)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("module %s is not a regular file", file)
	}
	if info.Size() > int64(l.opts.MaxModuleBytes) {
		return nil, fmt.Errorf("module %s exceeds %d bytes", file, l.opts.MaxModuleBytes)
	}
	// #nosec G304 -- os.Root confines the read to the extension directory
	f, err := root.Open(file)
	if err != nil {
		return nil, fmt.Errorf("module %s: %w", file, err)
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("module %s: %w", file, err)
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("module %s is not a regular file", file)
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(l.opts.MaxModuleBytes)+1))
	if err != nil {
		return nil, fmt.Errorf("module %s: %w", file, err)
	}
	if len(data) > l.opts.MaxModuleBytes {
		return nil, fmt.Errorf("module %s exceeds %d bytes", file, l.opts.MaxModuleBytes)
	}
	if l.total+len(data) > l.opts.MaxTotalBytes {
		return nil, fmt.Errorf("required modules exceed %d bytes", l.opts.MaxTotalBytes)
	}
	l.total += len(data)
	return data, nil
}

// EOF: "luaload.go"
