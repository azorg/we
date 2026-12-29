// File: "user_analyzers_test.go"

package idx

import (
	"os"
	"path/filepath"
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
	SetSourceAnalyzer(idxlua.NewWithUserDir(userDir))
	defer SetSourceAnalyzer(idxlua.NewEmbedded())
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
	SetSourceAnalyzer(idxlua.NewWithUserDir(userDir))
	resp, err = RunContext(t.Context(), root, "sym", "Probe", 1)
	if err != nil {
		t.Fatalf("sym after removing user analyzer: %v", err)
	}
	if resp.Count != 0 || len(resp.Hits) != 0 {
		t.Fatalf("stale Kotlin results were served after removing the user analyzer: %+v", resp)
	}
}

// EOF: "user_analyzers_test.go"
