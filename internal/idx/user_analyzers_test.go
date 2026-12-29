// File: "user_analyzers_test.go"

package idx

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/azorg/we/internal/ext-idx"
)

func writeUserKotlin(t *testing.T, dir string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "ext-idx", "idx-kotlin.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "idx-kotlin.lua"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUserKotlinAnalyzerIndexesAndInvalidates(t *testing.T) {
	root := t.TempDir()
	cache := t.TempDir()
	userDir := t.TempDir()
	t.Setenv("WEIDX_CACHE", cache)
	writeUserKotlin(t, userDir)
	if err := os.WriteFile(filepath.Join(root, "Main.kt"), []byte("class Probe {\n    fun run() {}\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	previous := currentSourceAnalyzer()
	SetSourceAnalyzer(idxlua.NewWithUserDir(userDir))
	t.Cleanup(func() { SetSourceAnalyzer(previous) })
	resp, err := RunContext(t.Context(), root, "sym", "Probe", 1)
	if err != nil {
		t.Fatalf("sym with user analyzer: %v", err)
	}
	if resp.Count != 1 || len(resp.Hits) != 1 || resp.Hits[0].Path != "Main.kt" || resp.Hits[0].Kind != "class" {
		t.Fatalf("sym = %+v", resp)
	}
	if err := os.Remove(filepath.Join(userDir, "idx-kotlin.lua")); err != nil {
		t.Fatal(err)
	}
	resp, err = RunContext(t.Context(), root, "sym", "Probe", 1)
	if err != nil {
		t.Fatalf("sym after removing user analyzer: %v", err)
	}
	if resp.Count != 0 || len(resp.Hits) != 0 {
		t.Fatalf("stale Kotlin results were served after removing the user analyzer: %+v", resp)
	}
}

func TestUserAnalyzerChangeDuringBuild(t *testing.T) {
	root, userDir := t.TempDir(), t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeUserKotlin(t, userDir)
	writeFile(t, root, "Main.kt", "class Probe {}\n")
	writeFile(t, root, "Other.kt", "class Other {}\n")
	previous := currentSourceAnalyzer()
	var changeOnce sync.Once
	var changeErr error
	adapter := &changingAnalyzer{Builtin: idxlua.NewWithUserDir(userDir)}
	adapter.change = func() error {
		changeOnce.Do(func() { changeErr = os.Remove(filepath.Join(userDir, "idx-kotlin.lua")) })
		return changeErr
	}
	SetSourceAnalyzer(adapter)
	t.Cleanup(func() { SetSourceAnalyzer(previous) })

	index, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(index.Files) != 0 || len(index.Decls) != 0 {
		t.Fatalf("build published results from the removed analyzer: %+v", index)
	}
	if fresh, reason, err := Check(root); err != nil || !fresh {
		t.Fatalf("Check = %v, %q, %v; want a fresh snapshot", fresh, reason, err)
	}
}

type changingAnalyzer struct {
	*idxlua.Builtin
	change func() error
}

func (a *changingAnalyzer) SnapshotAnalyzer() (func(context.Context, string, string) ([]byte, error), func(string) string, func(string) string, string, string) {
	analyze, classify, kinds, version, formats := a.Builtin.SnapshotAnalyzer()
	return func(ctx context.Context, language, source string) ([]byte, error) {
		if err := a.change(); err != nil {
			return nil, err
		}
		return analyze(ctx, language, source)
	}, classify, kinds, version, formats
}

// EOF: "user_analyzers_test.go"
