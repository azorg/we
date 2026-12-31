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

	"github.com/azorg/we/internal/idxmaps"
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

func runCommand(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, args...)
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
	return code, stdout.String(), stderr.String()
}

func assertCommand(t *testing.T, wantCode int, wantStdout, wantStderr string, args ...string) {
	t.Helper()
	code, stdout, stderr := runCommand(t, args...)
	if code != wantCode || stdout != wantStdout || stderr != wantStderr {
		t.Fatalf("(exit, stdout, stderr) = (%d, %q, %q), want (%d, %q, %q)", code, stdout, stderr, wantCode, wantStdout, wantStderr)
	}
}

func TestCheckMapsFlow(t *testing.T) {
	root := writeMapFixture(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	mapsDir := filepath.Join(root, "doc", "ai", "index")
	missing := []string{"doc/ai/index/PACKAGES.txt: missing", "doc/ai/index/DOCS.txt: missing", "doc/ai/index/README.txt: missing"}
	if drift, err := idxmaps.Check(root); err != nil || !slices.Equal(drift, missing) {
		t.Fatalf("check = (%q, %v), want (%q, nil)", drift, err, missing)
	}
	assertCommand(t, 1, strings.Join(missing, "\n")+"\n", "indexmaps-check: 3 map file(s) out of date (run: make index)\n", "-root", root)
	if _, err := os.Stat(mapsDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("map directory after check: %v, want not exist", err)
	}

	if err := idxmaps.Write(root); err != nil {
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
	if drift, err := idxmaps.Check(root); err != nil || drift != nil {
		t.Fatalf("check after header change = (%q, %v), want (nil, nil)", drift, err)
	}
	assertCommand(t, 0, "indexmaps-check: ok (static maps match the tree)\n", "", "-root", root)

	guide := filepath.Join(root, "docs", "extra.md")
	if err := os.WriteFile(guide, []byte("# Extra\n\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := []string{"doc/ai/index/DOCS.txt: out of date"}
	if drift, err := idxmaps.Check(root); err != nil || !slices.Equal(drift, want) {
		t.Fatalf("check after adding a doc = (%q, %v), want (%q, nil)", drift, err, want)
	}
	assertCommand(t, 1, want[0]+"\n", "indexmaps-check: 1 map file(s) out of date (run: make index)\n", "-root", root)
	for path, want := range saved {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("map was changed: %s: got (%q, %v), want (%q, nil)", path, got, err, want)
		}
	}

	assertCommand(t, 0, "indexmaps: wrote doc/ai/index/{PACKAGES,DOCS,README}.txt\n", "", "-root", root, "-write")
	if drift, err := idxmaps.Check(root); err != nil || drift != nil {
		t.Fatalf("check after write = (%q, %v), want (nil, nil)", drift, err)
	}
	assertCommand(t, 0, "indexmaps-check: ok (static maps match the tree)\n", "", "-root", root)
}

func TestCheckMapsErrors(t *testing.T) {
	t.Run("map path is a directory", func(t *testing.T) {
		root := writeMapFixture(t)
		t.Setenv("GIT_CEILING_DIRECTORIES", root)
		path := filepath.Join(root, "doc", "ai", "index", "DOCS.txt")
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		drift, err := idxmaps.Check(root)
		var pathErr *os.PathError
		if drift != nil || !errors.As(err, &pathErr) || errors.Is(err, os.ErrNotExist) || pathErr.Path != path {
			t.Fatalf("check = (%q, %v), want (nil, read error for %q)", drift, err, path)
		}
		if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 1 || entries[0].Name() != "DOCS.txt" || !entries[0].IsDir() {
			t.Fatalf("map directory = (%v, %v), want only the DOCS.txt directory", entries, err)
		}
		assertCommand(t, 2, "", "indexmaps-check: "+err.Error()+"\n", "-root", root)
	})

	t.Run("maps directory is blocked", func(t *testing.T) {
		root := writeMapFixture(t)
		t.Setenv("GIT_CEILING_DIRECTORIES", root)
		blocker := filepath.Join(root, "doc", "ai", "index")
		if err := os.MkdirAll(filepath.Dir(blocker), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(blocker, []byte("not a directory"), 0o644); err != nil {
			t.Fatal(err)
		}
		err := idxmaps.Write(root)
		var pathErr *os.PathError
		if err == nil || !errors.As(err, &pathErr) || pathErr.Op != "mkdir" {
			t.Fatalf("write = %v, want mkdir error", err)
		}
		assertCommand(t, 2, "", "indexmaps: "+err.Error()+"\n", "-root", root, "-write")
		if got, err := os.ReadFile(blocker); err != nil || string(got) != "not a directory" {
			t.Fatalf("maps blocker = (%q, %v), want unchanged file", got, err)
		}
	})
}

// EOF: "main_test.go"
