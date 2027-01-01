// File: "ext_index_go_csharp_decl_test.go"

package cmd

import (
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// indexDecl records the expected kind, name and range in a declaration fixture.
type indexDecl struct {
	kind, name string
	start, end int
}

// checkIndexDeclarations builds and checks the exact outline of one fixture.
func checkIndexDeclarations(t *testing.T, provider, path, source string, want []indexDecl) {
	t.Helper()
	home, ws := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	indexLangWriteFile(t, ws, path, source)
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-"+provider)
	res := indexLangLoad(t, ws, dir, provider)
	indexLangRun(t, res, idxsvc.Request{Action: "build"})
	out := indexLangRun(t, res, idxsvc.Request{Action: "file", Path: path})
	got := make(map[indexDecl]int)
	for _, rec := range out.Records {
		if rec.Path != path || rec.Status != idxsvc.StatusComplete {
			t.Errorf("unexpected declaration path or status: %+v", rec)
		}
		got[indexDecl{rec.Kind, rec.Name, rec.Start, rec.End}]++
	}
	for _, decl := range want {
		if got[decl] == 0 {
			t.Errorf("missing %s %s at %d-%d", decl.kind, decl.name, decl.start, decl.end)
		}
		got[decl]--
	}
	for decl, count := range got {
		if count > 0 {
			t.Errorf("unexpected %s %s at %d-%d (%d extra)", decl.kind, decl.name, decl.start, decl.end, count)
		}
	}
}

// TestExtIndexGoInterfaceMethods checks direct methods without indexing embedded types.
func TestExtIndexGoInterfaceMethods(t *testing.T) {
	checkIndexDeclarations(t, "go", "go_interface.go", `package demo

type Shape interface {
	Area() float64
	Perimeter() float64
}

type Reader interface{ Read(p []byte) (int, error) }

type ReadCloser interface { Reader; Close() error }
`, []indexDecl{
		{"type", "Shape", 3, 6}, {"method", "Area", 4, 4}, {"method", "Perimeter", 5, 5},
		{"type", "Reader", 8, 8}, {"method", "Read", 8, 8},
		{"type", "ReadCloser", 10, 10}, {"method", "Close", 10, 10},
	})
}

// TestExtIndexCSharpTypeDeclarations checks additional top-level and nested types.
func TestExtIndexCSharpTypeDeclarations(t *testing.T) {
	checkIndexDeclarations(t, "csharp", "cs_types.cs", `namespace Demo;

public enum Mode { A, B }

public struct Point { public int X; }

public record Person(string Name);

public delegate void Handler(int x);

public class Service {
    public void Run() {}
}

public class Container {
    public enum Nested { C }
    public record class Item(int Id);
    public record struct Key(int Id);
}
`, []indexDecl{
		{"namespace", "Demo", 1, 19}, {"enum", "Mode", 3, 3}, {"struct", "Point", 5, 5},
		{"record", "Person", 7, 7}, {"delegate", "Handler", 9, 9},
		{"class", "Service", 11, 13}, {"method", "Run", 12, 12},
		{"class", "Container", 15, 19}, {"enum", "Nested", 16, 16},
		{"record", "Item", 17, 17}, {"record", "Key", 18, 18},
	})
}

// TestExtIndexGoInterfaceConstraintTypes distinguishes type parameters from array lengths.
func TestExtIndexGoInterfaceConstraintTypes(t *testing.T) {
	checkIndexDeclarations(t, "go", "constraints.go", `package p

type Queue[T *int,] interface { Push(T) }
type Number[T ~int] interface { Add(T) }
type Constrained[T interface{ Hidden() }] interface { Use(T) }
type Slice[E any, T []E] interface { Append(T) }
type Mapping[K comparable, V any, T map[K]V] interface { Set(T) }
type Channel[T chan int] interface { Send(T) }
type Receiver[T <-chan int] interface { Receive(T) }
type Struct[T struct{ X int }] interface { Store(T) }
type Function[T func(int) int] interface { Apply(T) }
type PointerSlice[T *[]int] interface { Load(T) }
const N = 2
type Array [N * N]interface{ HiddenArray() }
`, []indexDecl{
		{"type", "Queue", 3, 3}, {"method", "Push", 3, 3},
		{"type", "Number", 4, 4}, {"method", "Add", 4, 4},
		{"type", "Constrained", 5, 5}, {"method", "Use", 5, 5},
		{"type", "Slice", 6, 6}, {"method", "Append", 6, 6},
		{"type", "Mapping", 7, 7}, {"method", "Set", 7, 7},
		{"type", "Channel", 8, 8}, {"method", "Send", 8, 8},
		{"type", "Receiver", 9, 9}, {"method", "Receive", 9, 9},
		{"type", "Struct", 10, 10}, {"method", "Store", 10, 10},
		{"type", "Function", 11, 11}, {"method", "Apply", 11, 11},
		{"type", "PointerSlice", 12, 12}, {"method", "Load", 12, 12},
		{"const", "N", 13, 13}, {"type", "Array", 14, 14},
	})
}

// TestExtIndexCSharpContextualRecord distinguishes declarations from alias uses.
func TestExtIndexCSharpContextualRecord(t *testing.T) {
	checkIndexDeclarations(t, "csharp", "contextual.cs", `using record = System.Int32;

public class Number {
    public record Value = 3;
}

public record Person(string Name);
record struct Pair(int X);
`, []indexDecl{
		{"class", "Number", 3, 5}, {"record", "Person", 7, 7}, {"record", "Pair", 8, 8},
	})
}

// EOF: "ext_index_go_csharp_decl_test.go"
