// File: "main.go"

// Command luatest runs the Lua unit tests in one extension directory.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/azorg/we/internal/luaload"
	"github.com/azorg/we/pkg/ext"
	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/ast"
	"github.com/yuin/gopher-lua/parse"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/luatest DIR")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Stdout, 2*time.Second); err != nil {
		fmt.Fprintln(os.Stderr, "luatest:", err)
		os.Exit(1)
	}
}

type testCase struct {
	file, name string
	chunk      *lua.FunctionProto
}

var testName = regexp.MustCompile(`^Test_[A-Za-z0-9]+_[A-Za-z0-9][A-Za-z0-9_]*$`)

func discover(root *os.Root) ([]testCase, error) {
	files, err := os.ReadDir(root.Name())
	if err != nil {
		return nil, err
	}
	seen := make(map[string]string)
	var tests []testCase
	for _, file := range files {
		name := file.Name()
		if file.IsDir() || !strings.HasSuffix(name, "_test.lua") {
			continue
		}
		data, err := root.ReadFile(name)
		if err != nil {
			return nil, err
		}
		stmts, err := parse.Parse(bytes.NewReader(data), name)
		if err != nil {
			return nil, err
		}
		chunk, err := lua.Compile(stmts, name)
		if err != nil {
			return nil, err
		}
		for _, stmt := range stmts {
			def, ok := stmt.(*ast.FuncDefStmt)
			if !ok || def.Name.Receiver != nil {
				continue
			}
			id, ok := def.Name.Func.(*ast.IdentExpr)
			if !ok || !testName.MatchString(id.Value) {
				continue
			}
			if args := def.Func.ParList; args.HasVargs || len(args.Names) != 0 {
				return nil, fmt.Errorf("%s: %s must take no arguments", name, id.Value)
			}
			if prev, found := seen[id.Value]; found {
				return nil, fmt.Errorf("%s: duplicate test %s (first in %s)", name, id.Value, prev)
			}
			seen[id.Value] = name
			tests = append(tests, testCase{name, id.Value, chunk})
		}
	}
	if len(tests) == 0 {
		return nil, errors.New("no tests found in *_test.lua")
	}
	return tests, nil
}

func run(dir string, out io.Writer, timeout time.Duration) error {
	m, err := ext.LoadManifest(ext.ManifestPath(dir))
	if err != nil {
		return err
	}
	base := filepath.Base(m.Entry)
	if m.Runtime != "lua" || m.Entry == "" || base == "doc.lua" || strings.HasSuffix(base, "_test.lua") {
		return errors.New("expected a Lua manifest with a production entry")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	entry, err := root.ReadFile(m.Entry)
	if err != nil {
		return err
	}
	tests, err := discover(root)
	if err != nil {
		return err
	}
	failed := 0
	for _, test := range tests {
		if err := test.execute(dir, m.Entry, entry, timeout); err != nil {
			if _, werr := fmt.Fprintf(out, "FAIL %s: %s: %v\n", test.file, test.name, err); werr != nil {
				return werr
			}
			failed++
		} else {
			if _, werr := fmt.Fprintf(out, "PASS %s: %s\n", test.file, test.name); werr != nil {
				return werr
			}
		}
	}
	if failed != 0 {
		return fmt.Errorf("%d of %d tests failed", failed, len(tests))
	}
	return nil
}

func (test testCase) execute(dir, name string, entry []byte, timeout time.Duration) error {
	L := lua.NewState(lua.Options{
		SkipOpenLibs: true, CallStackSize: 128,
		RegistrySize: 4096, RegistryMaxSize: 16384, RegistryGrowStep: 1024,
	})
	defer L.Close()
	for _, open := range []lua.LGFunction{lua.OpenBase, lua.OpenTable, lua.OpenString, lua.OpenMath} {
		L.Push(L.NewFunction(open))
		L.Call(0, 0)
	}
	for _, key := range []string{"dofile", "loadfile", "load", "loadstring", "module", "collectgarbage", "newproxy", "_printregs"} {
		L.SetGlobal(key, lua.LNil)
	}
	if err := luaload.Install(L, luaload.Options{Dir: dir}); err != nil {
		return err
	}
	L.SetGlobal("we", L.NewTable())
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	L.SetContext(ctx)
	fn, err := L.Load(bytes.NewReader(entry), name)
	if err != nil {
		return err
	}
	for _, load := range []*lua.LFunction{fn, L.NewFunctionFromProto(test.chunk)} {
		L.Push(load)
		if err := L.PCall(0, 0, nil); err != nil {
			return testError(ctx, timeout, err)
		}
	}
	L.Push(L.G.Global.RawGetString(test.name))
	return testError(ctx, timeout, L.PCall(0, 0, nil))
}

func testError(ctx context.Context, timeout time.Duration, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("timeout after %s", timeout)
	}
	return err
}

// EOF: "main.go"
