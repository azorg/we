// File: "main_test.go"

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idx"
)

func TestMain(m *testing.M) {
	// Re-execute this instrumented binary to exercise main's real exit paths.
	if os.Getenv("WE_TEST_INDEXMAPS_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func writeMapFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":            "module example.com/mapfixture\n\ngo 1.27.0\n",
		"main.go":           "package main\n\n// main runs the program.\nfunc main() {}\n",
		"docs/guide.md":     "# Guide Title\n\nBody.\n",
		"docs/reference.md": "# Reference\n\nMore body.\n",
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func assertCommand(t *testing.T, root string, wantCode int, wantStdout, wantStderr string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-root", root)
	cmd.Env = append(os.Environ(), "WE_TEST_INDEXMAPS_MAIN=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	if code != wantCode || stdout.String() != wantStdout || stderr.String() != wantStderr {
		t.Fatalf("(exit, stdout, stderr) = (%d, %q, %q), want (%d, %q, %q)", code, &stdout, &stderr, wantCode, wantStdout, wantStderr)
	}
}

func TestCheckMapsFlow(t *testing.T) {
	root := writeMapFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	mapsDir := filepath.Join(root, "doc", "ai", "index")
	missing := []string{"doc/ai/index/PACKAGES.txt: missing", "doc/ai/index/DOCS.txt: missing", "doc/ai/index/README.txt: missing"}
	if drift, err := check(root); err != nil || !slices.Equal(drift, missing) {
		t.Fatalf("check = (%q, %v), want (%q, nil)", drift, err, missing)
	}
	assertCommand(t, root, 1, strings.Join(missing, "\n")+"\n", "indexmaps-check: 3 map file(s) out of date (run: make index)\n")
	if _, err := os.Stat(mapsDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("map directory after check: %v, want not exist", err)
	}

	ind, err := idx.Build(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := idx.WriteMaps(ind.Root, ind); err != nil {
		t.Fatal(err)
	}
	saved := make(map[string]string)
	for _, name := range []string{"PACKAGES.txt", "DOCS.txt", "README.txt"} {
		path := filepath.Join(mapsDir, name)
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		saved[path] = string(contents)
		if name != "README.txt" {
			lines := strings.Split(string(contents), "\n")
			if len(lines) < 2 || !strings.HasPrefix(lines[1], "# commit: ") {
				t.Fatalf("%s: missing commit/build header", name)
			}
			lines[1] = "# commit: old-revision, built: old-timestamp"
			saved[path] = strings.Join(lines, "\n")
			if err := os.WriteFile(path, []byte(saved[path]), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if drift, err := check(root); err != nil || drift != nil {
		t.Fatalf("check after header change = (%q, %v), want (nil, nil)", drift, err)
	}
	assertCommand(t, root, 0, "indexmaps-check: ok (static maps match the tree)\n", "")

	guide := filepath.Join(root, "docs", "extra.md")
	if err := os.WriteFile(guide, []byte("# Extra\n\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := []string{"doc/ai/index/DOCS.txt: out of date"}
	if drift, err := check(root); err != nil || !slices.Equal(drift, want) {
		t.Fatalf("check after adding a doc = (%q, %v), want (%q, nil)", drift, err, want)
	}
	assertCommand(t, root, 1, want[0]+"\n", "indexmaps-check: 1 map file(s) out of date (run: make index)\n")
	for path, want := range saved {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("map was changed: %s: got (%q, %v), want (%q, nil)", path, got, err, want)
		}
	}
}

func TestCheckMapsErrors(t *testing.T) {
	t.Run("index cache is a file", func(t *testing.T) {
		root := writeMapFixture(t)
		cache := filepath.Join(t.TempDir(), "cache")
		const original = "not a directory"
		if err := os.WriteFile(cache, []byte(original), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("WEIDX_CACHE", cache)
		drift, err := check(root)
		var pathErr *os.PathError
		if drift != nil || !errors.As(err, &pathErr) || pathErr.Op != "mkdir" || pathErr.Path != cache {
			t.Fatalf("check = (%q, %v), want (nil, mkdir error for %q)", drift, err, cache)
		}
		assertCommand(t, root, 2, "", "indexmaps-check: "+err.Error()+"\n")
		if got, err := os.ReadFile(cache); err != nil || string(got) != original {
			t.Fatalf("cache blocker = (%q, %v), want (%q, nil)", got, err, original)
		}
	})

	t.Run("map path is a directory", func(t *testing.T) {
		root := writeMapFixture(t)
		t.Setenv("WEIDX_CACHE", t.TempDir())
		path := filepath.Join(root, "doc", "ai", "index", "DOCS.txt")
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		drift, err := check(root)
		var pathErr *os.PathError
		if drift != nil || !errors.As(err, &pathErr) || errors.Is(err, os.ErrNotExist) || pathErr.Path != path {
			t.Fatalf("check = (%q, %v), want (nil, read error for %q)", drift, err, path)
		}
		if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 1 || entries[0].Name() != "DOCS.txt" || !entries[0].IsDir() {
			t.Fatalf("map directory = (%v, %v), want only the DOCS.txt directory", entries, err)
		}
	})
}

// EOF: "main_test.go"
