// File: "builtin.go"

package idxlua

import (
	"context"
	"errors"
	"sync"
)

// Builtin dispatches host-classified languages to the embedded analyzers.
// Scripts are compiled lazily and reused, while every analysis uses its own
// Lua state.
type Builtin struct {
	mu      sync.Mutex
	scripts map[string]*Script
}

// NewBuiltin creates a host adapter for the embedded source analyzers.
func NewBuiltin() *Builtin {
	return &Builtin{}
}

// Analyze runs the embedded analyzer for language on source text.
func (b *Builtin) Analyze(ctx context.Context, language, source string) ([]byte, error) {
	if b == nil {
		return nil, errors.New("idxlua: nil builtin analyzer")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	script, err := b.script(language)
	if err != nil {
		return nil, err
	}
	return script.Analyze(ctx, source)
}

// script returns the cached analyzer for language, compiling it on first use.
func (b *Builtin) script(language string) (*Script, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.scripts == nil {
		b.scripts = make(map[string]*Script)
	}
	if script, ok := b.scripts[language]; ok {
		return script, nil
	}
	var (
		script *Script
		err    error
	)
	switch language {
	case "bash":
		script, err = NewBash()
	case "lua":
		script, err = NewLua()
	case "python":
		script, err = NewPython()
	case "rust":
		script, err = NewRust()
	case "c", "cpp", "c-family":
		script, err = NewCFamily(language)
	case "csharp":
		script, err = NewCSharp()
	case "js":
		script, err = NewJavaScript()
	case "ts":
		script, err = NewTypeScript()
	default:
		return nil, errors.New("idxlua: unsupported language")
	}
	if err != nil {
		return nil, err
	}
	b.scripts[language] = script
	return script, nil
}

// EOF: "builtin.go"
